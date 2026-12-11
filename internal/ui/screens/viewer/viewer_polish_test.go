package viewer

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"
)

type failingFileOpener struct{}

func (failingFileOpener) ReadFile(string) ([]byte, error) {
	return nil, errors.New("read failed")
}

func testPhotoPNG(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			fx := float64(x) / float64(max(w-1, 1))
			fy := float64(y) / float64(max(h-1, 1))
			r := uint8(38 + fx*110 + (1-fy)*40)
			g := uint8(64 + fy*90 + fx*30)
			b := uint8(110 + (1-fx)*85)
			// Subtle warm sun disc in upper-right for visual focal contrast.
			dx := fx - 0.72
			dy := fy - 0.30
			if dx*dx+dy*dy < 0.018 {
				r, g, b = 242, 198, 120
			}
			img.Set(x, y, color.RGBA{R: r, G: g, B: b, A: 255})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func TestViewer_DrawerToggleAnimatesAndSettles(t *testing.T) {
	items := testMediaItems()
	screen := New(Options{FileOpener: &mockFileOpener{}})
	screen.OpenItem(items[0], items)

	tt := mui.NewTester(screen.View, 1000, 700)
	tt.Advance(50 * time.Millisecond)

	if !tt.HasText("FILE ATTRIBUTES") {
		t.Fatal("expected metadata rail to start open")
	}

	if err := tt.Click("Toggle Media Details"); err != nil {
		t.Fatal(err)
	}
	if !tt.FramePending() {
		t.Fatal("expected closing metadata rail to animate")
	}

	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if tt.HasText("FILE ATTRIBUTES") {
		t.Fatal("expected metadata rail to unmount after exit animation")
	}

	// Re-open via keyboard shortcut 'i'.
	tt.Key(0, mui.KeyI)
	if !tt.FramePending() {
		t.Fatal("expected opening metadata rail to animate")
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("FILE ATTRIBUTES") {
		t.Fatal("expected metadata rail to reopen via shortcut")
	}
}

func TestViewer_ImageZoomHUDAndShortcuts(t *testing.T) {
	items := testMediaItems()
	screen := New(Options{FileOpener: &mockFileOpener{}})
	screen.OpenItem(items[0], items)

	tt := mui.NewTester(screen.View, 1000, 700)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()

	if !tt.HasText("100%") {
		t.Fatalf("expected 100%% zoom HUD on image stage, got: %q", tt.Texts())
	}

	if err := tt.Click("Zoom In"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(250 * time.Millisecond)
	tt.Frame()

	screen.mu.RLock()
	zoomAfterClick := screen.imageZoom
	screen.mu.RUnlock()
	if zoomAfterClick <= 1 {
		t.Fatalf("expected Zoom In button to zoom image, got %v", zoomAfterClick)
	}
	if !tt.HasText("125%") {
		t.Fatalf("expected 125%% readout after Zoom In, got: %q", tt.Texts())
	}

	// Fit to Screen button appears when zoomed > 1x.
	if err := tt.Click("Fit to Screen"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("100%") {
		t.Fatalf("expected 100%% after Fit to Screen, got: %q", tt.Texts())
	}

	// Keyboard zoom in / out / reset.
	tt.Key(0, mui.KeyEqual)
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("125%") {
		t.Fatalf("expected KeyEqual to zoom to 125%%, got: %q", tt.Texts())
	}
	tt.Key(0, mui.Key0)
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("100%") {
		t.Fatalf("expected Key0 to reset to 100%%, got: %q", tt.Texts())
	}
}

func TestViewer_ImageDragPanAndDoubleClickZoom(t *testing.T) {
	screen := New(Options{})
	// Double-click zooms in at (200, 150).
	screen.handleImageInput(mui.InputEvent{Kind: mui.InputPointerDown, Button: 0, Clicks: 2, X: 200, Y: 150})
	if !near(screen.imageZoom, 2) {
		t.Fatalf("double-click zoom = %v, want 2", screen.imageZoom)
	}

	// Drag pans while zoomed.
	screen.handleImageInput(mui.InputEvent{Kind: mui.InputPointerDown, Button: 0, Clicks: 1, X: 100, Y: 100})
	screen.handleImageInput(mui.InputEvent{Kind: mui.InputPointerMove, Button: 0, X: 140, Y: 125})
	screen.handleImageInput(mui.InputEvent{Kind: mui.InputPointerUp, Button: 0, X: 140, Y: 125})
	if !near(screen.imagePanX, -120) || !near(screen.imagePanY, -100) {
		t.Fatalf("image pan after drag = (%v, %v), want (-120, -100)", screen.imagePanX, screen.imagePanY)
	}

	// Double-click again resets zoom and pan.
	screen.handleImageInput(mui.InputEvent{Kind: mui.InputPointerDown, Button: 0, Clicks: 2, X: 200, Y: 150})
	if !near(screen.imageZoom, 1) || !near(screen.imagePanX, 0) || !near(screen.imagePanY, 0) {
		t.Fatalf("second double-click = (%v, %v, %v), want (1, 0, 0)", screen.imageZoom, screen.imagePanX, screen.imagePanY)
	}
}

func TestViewer_SpaceTogglesVideoPlayback(t *testing.T) {
	screen, player, _ := newPlayingViewer(t, &mockThrottler{})
	tt := mui.NewTester(screen.View, 1000, 700)
	tt.Frame()

	if !player.Playing() {
		t.Fatal("expected video to start playing")
	}
	tt.Key(0, mui.KeySpace)
	tt.Frame()
	if player.Playing() {
		t.Fatal("expected Space to pause video")
	}
	tt.Key(0, mui.KeySpace)
	tt.Frame()
	if !player.Playing() {
		t.Fatal("expected Space to resume video")
	}
}

func TestViewer_ErrorStates(t *testing.T) {
	closed := false
	screen := New(Options{
		OnClose: func() { closed = true },
	})
	screen.Open(42) // nil source sets loadErr

	tt := mui.NewTester(screen.View, 1000, 700)
	if !tt.HasText("Unable to load media") {
		t.Fatalf("expected load error title, got: %q", tt.Texts())
	}
	if err := tt.Click("Back to Library"); err != nil {
		t.Fatal(err)
	}
	if !closed {
		t.Fatal("expected Back to Library on error state to invoke OnClose")
	}

	items := testMediaItems()
	screen2 := New(Options{FileOpener: failingFileOpener{}})
	screen2.OpenItem(items[0], items)
	tt2 := mui.NewTester(screen2.View, 1000, 700)
	tt2.Advance(100 * time.Millisecond)
	tt2.Frame()
	if !tt2.HasText("Unable to load image") {
		t.Fatalf("expected image decode error text, got: %q", tt2.Texts())
	}
}

func TestViewer_VisualSnapshots(t *testing.T) {
	outDir := os.Getenv("VIEWER_ARTIFACT_DIR")
	if outDir == "" {
		outDir = t.TempDir()
	}

	items := testMediaItems()
	opener := &mockFileOpener{
		files: map[string][]byte{
			items[0].CurrentRelativePath: testPhotoPNG(640, 420),
		},
	}

	// Dark theme: image viewer with HUD & metadata rail.
	screen := New(Options{FileOpener: opener})
	screen.OpenItem(items[0], items)
	tt := mui.NewTesterWith(screen.View, 1100, 700, mui.TesterOptions{Dark: true})
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	writePNG(t, filepath.Join(outDir, "viewer_dark_image.png"), tt.Image())

	// Light theme: image viewer zoomed in with metadata rail.
	tt.SetDark(false)
	_ = tt.Click("Zoom In")
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	writePNG(t, filepath.Join(outDir, "viewer_light_image_zoomed.png"), tt.Image())

	// Dark theme: video player with live frame + zoomed badge + metadata rail.
	vidScreen, _, _ := newPlayingViewer(t, &mockThrottler{})
	ttVid := mui.NewTesterWith(vidScreen.View, 1100, 700, mui.TesterOptions{Dark: true})
	ttVid.Advance(100 * time.Millisecond)
	ttVid.Wheel(400, 300, 0, -1)
	ttVid.Frame()
	writePNG(t, filepath.Join(outDir, "viewer_dark_video.png"), ttVid.Image())

	// Reset zoom and close inspector rail smoothly to verify full-bleed stage.
	vidScreen.resetVideoZoom()
	vidScreen.ToggleDrawer()
	ttVid.Advance(300 * time.Millisecond)
	ttVid.Frame()
	writePNG(t, filepath.Join(outDir, "viewer_dark_video_fullbleed.png"), ttVid.Image())
}
