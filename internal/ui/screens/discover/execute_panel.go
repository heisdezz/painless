package discover

import (
	"fmt"
	"strconv"
	"time"

	mui "github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	lobemotion "github.com/lobehub/lobe-mygo/pkg/motion"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"painless/internal/domain"
	"painless/internal/fileops"
)

var executePanelTransition = mui.ElementTransition{
	Duration: 200 * time.Millisecond,
	Ease:     lobemotion.EaseOut,
	Enter:    &mui.Motion{Y: 10},
	Exit:     &mui.Motion{Y: 10},
}

func (s *Screen) executePanel(c *mui.Context, tk *lobetheme.Tokens) {
	s.mu.RLock()
	opsCount := len(s.stagedOps)
	summary := s.summary
	scanning := s.isScanning
	executing := s.isExecuting
	execFinished := s.execFinished
	execReport := s.execReport
	execErr := s.execErr
	execCurrent, execTotal := s.execCurrent, s.execTotal
	dismissed := s.execBannerDismissed
	s.mu.RUnlock()

	if executing {
		var pct float32
		if execTotal > 0 {
			pct = (float32(execCurrent) / float32(execTotal)) * 100
		}
		mui.Column(c).Key("execute-progress").Shrink(0).Padding(12, 16).
			Background(tk.BgContainer).Border(1, tk.BorderSecondary).Radius(12).Children(func() {
			feedback.Progress(c, pct, feedback.ProgressProps{
				Size:     lobetheme.Small,
				Status:   feedback.ProgressActive,
				Label:    fmt.Sprintf("Consolidating staged operations (%d of %d)...", execCurrent, execTotal),
				ShowInfo: true,
			})
		})
		return
	}

	if opsCount == 0 {
		if execFinished && !dismissed {
			title, desc, alertType := consolidationResultBanner(execReport, execErr)
			feedback.Alert(c.Key("execute-result-banner"), title, feedback.AlertProps{
				Type:        alertType,
				Variant:     feedback.Soft,
				Description: desc,
				Closed:      &dismissed,
				Selectable:  execErr != "",
			})
			if dismissed {
				s.mu.Lock()
				s.execBannerDismissed = true
				s.mu.Unlock()
			}
		}
		return
	}

	albumCount := 0
	for _, cnt := range summary.AlbumMoveCount {
		albumCount += cnt
	}
	unknownCount := summary.UnknownCount
	deleteCount := summary.DeleteCount

	desc := fmt.Sprintf("%d items queued: %d into albums, %d into unknown/, %d for deletion.",
		opsCount, albumCount, unknownCount, deleteCount)

	mui.Row(c).Key("execute-panel").Shrink(0).Gap(12).Padding(12, 16).
		Background(tk.BgContainer).Border(1, tk.BorderSecondary).
		Radius(12).AlignItems(mui.Center).Transition(executePanelTransition).Children(func() {
		mui.Column(c).Grow(1).MinWidth(0).Children(func() {
			feedback.Alert(c, "Staging Ready", feedback.AlertProps{
				Type:        feedback.Info,
				Variant:     feedback.Soft,
				Description: desc,
			})
		})

		action.Button(c, "Consolidate & Execute", action.ButtonProps{
			Variant: action.Primary,
			Size:    lobetheme.Middle,
		}).Shrink(0).Disabled(scanning).OnClick(func() {
			s.mu.Lock()
			s.modalOpen = true
			s.isExecuting = false
			s.execFinished = false
			s.execReport = nil
			s.execErr = ""
			s.mu.Unlock()
			s.requestRedraw()
		})
	})
}

func consolidationResultBanner(report *fileops.ExecutionReport, execErr string) (title, desc string, alertType feedback.AlertType) {
	if execErr != "" || (report != nil && report.FailedCount > 0) {
		moved, deleted, failed := 0, 0, 0
		if report != nil {
			moved, deleted, failed = report.MovedCount, report.DeletedCount, report.FailedCount
		}
		if moved+deleted > 0 {
			title = "Consolidation Completed with Errors"
			alertType = feedback.Warning
		} else {
			title = "Consolidation Failed"
			alertType = feedback.Error
		}
		desc = fmt.Sprintf("Moved %d files, deleted %d items, failed %d.", moved, deleted, failed)
		if execErr != "" {
			desc += " " + execErr
		}
		return title, desc, alertType
	}
	if report != nil {
		return "Consolidation Complete",
			fmt.Sprintf("Successfully moved %d files and deleted %d items.", report.MovedCount, report.DeletedCount),
			feedback.Success
	}
	return "Consolidation Complete", "Staged operations finished.", feedback.Success
}

func (s *Screen) confirmModal(c *mui.Context, tk *lobetheme.Tokens) {
	if !s.modalOpen {
		return
	}

	s.mu.RLock()
	executing := s.isExecuting
	execFinished := s.execFinished
	execCurrent, execTotal := s.execCurrent, s.execTotal
	execReport := s.execReport
	execErr := s.execErr
	totalOps := len(s.stagedOps)
	summary := s.summary
	s.mu.RUnlock()

	okText := "Confirm & Execute"
	cancelText := "Cancel"
	if execFinished {
		okText = "Done"
		cancelText = "Close"
	}
	if executing {
		okText = "Working..."
	}

	confirmed := feedback.Modal(c, &s.modalOpen, feedback.ModalProps{
		Title:      "Consolidate Files on Drive",
		Width:      540,
		OkText:     okText,
		CancelText: cancelText,
	}, func() {
		mui.Column(c).Padding(8, 0).Gap(14).Children(func() {
			if executing {
				var pct float32
				if execTotal > 0 {
					pct = (float32(execCurrent) / float32(execTotal)) * 100
				}
				feedback.Progress(c, pct, feedback.ProgressProps{
					Size:     lobetheme.Small,
					Status:   feedback.ProgressActive,
					Color:    tk.Primary,
					Label:    fmt.Sprintf("Relocating item %d of %d...", execCurrent, execTotal),
					ShowInfo: true,
				})
				mui.Text(c, "Please keep the drive connected while operations are in progress.").
					FontSize(12).TextColor(tk.TextTertiary)
				return
			}

			if execFinished {
				title, desc, alertType := consolidationResultBanner(execReport, execErr)
				feedback.Alert(c, title, feedback.AlertProps{
					Type:        alertType,
					Variant:     feedback.Soft,
					Description: desc,
					Selectable:  execErr != "",
				})
				if totalOps > 0 {
					mui.Text(c, fmt.Sprintf("%d remaining items stay queued in staging so you can retry.", totalOps)).
						FontSize(12).TextColor(tk.TextSecondary)
				}
				return
			}

			// Pre-execution confirmation prompt
			mui.Text(c, "You are about to physically reorganize staged media files on your external drive.").
				FontSize(13).FontWeight(500)

			feedback.Alert(c, "Physical Relocation Warning", feedback.AlertProps{
				Type:        feedback.Warning,
				Variant:     feedback.Soft,
				Description: "Files will be moved into structured directories (albums/ and unknown/). Existing filenames with duplicate contents will be preserved, and name collisions will be safely suffixed.",
			})

			albumOps := totalOps - summary.UnknownCount - summary.DeleteCount
			mui.Column(c).Gap(6).Padding(10, 14).Radius(8).Background(tk.BgLayout).
				Border(1, tk.BorderSecondary).Children(func() {
				modalSummaryRow(c, tk, "Total operations", strconv.Itoa(totalOps), tk.Text)
				modalSummaryRow(c, tk, "Named album moves", strconv.Itoa(albumOps), tk.Primary)
				modalSummaryRow(c, tk, "Unorganized (unknown/)", strconv.Itoa(summary.UnknownCount), tk.TextSecondary)
				if summary.DeleteCount > 0 {
					modalSummaryRow(c, tk, "Scheduled for deletion", strconv.Itoa(summary.DeleteCount), tk.Error)
				}
			})

			if execErr != "" {
				feedback.Alert(c, execErr, feedback.AlertProps{
					Type:       feedback.Error,
					Variant:    feedback.Soft,
					Selectable: true,
				})
			}
		})
	})

	if confirmed {
		if execFinished {
			s.mu.Lock()
			s.modalOpen = false
			s.execFinished = false
			s.mu.Unlock()
			s.requestRedraw()
			return
		}

		if !executing {
			s.runConsolidation()
		}
	}
}

func modalSummaryRow(c *mui.Context, tk *lobetheme.Tokens, label, value string, valueColor mui.Color) {
	mui.Row(c).Gap(12).AlignItems(mui.Center).Children(func() {
		mui.Text(c, label).FontSize(12).TextColor(tk.TextSecondary).Grow(1)
		mui.Text(c, value).FontSize(12).FontWeight(600).TextColor(valueColor).FontFeatures("tnum")
	})
}

func (s *Screen) runConsolidation() {
	s.mu.Lock()
	if s.closed || s.isExecuting || s.isScanning || len(s.stagedOps) == 0 {
		s.mu.Unlock()
		return
	}
	s.isExecuting = true
	s.execFinished = false
	s.execCurrent = 0
	s.execTotal = len(s.stagedOps)
	s.execErr = ""

	driveRoot := s.driveRoot
	if driveRoot == "" {
		driveRoot = s.targetPath
	}
	s.jobs.Add(1)
	s.mu.Unlock()

	go func() {
		defer s.jobs.Done()
		report, err := s.stager.Execute(s.ctx, driveRoot, s.mediaStore, s.albumStore, func(cur, tot int, _ domain.StagedOperation) {
			s.publish(func() {
				s.execCurrent = cur
				s.execTotal = tot
			})
		})

		s.publish(func() {
			s.isExecuting = false
			s.execFinished = true
			s.execReport = report
			if err != nil {
				s.execErr = err.Error()
			}
			// Completed moves must not be replayed. Leave failed items queued.
			for _, op := range s.stager.ListOperations() {
				if op.Status == domain.StageStatusDone {
					s.stager.Unstage(op.MediaID)
				}
			}
			s.stagedOps = s.stager.ListOperations()
			s.summary = s.stager.Summary()
			if s.store != nil {
				s.store.MediaChanged("")
			}
		})
	}()
}
