// Package mediabrowser provides the shared media tile grid, multi-selection
// state, context menu, and batch action bar used by the media library and album
// detail views.
package mediabrowser

import (
	"fmt"
	"time"

	mui "github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	lobemotion "github.com/lobehub/lobe-mygo/pkg/motion"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"painless/internal/domain"
	"painless/internal/format"
	"painless/internal/ui/components/mediacard"
	"painless/internal/ui/components/mediagrid"
	"painless/internal/ui/components/thumbcache"
)

// Actions handles the commands offered by media cards, the context menu, and
// the floating batch action bar.
type Actions interface {
	OpenInViewer(item domain.MediaItem, all []domain.MediaItem)
	AssignToAlbum(ids []int64)
	RemoveFromAlbum(ids []int64)
	Delete(ids []int64)
	Reveal(item domain.MediaItem)
	Inspect(item domain.MediaItem)
	StartScan()
}

// NoopActions discards commands when no handler is attached.
type NoopActions struct{}

func (NoopActions) OpenInViewer(domain.MediaItem, []domain.MediaItem) {}
func (NoopActions) AssignToAlbum([]int64)                             {}
func (NoopActions) RemoveFromAlbum([]int64)                           {}
func (NoopActions) Delete([]int64)                                    {}
func (NoopActions) Reveal(domain.MediaItem)                           {}
func (NoopActions) Inspect(domain.MediaItem)                          {}
func (NoopActions) StartScan()                                        {}

var actionBarTransition = mui.ElementTransition{
	Duration: 160 * time.Millisecond,
	Ease:     lobemotion.EaseOut,
	Enter:    &mui.Motion{Y: 8},
}

// Browser owns the virtualized grid state and multi-selection semantics shared
// across media browsing screens.
type Browser struct {
	Grid      mui.GridState
	Selected  int
	Pivot     int
	Selection mui.Selection[int64]

	items []domain.MediaItem
}

// New creates a Browser with wired GridState callbacks and cleared cursor state.
func New() *Browser {
	b := &Browser{
		Selected: -1,
		Pivot:    -1,
	}
	b.Grid.Key = func(i int) any {
		if i < 0 || i >= len(b.items) {
			return nil
		}
		return b.items[i].ID
	}
	b.Grid.Label = func(i int) string {
		if i < 0 || i >= len(b.items) {
			return ""
		}
		return format.BaseName(b.items[i].CurrentRelativePath)
	}
	b.Grid.Selected = &b.Selected
	b.Grid.Selection = &b.Selection
	return b
}

// Reset clears selection, cursor, and scroll state (e.g. when switching albums).
func (b *Browser) Reset() {
	b.Selection.Clear()
	b.Selected = -1
	b.Pivot = -1
	b.items = nil
	b.Grid = mui.GridState{
		Key:       b.Grid.Key,
		Label:     b.Grid.Label,
		Selected:  &b.Selected,
		Selection: &b.Selection,
	}
}

// ResetCursor clears the page-local cursor and range anchor while keeping
// cross-page selection intact.
func (b *Browser) ResetCursor() {
	b.Selected = -1
	b.Pivot = -1
}

// ClampSelected resets Selected if it is out of bounds for n items.
func (b *Browser) ClampSelected(n int) {
	if b.Selected >= n {
		b.Selected = -1
	}
}

// ClearSelection empties the active multi-selection.
func (b *Browser) ClearSelection() {
	b.Selection.Clear()
}

// SelectedIDs returns the IDs currently selected in the grid.
func (b *Browser) SelectedIDs() []int64 {
	ids := make([]int64, 0, b.Selection.Len())
	for id := range b.Selection.All() {
		ids = append(ids, id)
	}
	return ids
}

// RenderGrid builds the virtualized media grid and dispatches keyboard/double-click
// submit to OpenInViewer.
func (b *Browser) RenderGrid(
	c *mui.Context,
	items []domain.MediaItem,
	thumbs *thumbcache.Cache,
	reveal *mediacard.Reveal,
	actions Actions,
	readOnly bool,
) mui.Element {
	if actions == nil {
		actions = NoopActions{}
	}
	b.items = items
	cards := b.Cards(items, thumbs, reveal, actions, readOnly)
	grid := mediagrid.Grid(c, &b.Grid, cards).Grow(1)
	if grid.Submitted() && b.Selected >= 0 && b.Selected < len(items) {
		all := append([]domain.MediaItem(nil), items...)
		actions.OpenInViewer(items[b.Selected], all)
	}
	return grid
}

// Cards constructs the shared mediagrid.Item slice for items.
func (b *Browser) Cards(
	items []domain.MediaItem,
	thumbs *thumbcache.Cache,
	reveal *mediacard.Reveal,
	actions Actions,
	readOnly bool,
) []mediagrid.Item {
	if actions == nil {
		actions = NoopActions{}
	}
	cards := make([]mediagrid.Item, 0, len(items))
	for i, item := range items {
		cards = append(cards, b.card(i, item, items, thumbs, reveal, actions, readOnly))
	}
	return cards
}

func (b *Browser) card(
	i int,
	item domain.MediaItem,
	items []domain.MediaItem,
	thumbs *thumbcache.Cache,
	reveal *mediacard.Reveal,
	actions Actions,
	readOnly bool,
) mediagrid.Item {
	selected := b.Selection.Has(item.ID)
	duration := ""
	if item.DurationSeconds != nil && *item.DurationSeconds > 0 {
		duration = format.Duration(*item.DurationSeconds)
	}
	var bmp *mui.Bitmap
	if thumbs != nil {
		bmp = thumbs.Bitmap(item)
	}
	name := format.BaseName(item.CurrentRelativePath)
	return mediagrid.Item{
		Key:           item.ID,
		Label:         "card " + name,
		Name:          name,
		SizeLabel:     format.Bytes(uint64(item.FileSize)),
		DurationLabel: duration,
		Bitmap:        bmp,
		Selected:      selected,
		Menu:          ContextItems(selected, readOnly),
		OnClick:       func(mods mui.Modifiers) { b.cardClicked(i, item, items, mods, actions) },
		OnContext:     func(key string) { b.handleContext(key, item, items, actions) },
		Reveal:        reveal,
		RevealIndex:   i,
	}
}

func (b *Browser) cardClicked(i int, item domain.MediaItem, items []domain.MediaItem, mods mui.Modifiers, actions Actions) {
	switch {
	case mods&mui.Shift != 0:
		b.extendSelection(i, items)
	case mods&mui.Cmd != 0:
		b.toggleSelection(i, items)
	case b.Selection.Len() > 0:
		b.toggleSelection(i, items)
	default:
		b.Selected, b.Pivot = i, i
		all := append([]domain.MediaItem(nil), items...)
		actions.OpenInViewer(item, all)
	}
}

func (b *Browser) toggleSelection(i int, items []domain.MediaItem) {
	if i < 0 || i >= len(items) {
		return
	}
	key := items[i].ID
	if b.Selection.Has(key) {
		b.Selection.Remove(key)
	} else {
		b.Selection.Add(key)
	}
	b.Selected, b.Pivot = i, i
}

func (b *Browser) extendSelection(i int, items []domain.MediaItem) {
	if b.Pivot < 0 || b.Pivot >= len(items) {
		b.toggleSelection(i, items)
		return
	}
	b.Selection.Clear()
	for j := min(b.Pivot, i); j <= max(b.Pivot, i); j++ {
		b.Selection.Add(items[j].ID)
	}
	b.Selected = i
}

// ContextItems returns the shared right-click menu entries for a media tile.
func ContextItems(selected, readOnly bool) []overlay.MenuItem {
	selectItem := overlay.MenuItem{Key: "toggle", Label: "Select", Icon: lucide.CheckSquare()}
	if selected {
		selectItem = overlay.MenuItem{Key: "toggle", Label: "Deselect", Icon: lucide.Square()}
	}
	items := []overlay.MenuItem{
		{Key: "open", Label: "Open in Viewer", Icon: lucide.Image()},
		selectItem,
	}
	if !readOnly {
		items = append(items,
			overlay.MenuItem{Divider: true},
			overlay.MenuItem{Key: "assign", Label: "Assign to Album...", Icon: lucide.FolderPlus()},
			overlay.MenuItem{Key: "remove", Label: "Remove from Album", Icon: lucide.FolderMinus()},
		)
	}
	items = append(items,
		overlay.MenuItem{Divider: true},
		overlay.MenuItem{Key: "reveal", Label: "Reveal in File Manager", Icon: lucide.FolderOpen()},
		overlay.MenuItem{Key: "inspect", Label: "Inspect EXIF Metadata", Icon: lucide.Info()},
	)
	if !readOnly {
		items = append(items, overlay.MenuItem{Key: "delete", Label: "Delete", Icon: lucide.Trash2(), Danger: true})
	}
	return items
}

func (b *Browser) handleContext(key string, item domain.MediaItem, items []domain.MediaItem, actions Actions) {
	ids := b.SelectedIDs()
	if !b.Selection.Has(item.ID) {
		ids = []int64{item.ID}
	}
	switch key {
	case "open":
		all := append([]domain.MediaItem(nil), items...)
		actions.OpenInViewer(item, all)
	case "toggle":
		b.toggleSelectionByID(item.ID, items)
	case "assign":
		actions.AssignToAlbum(ids)
	case "remove":
		actions.RemoveFromAlbum(ids)
	case "reveal":
		actions.Reveal(item)
	case "inspect":
		actions.Inspect(item)
	case "delete":
		actions.Delete(ids)
		b.Selection.Clear()
	}
}

func (b *Browser) toggleSelectionByID(id int64, items []domain.MediaItem) {
	if b.Selection.Has(id) {
		b.Selection.Remove(id)
	} else {
		b.Selection.Add(id)
	}
	for i := range items {
		if items[i].ID == id {
			b.Selected, b.Pivot = i, i
			return
		}
	}
}

// RenderActionBar renders the floating batch action bar while one or more
// media items are selected.
func (b *Browser) RenderActionBar(c *mui.Context, key string, actions Actions, readOnly bool) {
	count := b.Selection.Len()
	if count == 0 {
		return
	}
	if actions == nil {
		actions = NoopActions{}
	}
	tk := lobetheme.TokensOf(c)
	bar := mui.Row(c.Key(key)).Shrink(0).Gap(8).Padding(10, 16).
		Radius(tk.BorderRadiusLG).Background(tk.BgElevated).Border(1, tk.Border).
		AlignItems(mui.Center).Transition(actionBarTransition)
	tk.Elevate(bar, lobetheme.BoxShadowTertiary)
	bar.Children(func() {
		mui.Row(c).AlignItems(mui.Center).Gap(6).Children(func() {
			mui.Icon(c, lucide.CheckSquare()).FontSize(14).TextColor(tk.Primary)
			mui.Text(c, fmt.Sprintf("%d selected", count)).FontSize(13).FontWeight(600).TextColor(tk.Text)
		})
		mui.Box(c).Grow(1)
		if !readOnly {
			if action.Button(c, "Move to Album...", action.ButtonProps{
				Variant: action.Primary, Size: lobetheme.Small,
			}).Clicked() {
				actions.AssignToAlbum(b.SelectedIDs())
			}
			if action.Button(c, "Remove from Album", action.ButtonProps{Size: lobetheme.Small}).Clicked() {
				actions.RemoveFromAlbum(b.SelectedIDs())
			}
			remove := action.Button(c, "Delete Selected", action.ButtonProps{Size: lobetheme.Small})
			remove.TextColor(tk.Error)
			if remove.Clicked() {
				actions.Delete(b.SelectedIDs())
				b.Selection.Clear()
			}
		}
		if action.ActionIcon(c, lucide.X(), action.ActionIconProps{
			Size: lobetheme.Small, Title: "Clear selection",
		}).Clicked() {
			b.Selection.Clear()
		}
	})
}
