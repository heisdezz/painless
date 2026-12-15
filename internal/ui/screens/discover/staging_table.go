package discover

import (
	"fmt"
	"sort"
	"strings"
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
	expanded := s.stagingExpanded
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
				toggleLabel := "Show All"
				if expanded {
					toggleLabel = "Summary"
				}
				action.Button(c, toggleLabel, action.ButtonProps{
					Variant: action.Default,
					Size:    lobetheme.Small,
				}).OnClick(func() {
					s.mu.Lock()
					s.stagingExpanded = !s.stagingExpanded
					s.mu.Unlock()
					s.requestRedraw()
				})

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

		if !expanded {
			s.stagingSummaryView(c, tk, summary)
			return
		}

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

		// 3. Virtualized Staged Rows List
		s.stagingList.Key = func(i int) any { return ops[i].ID }
		mui.List(c, &s.stagingList, len(ops), func(i int) {
			mui.Column(c).Padding(0, 0, 6, 0).Children(func() {
				s.stagedRow(c, tk, ops[i], albums)
			})
		}).Grow(1).Basis(0)
	})
}

type stagingSummaryGroup struct {
	label string
	count int
	color display.TagColor
	tag   string
}

func (s *Screen) stagingSummaryView(c *mui.Context, tk *lobetheme.Tokens, summary domain.StagingSummary) {
	groups := make([]stagingSummaryGroup, 0, len(summary.AlbumMoveCount)+2)
	albumNames := make([]string, 0, len(summary.AlbumMoveCount))
	for name, cnt := range summary.AlbumMoveCount {
		if cnt > 0 {
			albumNames = append(albumNames, name)
		}
	}
	sort.Slice(albumNames, func(i, j int) bool {
		ci, cj := summary.AlbumMoveCount[albumNames[i]], summary.AlbumMoveCount[albumNames[j]]
		if ci != cj {
			return ci > cj
		}
		return strings.ToLower(albumNames[i]) < strings.ToLower(albumNames[j])
	})
	for _, name := range albumNames {
		groups = append(groups, stagingSummaryGroup{
			label: "Album: " + name,
			count: summary.AlbumMoveCount[name],
			color: display.TagBlue,
			tag:   "MOVE",
		})
	}
	if summary.UnknownCount > 0 {
		groups = append(groups, stagingSummaryGroup{
			label: "Unknown / Unassigned (unknown/)",
			count: summary.UnknownCount,
			color: display.TagGray,
			tag:   "MOVE",
		})
	}
	if summary.DeleteCount > 0 {
		groups = append(groups, stagingSummaryGroup{
			label: "Marked for Deletion",
			count: summary.DeleteCount,
			color: display.TagRed,
			tag:   "DELETE",
		})
	}

	mui.Scroll(c).Grow(1).Basis(0).Children(func() {
		mui.Column(c).Gap(6).Children(func() {
			for _, g := range groups {
				g := g
				row := mui.ButtonBase(c).Key(g.label).Row().FillWidth().Padding(8, 12).Gap(10).
					Radius(8).AlignItems(mui.Center).Cursor(mui.CursorPointer)
				bg := tk.BgLayout
				if row.Hovered() {
					bg = tk.FillTertiary
				}
				row.Background(bg).Border(1, tk.BorderSecondary).Children(func() {
					display.Tag(c, g.tag, display.TagProps{Size: lobetheme.Small, Color: g.color}).Shrink(0)
					mui.Text(c, g.label).FontSize(13).FontWeight(500).Grow(1).MinWidth(0).SingleLine().Ellipsis("...")
					mui.Text(c, fmt.Sprintf("%d items", g.count)).FontSize(12).TextColor(tk.TextSecondary).Shrink(0)
				})
				if row.Clicked() {
					s.mu.Lock()
					s.stagingExpanded = true
					s.mu.Unlock()
					s.requestRedraw()
				}
			}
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
