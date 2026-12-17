package mediabrowser

import (
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"painless/internal/domain"
)

type stubActions struct {
	opened    domain.MediaItem
	openedN   int
	assigned  []int64
	removed   []int64
	deleted   []int64
	revealed  domain.MediaItem
	inspected domain.MediaItem
}

func (s *stubActions) OpenInViewer(item domain.MediaItem, all []domain.MediaItem) {
	s.opened = item
	s.openedN = len(all)
}
func (s *stubActions) AssignToAlbum(ids []int64)     { s.assigned = ids }
func (s *stubActions) RemoveFromAlbum(ids []int64)   { s.removed = ids }
func (s *stubActions) Delete(ids []int64)            { s.deleted = ids }
func (s *stubActions) Reveal(item domain.MediaItem)  { s.revealed = item }
func (s *stubActions) Inspect(item domain.MediaItem) { s.inspected = item }
func (s *stubActions) StartScan()                    {}

func sampleItems() []domain.MediaItem {
	dur := 42
	return []domain.MediaItem{
		{ID: 1, FileHash: "h1", CurrentRelativePath: "photos/cat.jpg", MimeType: "image/jpeg", FileSize: 2048},
		{ID: 2, FileHash: "h2", CurrentRelativePath: "photos/dog.png", MimeType: "image/png", FileSize: 4096},
		{ID: 3, FileHash: "h3", CurrentRelativePath: "videos/clip.mp4", MimeType: "video/mp4", FileSize: 8192, DurationSeconds: &dur},
	}
}

func TestBrowserCardsConsistentAndSelectionShared(t *testing.T) {
	b := New()
	actions := &stubActions{}
	items := sampleItems()

	// Verify shared card omits FormatLabel (consistent with library cards) and
	// uses int64 item.ID keys matching Grid.Key.
	cards := b.Cards(items, nil, nil, actions, false)
	if len(cards) != 3 {
		t.Fatalf("cards len = %d, want 3", len(cards))
	}
	for i, c := range cards {
		if c.FormatLabel != "" {
			t.Fatalf("card %d FormatLabel = %q, want empty", i, c.FormatLabel)
		}
		if c.Key != items[i].ID {
			t.Fatalf("card %d Key = %v, want %d", i, c.Key, items[i].ID)
		}
	}

	tt := mui.NewTester(func(c *mui.Context) {
		lobetheme.Apply(c)
		mui.Column(c).Fill().Children(func() {
			b.RenderGrid(c, items, nil, nil, actions, false)
			b.RenderActionBar(c, "test-action-bar", actions, false)
		})
	}, 900, 600)

	// Plain click opens viewer without selecting.
	if err := tt.Click("cat.jpg"); err != nil {
		t.Fatal(err)
	}
	if actions.opened.ID != 1 || actions.openedN != 3 {
		t.Fatalf("plain click opened (%+v, %d), want id 1 with 3 items", actions.opened, actions.openedN)
	}
	if b.Selection.Len() != 0 {
		t.Fatalf("selection after plain click = %d, want 0", b.Selection.Len())
	}

	// Cmd+click enters select mode without opening viewer.
	actions.opened = domain.MediaItem{}
	if err := tt.ClickWith(mui.Cmd, "cat.jpg"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if actions.opened.ID != 0 {
		t.Fatalf("Cmd+click opened viewer: %+v", actions.opened)
	}
	if b.Selection.Len() != 1 || !b.Selection.Has(1) {
		t.Fatalf("selection after Cmd+click = %v, want [1]", b.SelectedIDs())
	}
	if !tt.HasText("1 selected") || !tt.HasText("Move to Album...") || !tt.HasText("Remove from Album") {
		t.Fatalf("missing batch action bar controls: %q", tt.Texts())
	}

	// In select mode, plain click adds dog.png instead of opening viewer.
	if err := tt.Click("dog.png"); err != nil {
		t.Fatal(err)
	}
	if actions.opened.ID != 0 {
		t.Fatalf("select-mode click opened viewer: %+v", actions.opened)
	}
	if b.Selection.Len() != 2 {
		t.Fatalf("selection len = %d, want 2", b.Selection.Len())
	}

	// Batch action bar Move to Album... dispatches selected IDs.
	if err := tt.Click("Move to Album..."); err != nil {
		t.Fatal(err)
	}
	if len(actions.assigned) != 2 {
		t.Fatalf("assigned = %v, want 2 items", actions.assigned)
	}

	// Clear selection button resets selection.
	if err := tt.Click("Clear selection"); err != nil {
		t.Fatal(err)
	}
	if b.Selection.Len() != 0 {
		t.Fatalf("selection after clear = %d, want 0", b.Selection.Len())
	}
}

func TestBrowserContextMenuAndReadOnly(t *testing.T) {
	b := New()
	actions := &stubActions{}
	items := sampleItems()

	readOnly := false
	tt := mui.NewTester(func(c *mui.Context) {
		lobetheme.Apply(c)
		mui.Column(c).Fill().Children(func() {
			b.RenderGrid(c, items, nil, nil, actions, readOnly)
			b.RenderActionBar(c, "test-action-bar", actions, readOnly)
		})
	}, 900, 600)

	rect, ok := tt.Find("card cat.jpg")
	if !ok {
		t.Fatal("card cat.jpg not found")
	}
	tt.RightClickAt(rect.X+10, rect.Y+10)
	tt.Advance(time.Second)
	tt.Frame()
	if !tt.HasText("Assign to Album...") || !tt.HasText("Remove from Album") || !tt.HasText("Delete") {
		t.Fatalf("missing mutating context menu items: %q", tt.Texts())
	}
	if err := tt.Click("Assign to Album..."); err != nil {
		t.Fatal(err)
	}
	if len(actions.assigned) != 1 || actions.assigned[0] != 1 {
		t.Fatalf("context AssignToAlbum = %v, want [1]", actions.assigned)
	}

	// Read-only hides mutating menu entries while keeping view/select/reveal/inspect.
	readOnly = true
	tt.Frame()
	tt.RightClickAt(rect.X+10, rect.Y+10)
	tt.Advance(time.Second)
	tt.Frame()
	if tt.HasText("Assign to Album...") || tt.HasText("Remove from Album") || tt.HasText("Delete") {
		t.Fatalf("readOnly context menu should omit mutating actions: %q", tt.Texts())
	}
	if !tt.HasText("Open in Viewer") || !tt.HasText("Inspect EXIF Metadata") {
		t.Fatalf("readOnly context menu missing non-mutating actions: %q", tt.Texts())
	}
}

func TestBrowserDragSelectNormalAndSelectMode(t *testing.T) {
	b := New()
	actions := &stubActions{}
	items := sampleItems()

	tt := mui.NewTester(func(c *mui.Context) {
		lobetheme.Apply(c)
		mui.Column(c).Fill().Children(func() {
			b.RenderGrid(c, items, nil, nil, actions, false)
			b.RenderActionBar(c, "test-action-bar", actions, false)
		})
	}, 900, 600)

	r1, ok1 := tt.Find("card cat.jpg")
	r2, ok2 := tt.Find("card dog.png")
	r3, ok3 := tt.Find("card clip.mp4")
	if !ok1 || !ok2 || !ok3 {
		t.Fatal("missing cards")
	}

	// 1. Drag from empty space below/around or across cards 1 and 2 selects both without opening viewer.
	tt.Press(r1.X+4, r1.Y+4)
	tt.Move(r2.X+r2.W/2, r2.Y+r2.H/2)
	if !b.drag.active {
		t.Fatal("expected marquee drag to become active")
	}
	if actions.opened.ID != 0 {
		t.Fatalf("drag should not open viewer, got %+v", actions.opened)
	}
	if !b.Selection.Has(1) || !b.Selection.Has(2) || b.Selection.Has(3) {
		t.Fatalf("marquee drag selection = %v, want [1 2]", b.SelectedIDs())
	}

	// Shrinking marquee back off card 2 unselects card 2 before release.
	tt.Move(r1.X+20, r1.Y+20)
	if !b.Selection.Has(1) || b.Selection.Has(2) {
		t.Fatalf("shrunk marquee selection = %v, want [1]", b.SelectedIDs())
	}
	tt.Release(r1.X+20, r1.Y+20)
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if !b.Selection.Has(1) || b.Selection.Len() != 1 {
		t.Fatalf("selection after release = %v, want [1]", b.SelectedIDs())
	}

	// 2. While in select mode (item 1 already selected), dragging over items 2 and 3
	// preserves item 1 and adds items 2 and 3.
	tt.Press(r2.X+10, r2.Y+10)
	tt.Move(r3.X+r3.W/2, r3.Y+r3.H/2)
	tt.Release(r3.X+r3.W/2, r3.Y+r3.H/2)
	tt.Frame()
	if b.Selection.Len() != 3 || !b.Selection.Has(1) || !b.Selection.Has(2) || !b.Selection.Has(3) {
		t.Fatalf("select-mode drag selection = %v, want [1 2 3]", b.SelectedIDs())
	}

	// 3. Canceling a drag restores the pre-drag selection.
	b.Selection.Clear()
	b.Selection.Add(1)
	tt.Frame()
	tt.Press(r2.X+10, r2.Y+10)
	tt.Move(r3.X+r3.W/2, r3.Y+r3.H/2)
	if !b.Selection.Has(2) || !b.Selection.Has(3) {
		t.Fatalf("mid-drag selection = %v, want [1 2 3]", b.SelectedIDs())
	}
	tt.CancelPress()
	tt.Frame()
	if b.Selection.Len() != 1 || !b.Selection.Has(1) {
		t.Fatalf("canceled drag did not restore selection: %v", b.SelectedIDs())
	}

	// 4. Clicking empty background below cards without dragging clears selection.
	tt.ClickAt(r3.X+r3.W/2, r3.Y+r3.H+40)
	if b.Selection.Len() != 0 {
		t.Fatalf("clicking empty background did not clear selection: %v", b.SelectedIDs())
	}
}
