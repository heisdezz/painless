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

const dragThreshold float32 = 5

type dragState struct {
	down    bool
	active  bool
	startX  float32
	startY  float32
	curX    float32
	curY    float32
	mods    mui.Modifiers
	clicks  int
	hitIdx  int
	preDrag map[int64]struct{}
}

// Browser owns the virtualized grid state and multi-selection semantics shared
// across media browsing screens.
type Browser struct {
	Grid      mui.GridState
	Selected  int
	Pivot     int
	Selection mui.Selection[int64]

	items       []domain.MediaItem
	cardHandles map[int64]*mui.Handle
	drag        dragState
}

// New creates a Browser with wired GridState callbacks and cleared cursor state.
func New() *Browser {
	b := &Browser{
		Selected:    -1,
		Pivot:       -1,
		cardHandles: make(map[int64]*mui.Handle),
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
	b.drag = dragState{}
	clear(b.cardHandles)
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

// RenderGrid builds the virtualized media grid, supports marquee drag-selection,
// and dispatches keyboard/double-click submit to OpenInViewer.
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
	grid.HandleInput(func(ev mui.InputEvent) bool {
		return b.handleGridInput(c, items, actions, ev)
	})
	if b.drag.active {
		tk := lobetheme.TokensOf(c)
		grid.DrawOver(func(p *mui.Painter, r mui.Rect) {
			box := b.marqueeWindowRect(r)
			if box.W <= 0 && box.H <= 0 {
				return
			}
			p.Clip(r, 0, func() {
				p.Fill(box, tk.Primary.Alpha(0.12), tk.BorderRadiusXS)
				p.Stroke(box, tk.Primary.Alpha(0.75), tk.BorderRadiusXS, 1)
			})
		})
	}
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
	if len(b.cardHandles) > len(items)*2 {
		keep := make(map[int64]*mui.Handle, len(items))
		for _, item := range items {
			if h := b.cardHandles[item.ID]; h != nil {
				keep[item.ID] = h
			}
		}
		b.cardHandles = keep
	}
	cards := make([]mediagrid.Item, 0, len(items))
	for i, item := range items {
		cards = append(cards, b.card(i, item, items, thumbs, reveal, actions, readOnly))
	}
	return cards
}

func (b *Browser) cardHandle(id int64) *mui.Handle {
	if b.cardHandles == nil {
		b.cardHandles = make(map[int64]*mui.Handle)
	}
	h := b.cardHandles[id]
	if h == nil {
		h = &mui.Handle{}
		b.cardHandles[id] = h
	}
	return h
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
	pressed := b.drag.down && !b.drag.active && b.drag.hitIdx == i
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
		Pressed:       pressed,
		Handle:        b.cardHandle(item.ID),
		Menu:          ContextItems(selected, readOnly),
		OnClick:       func(mods mui.Modifiers) { b.cardClicked(i, item, items, mods, actions) },
		OnContext:     func(key string) { b.handleContext(key, item, items, actions) },
		Reveal:        reveal,
		RevealIndex:   i,
	}
}

func (b *Browser) handleGridInput(c *mui.Context, items []domain.MediaItem, actions Actions, ev mui.InputEvent) bool {
	switch ev.Kind {
	case mui.InputPointerDown:
		if ev.Button != 0 {
			return false
		}
		gridRect := b.Grid.Bounds(c)
		b.drag.down = true
		b.drag.active = false
		b.drag.startX, b.drag.startY = ev.X, ev.Y
		b.drag.curX, b.drag.curY = ev.X, ev.Y
		b.drag.mods = ev.Mods
		b.drag.clicks = ev.Clicks
		b.drag.hitIdx = b.hitCardAt(c, items, gridRect.X+ev.X, gridRect.Y+ev.Y)
		b.drag.preDrag = b.snapshotSelection()
		c.Invalidate()
		return true

	case mui.InputPointerMove:
		if !b.drag.down {
			return false
		}
		b.drag.curX, b.drag.curY = ev.X, ev.Y
		if !b.drag.active {
			dx, dy := ev.X-b.drag.startX, ev.Y-b.drag.startY
			if dx*dx+dy*dy < dragThreshold*dragThreshold {
				return true
			}
			b.drag.active = true
		}
		gridRect := b.Grid.Bounds(c)
		b.applyDragSelection(c, items, gridRect)
		c.Invalidate()
		return true

	case mui.InputPointerUp:
		if !b.drag.down {
			return false
		}
		wasActive := b.drag.active
		mods, clicks, hitDown := b.drag.mods, b.drag.clicks, b.drag.hitIdx
		preDrag := b.drag.preDrag
		if ev.Canceled {
			b.drag.down = false
			b.drag.active = false
			b.drag.preDrag = nil
			b.restoreSelection(preDrag)
			c.Invalidate()
			return true
		}
		gridRect := b.Grid.Bounds(c)
		if wasActive {
			b.drag.curX, b.drag.curY = ev.X, ev.Y
			b.applyDragSelection(c, items, gridRect)
			b.drag.down = false
			b.drag.active = false
			b.drag.preDrag = nil
			c.Invalidate()
			return true
		}
		b.drag.down = false
		b.drag.active = false
		b.drag.preDrag = nil
		hitIdx := b.hitCardAt(c, items, gridRect.X+ev.X, gridRect.Y+ev.Y)
		if hitIdx < 0 {
			hitIdx = hitDown
		}
		if hitIdx >= 0 && hitIdx < len(items) {
			if clicks >= 2 && b.Selection.Len() == 0 && mods == 0 {
				b.Selected, b.Pivot = hitIdx, hitIdx
				all := append([]domain.MediaItem(nil), items...)
				actions.OpenInViewer(items[hitIdx], all)
			} else {
				b.cardClicked(hitIdx, items[hitIdx], items, mods, actions)
			}
		} else if mods&(mui.Cmd|mui.Shift) == 0 && b.Selection.Len() > 0 {
			b.Selection.Clear()
			b.ResetCursor()
		}
		c.Invalidate()
		return true

	case mui.InputKeyDown:
		if b.drag.active && ev.Key == mui.KeyEscape {
			b.restoreSelection(b.drag.preDrag)
			b.drag.down = false
			b.drag.active = false
			b.drag.preDrag = nil
			c.Invalidate()
			return true
		}
		return false
	}
	return false
}

func (b *Browser) snapshotSelection() map[int64]struct{} {
	snap := make(map[int64]struct{}, b.Selection.Len())
	for id := range b.Selection.All() {
		snap[id] = struct{}{}
	}
	return snap
}

func (b *Browser) restoreSelection(snap map[int64]struct{}) {
	b.Selection.Clear()
	for id := range snap {
		b.Selection.Add(id)
	}
}

func (b *Browser) hitCardAt(c *mui.Context, items []domain.MediaItem, wx, wy float32) int {
	for i, item := range items {
		h := b.cardHandles[item.ID]
		if h == nil {
			continue
		}
		r := h.Bounds(c)
		if r.W <= 0 || r.H <= 0 {
			continue
		}
		if wx >= r.X && wx < r.X+r.W && wy >= r.Y && wy < r.Y+r.H {
			return i
		}
	}
	return -1
}

func (b *Browser) marqueeWindowRect(gridRect mui.Rect) mui.Rect {
	x0 := min(max(b.drag.startX, 0), gridRect.W)
	y0 := min(max(b.drag.startY, 0), gridRect.H)
	x1 := min(max(b.drag.curX, 0), gridRect.W)
	y1 := min(max(b.drag.curY, 0), gridRect.H)
	w := x1 - x0
	if w < 0 {
		w = -w
	}
	h := y1 - y0
	if h < 0 {
		h = -h
	}
	return mui.Rect{
		X: gridRect.X + min(x0, x1),
		Y: gridRect.Y + min(y0, y1),
		W: w,
		H: h,
	}
}

func (b *Browser) applyDragSelection(c *mui.Context, items []domain.MediaItem, gridRect mui.Rect) {
	marquee := b.marqueeWindowRect(gridRect)
	var hits []int
	for i, item := range items {
		h := b.cardHandles[item.ID]
		if h == nil {
			continue
		}
		r := h.Bounds(c)
		if r.W <= 0 || r.H <= 0 {
			continue
		}
		if rectsIntersect(marquee, r) {
			hits = append(hits, i)
		}
	}

	b.Selection.Clear()
	switch {
	case b.drag.mods&mui.Cmd != 0:
		for id := range b.drag.preDrag {
			b.Selection.Add(id)
		}
		for _, idx := range hits {
			id := items[idx].ID
			if _, had := b.drag.preDrag[id]; had {
				b.Selection.Remove(id)
			} else {
				b.Selection.Add(id)
			}
		}
	case b.drag.mods&mui.Shift != 0 || len(b.drag.preDrag) > 0:
		for id := range b.drag.preDrag {
			b.Selection.Add(id)
		}
		for _, idx := range hits {
			b.Selection.Add(items[idx].ID)
		}
	default:
		for _, idx := range hits {
			b.Selection.Add(items[idx].ID)
		}
	}
	if len(hits) > 0 {
		last := hits[len(hits)-1]
		b.Selected, b.Pivot = last, last
	}
}

func rectsIntersect(a, b mui.Rect) bool {
	return a.X < b.X+b.W && a.X+a.W > b.X && a.Y < b.Y+b.H && a.Y+a.H > b.Y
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
