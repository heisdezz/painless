package discover

import (
	"time"

	mui "github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"painless/internal/format"
	"painless/internal/ui/components/mediacard"
)

// driveBanner shows the active volume's identity and mount point, or a prompt
// when a store is attached without an active drive.
func (s *Screen) driveBanner(c *mui.Context, tk *lobetheme.Tokens, reveal *mediacard.Reveal, slot int) {
	if s.store == nil {
		return
	}
	drive, ok := s.store.State.ActiveDrive()
	if !ok {
		revealCard(c, tk, "no-drive-banner", reveal, slot, func() {
			mui.Row(c).Wrap().Gap(12).AlignItems(mui.Center).Children(func() {
				sectionIconBadge(c, lucide.HardDrive(), tk.TextTertiary, 40, 20)
				mui.Column(c).Grow(1).MinWidth(180).Gap(2).Children(func() {
					mui.Text(c, "No active drive selected").FontSize(14).FontWeight(600)
					mui.Text(c, "Connect or choose a drive on the Dashboard before scanning.").
						FontSize(12).TextColor(tk.TextSecondary)
				})
				display.Tag(c, "IDLE", display.TagProps{Size: lobetheme.Small, Color: display.TagGray})
			})
		})
		return
	}
	revealCard(c, tk, "drive-banner", reveal, slot, func() {
		mui.Row(c).Wrap().Gap(12).AlignItems(mui.Center).Children(func() {
			sectionIconBadge(c, lucide.HardDrive(), tk.Success, 40, 20)
			mui.Column(c).Grow(1).MinWidth(180).Gap(3).Children(func() {
				mui.Row(c).Wrap().Gap(8).AlignItems(mui.Center).Children(func() {
					mui.Text(c, drive.Name).FontSize(15).FontWeight(600)
					display.Tag(c, string(drive.Type), display.TagProps{Size: lobetheme.Small, Color: display.TagGreen})
				})
				mui.Text(c, format.Bytes(drive.TotalBytes)).FontSize(12).TextColor(tk.TextSecondary)
			})
			mui.Row(c).Padding(4, 10).Radius(6).Background(tk.BgLayout).
				Border(1, tk.BorderSecondary).MaxWidth(280).Clip().Children(func() {
				mui.Text(c, drive.Path).FontSize(11).Font("monospace").
					TextColor(tk.TextSecondary).SingleLine().TruncateMiddle()
			})
		})
	})
}

// albumFolderCard shows where album files live and lets the user rescan the
// folder or choose a different one on the drive.
func (s *Screen) albumFolderCard(c *mui.Context, tk *lobetheme.Tokens, reveal *mediacard.Reveal, slot int, compact bool) {
	s.mu.RLock()
	folder := s.albumFolder
	busy := s.isScanning || s.isExecuting
	canScan := s.albumScannerFactory != nil
	s.mu.RUnlock()

	revealCard(c, tk, "album-folder-card", reveal, slot, func() {
		mui.Row(c).Wrap().Gap(10).AlignItems(mui.Center).Children(func() {
			mui.Row(c).Grow(1).MinWidth(200).Gap(10).AlignItems(mui.Center).Children(func() {
				sectionIconBadge(c, lucide.Folder(), tk.Primary, 34, 17)
				mui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					mui.Text(c, "Album folder").FontSize(14).FontWeight(600)
					mui.Text(c, "Media in this folder is indexed in the active drive’s Library.").
						FontSize(12).TextColor(tk.TextSecondary)
				})
			})
			mui.Row(c).Gap(8).Shrink(0).Children(func() {
				action.Button(c, "Rescan album folder", action.ButtonProps{Size: lobetheme.Small}).
					Disabled(busy || !canScan || folder == "").OnClick(s.RescanAlbumFolder)
				action.Button(c, "Choose folder", action.ButtonProps{Size: lobetheme.Small}).
					Disabled(busy || !canScan).OnClick(s.chooseAlbumFolder)
			})
		})

		displayPath := folder
		pathColor := tk.TextSecondary
		if displayPath == "" {
			displayPath = "No album folder configured"
			pathColor = tk.TextTertiary
		}
		mui.Row(c).Padding(6, 12).Radius(8).Background(tk.BgLayout).
			Border(1, tk.BorderSecondary).AlignItems(mui.Center).Clip().Children(func() {
			mui.Text(c, displayPath).FontSize(12).Font("monospace").
				TextColor(pathColor).Grow(1).MinWidth(0).SingleLine().TruncateMiddle()
		})

		if !compact {
			mui.Text(c, "Choose a folder to load it, or rescan to add new files. Neither action moves files.").
				FontSize(11).TextColor(tk.TextTertiary)
		}
	})
}

// AlbumFolder returns the current source for in-place library indexing.
func (s *Screen) AlbumFolder() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.albumFolder
}

// RescanAlbumFolder indexes media from the configured album folder in place.
func (s *Screen) RescanAlbumFolder() {
	s.mu.Lock()
	if s.albumFolder != "" {
		s.startScanLocked(s.albumFolder, s.albumScannerFactory, true)
	}
	s.mu.Unlock()
	s.requestRedraw()
}

func (s *Screen) chooseAlbumFolder() {
	picker := s.directoryPicker
	if picker == nil {
		picker = func(defaultPath string) (string, error) {
			return openDirectoryChooser("Choose album folder", defaultPath)
		}
	}
	current := s.AlbumFolder()
	root := s.driveRoot
	go func() {
		path, err := picker(current)
		if err != nil || path == "" {
			return
		}
		path, err = scanDirectory(root, path)
		accepted := make(chan bool, 1)
		s.publish(func() {
			if s.isScanning || s.isExecuting {
				accepted <- false
				return
			}
			if err != nil {
				s.lastScanErr = err.Error()
				accepted <- false
				return
			}
			s.albumFolder = path
			if s.onAlbumFolderChanged == nil {
				s.startScanLocked(path, s.albumScannerFactory, true)
			}
			accepted <- true
		})
		if !<-accepted {
			return
		}
		if s.onAlbumFolderChanged != nil {
			// Dispatch the hook outside publish's lock: it reopens the library
			// and rebuilds this screen, which would deadlock from inside.
			apply := func() { s.onAlbumFolderChanged(path) }
			if s.update != nil {
				s.update(apply)
			} else {
				apply()
			}
			return
		}
	}()
}

var cardBorderTransition = mui.Animation{Duration: 200 * time.Millisecond, NonMotion: true}

func revealCard(c *mui.Context, tk *lobetheme.Tokens, key string, reveal *mediacard.Reveal, slot int, body func()) mui.Element {
	card := mui.Column(c).Key(key).Shrink(0).Gap(8).Padding(13, 18).Radius(14).
		Background(tk.BgContainer).Border(1, tk.BorderSecondary)
	card.Children(body)
	mediacard.ApplyReveal(c, card, reveal, slot)
	return card
}

func sectionIconBadge(c *mui.Context, icon *mui.SVG, color mui.Color, boxSize, iconSize float32) {
	mui.Row(c).Width(boxSize).Height(boxSize).Radius(boxSize*0.26).
		Background(color.Alpha(0.10)).Border(1, color.Alpha(0.22)).
		Center().Shrink(0).Children(func() {
		mui.Icon(c, icon).FontSize(iconSize).TextColor(color)
	})
}

func advancedButton(c *mui.Context, label string, tk *lobetheme.Tokens) bool {
	return action.Button(c, label, action.ButtonProps{Size: lobetheme.Small}).
		TextColor(tk.Text).Clicked()
}
