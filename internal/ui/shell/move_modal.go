package shell

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	mui "github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"painless/internal/domain"
	"painless/internal/state"
	"painless/internal/storage"
	"painless/internal/ui/components/mediafilter"
)

type moveAlbumsResult struct {
	albums []domain.AlbumSummary
	err    error
}

type moveDoneResult struct {
	count      int
	targetName string
	err        error
}

type removeDoneResult struct {
	count int
	err   error
}

type moveToAlbumState struct {
	open        bool
	busy        bool
	mediaIDs    []int64
	excludeID   int64
	target      string
	search      mediafilter.DebouncedSearch
	albums      []domain.AlbumSummary
	loading     bool
	err         string
	albumsChan  chan moveAlbumsResult
	doneChan    chan moveDoneResult
	removeChan  chan removeDoneResult
	services    mui.Services
	media       *storage.MediaRepo
	albumRepo   *storage.AlbumRepo
	driveRoot   string
	albumFolder string
}

func newMoveToAlbumState() moveToAlbumState {
	return moveToAlbumState{
		albumsChan: make(chan moveAlbumsResult, 1),
		doneChan:   make(chan moveDoneResult, 1),
		removeChan: make(chan removeDoneResult, 1),
	}
}

func (m *moveToAlbumState) reset() {
	m.open = false
	m.busy = false
	m.mediaIDs = nil
	m.excludeID = 0
	m.target = ""
	m.search.Reset()
	m.albums = nil
	m.loading = false
	m.err = ""
	m.media = nil
	m.albumRepo = nil
	m.driveRoot = ""
	m.albumFolder = ""
}

func (s *Shell) openMoveToAlbumModal(
	ids []int64,
	albumRepo *storage.AlbumRepo,
	media *storage.MediaRepo,
	driveRoot, albumFolder string,
) {
	if len(ids) == 0 || albumRepo == nil || media == nil {
		return
	}
	var excludeID int64
	if s.store != nil && s.store.State.Screen() == state.ScreenAlbums && s.albums != nil {
		if sel := s.albums.SelectedAlbum(); sel != nil {
			excludeID = sel.ID
		}
	}
	m := &s.moveModal
	m.open = true
	m.busy = false
	m.mediaIDs = append([]int64(nil), ids...)
	m.excludeID = excludeID
	m.target = ""
	m.search.Reset()
	m.albums = nil
	m.loading = true
	m.err = ""
	m.albumRepo = albumRepo
	m.media = media
	m.driveRoot = driveRoot
	m.albumFolder = albumFolder

	ch, services := m.albumsChan, m.services
	go func() {
		list, err := albumRepo.List(context.Background())
		ch <- moveAlbumsResult{albums: list, err: err}
		services.Invalidate()
	}()
	if s.refresh != nil {
		s.refresh()
	}
	m.services.Invalidate()
}

func (s *Shell) closeMoveToAlbumModal() {
	s.moveModal.reset()
}

func (s *Shell) drainMoveModal() {
	m := &s.moveModal
	for {
		select {
		case r := <-m.albumsChan:
			m.loading = false
			if r.err != nil {
				m.err = r.err.Error()
			} else {
				m.albums = r.albums
			}
		case r := <-m.doneChan:
			m.busy = false
			if r.err != nil {
				m.err = r.err.Error()
			} else {
				m.reset()
				if s.catalog != nil {
					s.catalog.ClearSelection()
				}
				if s.albums != nil {
					s.albums.ClearSelection()
				}
				if s.store != nil {
					s.store.MediaChanged("")
				}
				if s.toaster != nil {
					s.toaster.Success("Moved to album", fmt.Sprintf("Moved %d item(s) to %q.", r.count, r.targetName))
				}
			}
		case r := <-m.removeChan:
			if r.err != nil {
				if s.toaster != nil {
					s.toaster.Error("Could not remove from album", r.err.Error())
				}
			} else {
				if s.catalog != nil {
					s.catalog.ClearSelection()
				}
				if s.albums != nil {
					s.albums.ClearSelection()
				}
				if s.store != nil {
					s.store.MediaChanged("")
				}
				if s.toaster != nil {
					s.toaster.Success("Removed from album", fmt.Sprintf("Removed %d item(s) from album.", r.count))
				}
			}
		default:
			return
		}
	}
}

func (s *Shell) moveToAlbumModal(c *mui.Context, tk *lobetheme.Tokens) {
	m := &s.moveModal
	m.services = c.Services()
	if !m.open {
		return
	}

	m.search.Sync(m.services)
	query := strings.ToLower(strings.TrimSpace(m.search.Committed))

	targets := make([]domain.AlbumSummary, 0, len(m.albums))
	for _, sum := range m.albums {
		if m.excludeID != 0 && sum.ID == m.excludeID {
			continue
		}
		if query != "" {
			nameMatch := strings.Contains(strings.ToLower(sum.Name), query)
			descMatch := sum.Description != nil && strings.Contains(strings.ToLower(*sum.Description), query)
			if !nameMatch && !descMatch {
				continue
			}
		}
		targets = append(targets, sum)
	}
	sort.SliceStable(targets, func(i, j int) bool {
		return strings.ToLower(targets[i].Name) < strings.ToLower(targets[j].Name)
	})

	confirmed := feedback.Modal(c, &m.open, feedback.ModalProps{
		Title:      "Move to Album",
		Width:      500,
		OkText:     "Move Items",
		CancelText: "Cancel",
	}, func() {
		mui.Column(c).Padding(8, 0).Gap(12).Children(func() {
			feedback.Alert(c, "Select Destination Album", feedback.AlertProps{
				Type:        feedback.Info,
				Variant:     feedback.Soft,
				Description: fmt.Sprintf("Choose an album for %d selected item(s).", len(m.mediaIDs)),
			})

			mui.Row(c).AlignItems(mui.Center).Children(func() {
				mui.Text(c, "Destination Album:").FontSize(12).FontWeight(600).TextColor(tk.TextSecondary)
				mui.Box(c).Grow(1)
				mui.Text(c, fmt.Sprintf("%d available", len(targets))).FontSize(11).TextColor(tk.TextTertiary)
			})

			field.SearchBar(c, &m.search.Query, field.SearchBarProps{
				Placeholder: "Search albums...",
				Variant:     field.InputFilled,
				Size:        lobetheme.Small,
			}).FillWidth()

			mui.Column(c).Height(220).Radius(tk.BorderRadius).Background(tk.BgLayout).
				Border(1, tk.BorderSecondary).Clip().Children(func() {
				if m.loading {
					mui.Column(c).Fill().Center().Padding(16).Children(func() {
						mui.Text(c, "Loading albums…").FontSize(12).TextColor(tk.TextTertiary)
					})
					return
				}
				if len(targets) == 0 {
					msg := "No albums available. Create an album first."
					if query != "" {
						msg = "No matching albums."
					}
					mui.Column(c).Fill().Center().Padding(16).Children(func() {
						mui.Text(c, msg).FontSize(12).TextColor(tk.TextTertiary)
					})
					return
				}
				mui.Scroll(c).Fill().Padding(4).Children(func() {
					mui.Column(c).Gap(2).Children(func() {
						for _, sum := range targets {
							m.targetRow(c, tk, sum)
						}
					})
				})
			})

			if m.err != "" {
				feedback.Alert(c, m.err, feedback.AlertProps{
					Type:    feedback.Error,
					Variant: feedback.Soft,
				})
			}
		})
	})

	if confirmed {
		if m.busy {
			m.open = true
			return
		}
		targetID, err := strconv.ParseInt(m.target, 10, 64)
		if err != nil || targetID == 0 {
			m.open = true
			m.err = "Please select a destination album."
			return
		}
		var targetName string
		for _, sum := range m.albums {
			if sum.ID == targetID {
				targetName = sum.Name
				break
			}
		}
		m.open = true
		m.busy = true
		m.err = ""

		ids := append([]int64(nil), m.mediaIDs...)
		albumRepo, media, driveRoot, albumFolder := m.albumRepo, m.media, m.driveRoot, m.albumFolder
		ch, services := m.doneChan, m.services
		go func() {
			err := moveMediaToAlbum(context.Background(), albumRepo, media, driveRoot, albumFolder, targetID, ids)
			ch <- moveDoneResult{count: len(ids), targetName: targetName, err: err}
			services.Invalidate()
		}()
	}
}

func (m *moveToAlbumState) targetRow(c *mui.Context, tk *lobetheme.Tokens, sum domain.AlbumSummary) {
	idStr := strconv.FormatInt(sum.ID, 10)
	selected := m.target == idStr

	row := mui.ButtonBase(c).Key(sum.ID).Label(sum.Name).Row().FillWidth().
		Padding(8, 10).Gap(8).Radius(tk.BorderRadiusSM).AlignItems(mui.Center).
		Cursor(mui.CursorPointer)
	bg, border := mui.Color{}, mui.Color{}
	switch {
	case selected:
		bg, border = tk.FillSecondary, tk.Primary
	case row.Hovered():
		bg = tk.FillTertiary
	}
	row.Background(bg).Border(1, border)

	row.Children(func() {
		name := mui.Text(c, sum.Name).FontSize(13).Grow(1).MinWidth(0).SingleLine().Ellipsis("...")
		if selected {
			name.FontWeight(600).TextColor(tk.Text)
		} else {
			name.TextColor(tk.TextSecondary)
		}
		display.Tag(c, fmt.Sprintf("%d items", sum.MediaCount), display.TagProps{
			Size:  lobetheme.Small,
			Color: display.TagGray,
		}).Shrink(0)
		if selected {
			mui.Icon(c, lucide.Check()).FontSize(14).TextColor(tk.Primary).Shrink(0)
		}
	})
	if row.Clicked() {
		m.target = idStr
		m.err = ""
	}
}

func moveMediaToAlbum(
	ctx context.Context,
	albumRepo *storage.AlbumRepo,
	media *storage.MediaRepo,
	driveRoot, albumFolder string,
	targetID int64,
	ids []int64,
) error {
	if albumRepo == nil || media == nil || len(ids) == 0 {
		return nil
	}
	targetAlbum, err := albumRepo.GetByID(ctx, targetID)
	if err != nil {
		return err
	}
	if targetAlbum == nil {
		return fmt.Errorf("target album %d does not exist", targetID)
	}

	if driveRoot != "" {
		repo := albumRepository{
			AlbumRepo:   albumRepo,
			media:       media,
			driveRoot:   driveRoot,
			albumFolder: albumFolder,
		}
		targetDirAbs, err := repo.resolveTargetAlbumDir(ctx, targetAlbum)
		if err != nil {
			return err
		}
		items := make([]domain.MediaItem, 0, len(ids))
		for _, id := range ids {
			item, err := media.GetByID(ctx, id)
			if err != nil {
				return err
			}
			if item != nil {
				items = append(items, *item)
			}
		}
		if _, err := repo.moveFilesToDir(ctx, items, targetDirAbs); err != nil {
			return err
		}
	}

	if _, err := media.MoveToAlbum(ctx, targetID, ids); err != nil {
		return err
	}
	return nil
}
