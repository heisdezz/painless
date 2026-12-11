package discover

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	mui "github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	lobemotion "github.com/lobehub/lobe-mygo/pkg/motion"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"painless/internal/scanner"
	"painless/internal/ui/components/mediacard"
)

func (s *Screen) scanControls(c *mui.Context, tk *lobetheme.Tokens, reveal *mediacard.Reveal, slot int) {
	s.mu.RLock()
	scanning, paused := s.isScanning, s.isPaused
	executing := s.isExecuting
	progress, scanErr := s.scanProg, s.lastScanErr
	s.mu.RUnlock()

	revealCard(c, tk, "scan-controls", reveal, slot, func() {
		// Section header
		mui.Row(c).Gap(10).AlignItems(mui.Center).Children(func() {
			sectionIconBadge(c, lucide.FolderSearch(), tk.Primary, 32, 16)
			mui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				mui.Text(c, "Scan Folder for Media").FontSize(14).FontWeight(600)
				mui.Text(c, "Discover uncataloged media and stage changes before moving files.").
					FontSize(12).TextColor(tk.TextSecondary)
			})
		})

		// 1. Target path input & control buttons
		mui.Row(c).Wrap().Gap(8).AlignItems(mui.Center).Children(func() {
			mui.Column(c).Grow(1).Basis(220).MinWidth(140).Children(func() {
				field.Input(c, &s.targetPath, field.InputProps{
					Placeholder: "Enter folder or drive mount to scan (e.g. /media/drive or D:\\)",
					Prefix:      lucide.Folder(),
					Size:        lobetheme.Small,
				})
			})

			mui.Row(c).Gap(8).Shrink(0).Children(func() {
				action.Button(c, "Pick location", action.ButtonProps{
					Size: lobetheme.Small,
				}).Disabled(scanning || executing).OnClick(s.pickScanTarget)

				if !scanning {
					action.Button(c, "Start Scan", action.ButtonProps{
						Variant: action.Primary,
						Size:    lobetheme.Small,
					}).Disabled(s.scannerFactory == nil || executing).OnClick(func() {
						s.startScan()
					})
				} else {
					if paused {
						action.Button(c, "Resume", action.ButtonProps{
							Variant: action.Primary,
							Size:    lobetheme.Small,
						}).OnClick(func() {
							s.resumeScan()
						})
					} else {
						action.Button(c, "Pause", action.ButtonProps{
							Variant: action.Default,
							Size:    lobetheme.Small,
						}).OnClick(func() {
							s.pauseScan()
						})
					}

					action.Button(c, "Stop", action.ButtonProps{
						Variant: action.Default,
						Size:    lobetheme.Small,
					}).TextColor(tk.Error).OnClick(func() {
						s.stopScan()
					})
				}
			})
		})

		// 2. Active scan progress bar and status tags
		if scanning {
			mui.Column(c).Key("scan-progress").Gap(8).Padding(10, 12).Radius(10).
				Background(tk.BgLayout).Border(1, tk.BorderSecondary).
				Transition(lobemotion.Collapse()).Children(func() {
				var pct float32
				if progress.FilesScanned > 0 {
					// Approximate progress pulse while directory traversal runs
					pct = float32(progress.FilesScanned%100) + 1
				}

				status := feedback.ProgressActive
				label := "Scanning filesystem..."
				barColor := tk.Primary
				if paused {
					status = feedback.ProgressNormal
					label = "Scan paused"
					barColor = tk.Warning
				}

				feedback.Progress(c, pct, feedback.ProgressProps{
					Size:     lobetheme.Small,
					Status:   status,
					Color:    barColor,
					Label:    label,
					ShowInfo: false,
				})

				// Real-time stat counters
				mui.Row(c).Wrap().Gap(6).AlignItems(mui.Center).Children(func() {
					display.Tag(c, fmt.Sprintf("%d scanned", progress.FilesScanned), display.TagProps{
						Size:  lobetheme.Small,
						Color: display.TagBlue,
					})
					display.Tag(c, fmt.Sprintf("%d discovered", progress.MediaFound), display.TagProps{
						Size:  lobetheme.Small,
						Color: display.TagGreen,
					})
					if progress.Duplicates > 0 {
						display.Tag(c, fmt.Sprintf("%d duplicates", progress.Duplicates), display.TagProps{
							Size:  lobetheme.Small,
							Color: display.TagOrange,
						})
					}

					if progress.CurrentPath != "" {
						mui.Text(c, progress.CurrentPath).FontSize(11).Font("monospace").
							TextColor(tk.TextTertiary).Grow(1).MinWidth(80).TruncateMiddle()
					}
				})
			})
		}

		if scanErr != "" {
			feedback.Alert(c.Key("scan-error"), scanErr, feedback.AlertProps{
				Type:       feedback.Error,
				Variant:    feedback.Soft,
				Selectable: true,
			})
		}
	})
}

// pickScanTarget opens the platform-native location picker for the scan
// target (macOS, Windows and Linux) and stores the chosen path.
func (s *Screen) pickScanTarget() {
	picker := s.directoryPicker
	if picker == nil {
		picker = func(defaultPath string) (string, error) {
			return openDirectoryChooser("Choose location", defaultPath)
		}
	}
	s.mu.RLock()
	current := s.targetPath
	root := s.driveRoot
	s.mu.RUnlock()
	if current == "" && root != "" {
		current = root
	}
	go func() {
		path, err := picker(current)
		if err != nil || path == "" {
			return
		}
		s.publish(func() { s.targetPath = path })
		s.requestRedraw()
	}()
}

// openDirectoryChooser shows the native directory chooser for the platform.
func openDirectoryChooser(title, defaultPath string) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title:       title,
		DefaultPath: defaultPath,
		Directory:   true,
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

func (s *Screen) startScan() {
	s.mu.Lock()
	s.startScanLocked(s.targetPath, s.scannerFactory, false)
	s.mu.Unlock()
	s.requestRedraw()
}

func (s *Screen) startScanLocked(target string, factory ScannerFactory, albumScan bool) {
	if s.closed || s.isScanning || s.isExecuting || factory == nil {
		return
	}
	if target == "" && s.store != nil {
		if drive, ok := s.store.State.ActiveDrive(); ok {
			target = drive.Path
		}
	}
	if target == "" {
		s.lastScanErr = "Please select or enter a target directory to scan."
		return
	}

	root := s.driveRoot
	if root == "" {
		root = target
	} else {
		var err error
		target, err = scanDirectory(root, target)
		if err != nil {
			s.lastScanErr = err.Error()
			return
		}
	}
	ctx, cancel := context.WithCancel(s.ctx)
	s.scanCancel = cancel
	s.isScanning = true
	s.isPaused = false
	s.lastScanErr = ""
	s.execFinished = false
	s.execBannerDismissed = false
	s.scanProg = scanner.Progress{IsRunning: true}

	var lastProgress time.Time
	sc := factory(scanner.Config{
		DriveRoot: root,
		TargetDir: target,
		Ignore:    s.ignorePatterns(),
	}, func(p scanner.Progress) {
		// A scan can report once per file; don't flood the window queue.
		if p.IsRunning && time.Since(lastProgress) < 50*time.Millisecond {
			return
		}
		lastProgress = time.Now()
		s.publish(func() { s.scanProg = p })
	})
	s.activeScan = sc
	s.jobs.Add(1)

	go func() {
		defer s.jobs.Done()
		err := sc.Scan(ctx)
		stopped := ctx.Err() != nil
		cancel()
		s.publish(func() {
			s.isScanning = false
			s.isPaused = false
			s.activeScan = nil
			s.scanCancel = nil
			if err != nil && !stopped {
				s.lastScanErr = fmt.Sprintf("Scan failed: %v", err)
			}
			if albumScan && s.store != nil {
				// A canceled or failed scan can still have committed earlier batches.
				s.store.MediaChanged("")
			}
		})
	}()
}

func scanDirectory(root, target string) (string, error) {
	canonicalRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("Cannot open the active drive: %w", err)
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(root, target)
	}
	canonicalTarget, err := filepath.EvalSymlinks(target)
	if err != nil {
		return "", fmt.Errorf("Cannot open scan folder: %w", err)
	}
	rel, err := filepath.Rel(canonicalRoot, canonicalTarget)
	if err != nil || (rel != "." && !filepath.IsLocal(rel)) {
		return "", errors.New("Choose a scan folder inside the active drive.")
	}
	info, err := os.Stat(canonicalTarget)
	if err != nil || !info.IsDir() {
		return "", errors.New("Choose an existing directory to scan.")
	}
	return filepath.Join(root, rel), nil
}

func (s *Screen) pauseScan() {
	s.mu.Lock()
	scan := s.activeScan
	pause := scan != nil && !s.isPaused && s.scanCancel != nil
	if pause {
		s.isPaused = true
	}
	s.mu.Unlock()
	if pause {
		scan.Pause()
	}
	s.requestRedraw()
}

func (s *Screen) resumeScan() {
	s.mu.Lock()
	scan := s.activeScan
	resume := scan != nil && s.isPaused && s.scanCancel != nil
	if resume {
		s.isPaused = false
	}
	s.mu.Unlock()
	if resume {
		scan.Resume()
	}
	s.requestRedraw()
}

func (s *Screen) stopScan() {
	s.mu.Lock()
	if s.scanCancel != nil {
		s.scanCancel()
	}
	scan := s.activeScan
	s.scanCancel = nil
	s.isPaused = false
	s.mu.Unlock()
	if scan != nil {
		scan.Stop()
	}
	s.requestRedraw()
}
