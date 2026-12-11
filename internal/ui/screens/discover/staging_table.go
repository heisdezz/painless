package discover

import (
	"fmt"
	"time"

	mui "github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	lobemotion "github.com/lobehub/lobe-mygo/pkg/motion"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"painless/internal/domain"
	"painless/internal/format"
)

var stagedRowTransition = mui.ElementTransition{
	Duration: 160 * time.Millisecond,
	Ease:     lobemotion.EaseOut,
	Colors:   true,
	Enter:    &mui.Motion{Y: 4},
	Exit:     &mui.Motion{Collapse: true},
}

func (s *Screen) stagingTable(c *mui.Context, tk *lobetheme.Tokens) {
	s.mu.RLock()
	ops := append([]domain.StagedOperation(nil), s.stagedOps...)
	summary := s.summary
	albums := append([]string(nil), s.albums...)
	s.mu.RUnlock()

	// With nothing staged the table area is simply empty; no empty state.
	if len(ops) == 0 {
		return
	}

	albumMoves := 0
	for _, cnt := range summary.AlbumMoveCount {
		albumMoves += cnt
	}

	mui.Column(c).Key("staging-table").Grow(1).Basis(0).Gap(10).Padding(14, 16).Radius(14).
		Background(tk.BgContainer).Border(1, tk.BorderSecondary).Children(func() {
		// 1. Batch toolbar
		mui.Row(c).Shrink(0).Wrap().Gap(8).AlignItems(mui.Center).Children(func() {
			mui.Row(c).Grow(1).MinWidth(180).Wrap().Gap(8).AlignItems(mui.Center).Children(func() {
				mui.Text(c, fmt.Sprintf("%d items ready for consolidation", len(ops))).
					FontSize(13).FontWeight(600)
				if albumMoves > 0 {
					display.Tag(c, fmt.Sprintf("%d albums", albumMoves), display.TagProps{
						Size: lobetheme.Small, Color: display.TagBlue,
					})
				}
				if summary.UnknownCount > 0 {
					display.Tag(c, fmt.Sprintf("%d unknown", summary.UnknownCount), display.TagProps{
						Size: lobetheme.Small, Color: display.TagGray,
					})
				}
				if summary.DeleteCount > 0 {
					display.Tag(c, fmt.Sprintf("%d delete", summary.DeleteCount), display.TagProps{
						Size: lobetheme.Small, Color: display.TagRed,
					})
				}
			})

			mui.Row(c).Gap(8).Shrink(0).Children(func() {
				action.Button(c, "Send All to Unknown", action.ButtonProps{
					Variant: action.Default,
					Size:    lobetheme.Small,
				}).OnClick(func() {
					s.batchAssignUnknown()
				})

				action.Button(c, "Clear Staging", action.ButtonProps{
					Variant: action.Default,
					Size:    lobetheme.Small,
				}).TextColor(tk.Error).OnClick(func() {
					s.ClearStaging()
					s.requestRedraw()
				})
			})
		})

		// 2. Table Column Headers
		mui.Row(c).Shrink(0).Padding(6, 12).Gap(10).Background(tk.BgLayout).
			Radius(8).AlignItems(mui.Center).Children(func() {
			mui.Text(c, "File Name & Path").FontSize(11).FontWeight(600).
				TextColor(tk.TextSecondary).Grow(2).Basis(0).MinWidth(140)
			mui.Text(c, "Action").FontSize(11).FontWeight(600).
				TextColor(tk.TextSecondary).Width(76).Shrink(0)
			mui.Text(c, "Target Destination").FontSize(11).FontWeight(600).
				TextColor(tk.TextSecondary).Grow(2).Basis(0).MinWidth(140)
			mui.Text(c, "Remove").FontSize(11).FontWeight(600).
				TextColor(tk.TextSecondary).Width(48).Shrink(0)
		})

		// 3. Staged Rows List
		mui.Scroll(c).Grow(1).Basis(0).Children(func() {
			mui.Column(c).Gap(6).Children(func() {
				for _, op := range ops {
					s.stagedRow(c, tk, op, albums)
				}
			})
		})
	})
}

func (s *Screen) executingTablePlaceholder(c *mui.Context, tk *lobetheme.Tokens) {
	s.mu.RLock()
	cur, tot := s.execCurrent, s.execTotal
	s.mu.RUnlock()

	var pct float32
	if tot > 0 {
		pct = (float32(cur) / float32(tot)) * 100
	}

	mui.Column(c).Key("staging-executing").Grow(1).Basis(0).Center().Padding(24).Radius(14).
		Background(tk.BgContainer).Border(1, tk.BorderSecondary).Gap(12).Children(func() {
		mui.Text(c, "Consolidating Staged Files").FontSize(15).FontWeight(600)
		mui.Column(c).Width(360).MaxWidthPercent(100).Gap(6).Children(func() {
			feedback.Progress(c, pct, feedback.ProgressProps{
				Size:     lobetheme.Middle,
				Status:   feedback.ProgressActive,
				Label:    fmt.Sprintf("Processing item %d of %d...", cur, tot),
				ShowInfo: true,
			})
		})
		mui.Text(c, "Staging edits are locked until relocation finishes.").
			FontSize(12).TextColor(tk.TextSecondary)
	})
}

func (s *Screen) stagedRow(c *mui.Context, tk *lobetheme.Tokens, op domain.StagedOperation, albums []string) {
	baseName := format.BaseName(op.SourcePath)

	options := []field.SelectOption{
		{Value: "unknown", Label: "Unknown / Unassigned (unknown/)"},
	}
	for _, a := range albums {
		options = append(options, field.SelectOption{
			Value: "album:" + a,
			Label: "Album: " + a,
		})
	}
	options = append(options, field.SelectOption{
		Value: "delete",
		Label: "Mark for Deletion",
	})

	selectedVal := "unknown"
	if op.Action == domain.StageActionDelete {
		selectedVal = "delete"
	} else if op.TargetAlbumName != "" {
		selectedVal = "album:" + op.TargetAlbumName
	}

	row := mui.Row(c).Key(op.ID).Padding(8, 12).Radius(8).Gap(10).
		AlignItems(mui.Center).Transition(stagedRowTransition)
	bg := tk.BgLayout
	if row.Hovered() {
		bg = tk.FillTertiary
	}
	row.Background(bg).Border(1, tk.BorderSecondary).Children(func() {
		// File path & name
		mui.Column(c).Grow(2).Basis(0).MinWidth(140).Gap(2).Children(func() {
			mui.Text(c, baseName).FontSize(13).FontWeight(500).SingleLine().Ellipsis("...")
			mui.Text(c, op.SourcePath).FontSize(11).Font("monospace").
				TextColor(tk.TextTertiary).TruncateMiddle()
		})

		// Action tag
		mui.Row(c).Width(76).Shrink(0).Children(func() {
			tagColor := display.TagBlue
			tagText := "MOVE"
			if op.Action == domain.StageActionDelete {
				tagColor = display.TagRed
				tagText = "DELETE"
			}
			display.Tag(c, tagText, display.TagProps{
				Size:  lobetheme.Small,
				Color: tagColor,
			})
		})

		// Destination selector
		mui.Row(c).Grow(2).Basis(0).MinWidth(140).Children(func() {
			curVal := selectedVal
			field.Select(c, &curVal, field.SelectProps{
				Options: options,
				Size:    lobetheme.Small,
			}).FillWidth()

			if curVal != selectedVal {
				s.updateOpDestination(op.MediaID, curVal)
			}
		})

		// Remove icon button
		mui.Row(c).Width(48).Shrink(0).Center().Children(func() {
			action.ActionIcon(c, lucide.Trash2(), action.ActionIconProps{
				Size:   lobetheme.Small,
				Danger: true,
				Title:  "Remove from staging",
			}).OnClick(func() {
				s.unstageItem(op.MediaID)
			})
		})
	})
}

func (s *Screen) updateOpDestination(mediaID int64, val string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stager == nil {
		return
	}

	// Fetch existing op info to recreate with new destination
	ops := s.stager.ListOperations()
	for _, op := range ops {
		if op.MediaID == mediaID {
			item := domain.MediaItem{
				ID:                  op.MediaID,
				FileHash:            op.FileHash,
				CurrentRelativePath: op.SourcePath,
			}
			s.stager.Unstage(mediaID)

			if val == "delete" {
				s.stager.StageDelete(item)
			} else if val == "unknown" {
				s.stager.StageUnknown(item)
			} else if len(val) > 6 && val[:6] == "album:" {
				albumName := val[6:]
				var albumID *int64
				if id, ok := s.albumMap[albumName]; ok {
					albumID = &id
				}
				s.stager.StageMove(item, albumID, albumName)
			}
			break
		}
	}

	s.stagedOps = s.stager.ListOperations()
	s.summary = s.stager.Summary()
	s.requestRedraw()
}

func (s *Screen) unstageItem(mediaID int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stager != nil {
		s.stager.Unstage(mediaID)
		s.stagedOps = s.stager.ListOperations()
		s.summary = s.stager.Summary()
	}
	s.requestRedraw()
}

func (s *Screen) batchAssignUnknown() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stager == nil {
		return
	}
	ops := s.stager.ListOperations()
	for _, op := range ops {
		item := domain.MediaItem{
			ID:                  op.MediaID,
			FileHash:            op.FileHash,
			CurrentRelativePath: op.SourcePath,
		}
		s.stager.Unstage(op.MediaID)
		s.stager.StageUnknown(item)
	}
	s.stagedOps = s.stager.ListOperations()
	s.summary = s.stager.Summary()
	s.requestRedraw()
}
