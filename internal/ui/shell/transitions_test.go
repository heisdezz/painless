package shell

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"painless/internal/domain"
	"painless/internal/state"
	"painless/internal/ui/screens/viewer"
)

func seedTestDrive(store *state.Store) {
	store.ApplyDrives([]domain.DriveInfo{{
		ID:             "t7",
		Name:           "Samsung T7",
		Type:           domain.DriveTypeExternal,
		Status:         domain.DriveStatusMounted,
		TotalBytes:     2 << 40,
		FreeBytes:      800 << 30,
		UsedPercentage: 61,
		HasLibrary:     true,
	}})
}

func TestShellScreenSwitchTransitionProgresses(t *testing.T) {
	shell, store := newTestShell()
	tt := mui.NewTester(shell.View, 1200, 800)
	tt.Advance(300 * time.Millisecond)

	if err := tt.Click("Library"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if tt.FramePending() {
		t.Fatal("expected animations to settle after Library transition")
	}

	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	if store.State.Screen() != state.ScreenSettings {
		t.Fatalf("screen = %q, want settings", store.State.Screen())
	}
	if !tt.FramePending() {
		t.Fatal("expected screen mount transition to request animation frames")
	}

	const subtitle = "Backups, mobile pairing and application preferences."
	r0, ok := tt.Find(subtitle)
	if !ok {
		t.Fatalf("missing settings subtitle on mount: %q", tt.Texts())
	}

	tt.Advance(60 * time.Millisecond)
	if !tt.FramePending() {
		t.Fatal("expected transition to still be animating at 60ms")
	}
	rMid, ok := tt.Find(subtitle)
	if !ok {
		t.Fatal("settings subtitle disappeared mid-transition")
	}
	if rMid.Y >= r0.Y {
		t.Fatalf("expected upward slide during mount: startY=%v midY=%v", r0.Y, rMid.Y)
	}

	tt.Advance(200 * time.Millisecond)
	if tt.FramePending() {
		t.Fatal("expected screen mount transition to settle after 260ms")
	}
	rEnd, ok := tt.Find(subtitle)
	if !ok {
		t.Fatal("settings subtitle missing after transition settled")
	}
	if rEnd.Y >= rMid.Y {
		t.Fatalf("expected subtitle to finish settling upward: midY=%v endY=%v", rMid.Y, rEnd.Y)
	}
	if diff := r0.Y - rEnd.Y; diff < 5.5 || diff > 6.5 {
		t.Fatalf("total mount slide = %v, want ~6 DIP", diff)
	}
}

func TestShellScreenSwitchReduceMotionSkipsSlide(t *testing.T) {
	shell, _ := newTestShell()
	tt := mui.NewTesterWith(shell.View, 1200, 800, mui.TesterOptions{
		Preferences: mui.Preferences{ReduceMotion: true},
	})
	tt.Advance(300 * time.Millisecond)

	if err := tt.Click("Library"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)

	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	const subtitle = "Backups, mobile pairing and application preferences."
	r0, ok := tt.Find(subtitle)
	if !ok {
		t.Fatalf("missing settings subtitle: %q", tt.Texts())
	}
	tt.Advance(250 * time.Millisecond)
	rEnd, ok := tt.Find(subtitle)
	if !ok {
		t.Fatal("missing settings subtitle after fade")
	}
	if r0.Y != rEnd.Y {
		t.Fatalf("ReduceMotion moved Y from %v to %v, want in-place fade", r0.Y, rEnd.Y)
	}
}

func TestShellAllRoutesKeyedAndViewerUnmountsImmediately(t *testing.T) {
	shell, store := newTestShell()
	throttler := &lifecycleThrottler{}
	shell.SetViewer(viewer.New(viewer.Options{Throttler: throttler}))

	tt := mui.NewTester(shell.View, 1200, 800)
	tt.Advance(300 * time.Millisecond)

	routes := []struct {
		screen state.Screen
		expect string
	}{
		{state.ScreenCatalog, "Browse everything indexed on the active drive."},
		{state.ScreenAlbums, "No albums yet"},
		{state.ScreenDiscover, "Scan a drive and review the staged changes before applying them."},
		{state.ScreenSettings, "Backups unavailable"},
		{state.ScreenLogs, "Auto-scroll"},
		{state.ScreenViewer, "No media selected"},
	}

	for _, r := range routes {
		store.Navigate(r.screen)
		tt.Frame()
		if !tt.HasText(r.expect) {
			t.Fatalf("route %q missing %q in %q", r.screen, r.expect, tt.Texts())
		}
		tt.Advance(600 * time.Millisecond)
		if tt.FramePending() {
			t.Fatalf("route %q did not settle after 600ms", r.screen)
		}
	}

	// Leaving ScreenViewer must unmount its stage on the immediate frame
	// without waiting for an exit animation.
	if err := tt.Click("Home"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := throttler.count(); got == 0 {
		t.Fatal("leaving ScreenViewer did not immediately unmount viewer stage")
	}
	tt.Advance(600 * time.Millisecond)
	if tt.FramePending() {
		t.Fatal("expected Home transition to settle after leaving Viewer")
	}
}

func TestShellSidebarCollapseAndExpandTransition(t *testing.T) {
	shell, store := newTestShell()
	seedTestDrive(store)
	tt := mui.NewTester(shell.View, 1200, 800)
	tt.Advance(300 * time.Millisecond)

	if !tt.HasText("STORAGE") || !tt.HasText("Samsung T7") {
		t.Fatalf("expected expanded storage gauge, got %q", tt.Texts())
	}

	// Collapse sidebar rail.
	shell.navExpanded = false
	tt.Frame()
	if !tt.FramePending() {
		t.Fatal("expected sidebar collapse animation to request frames")
	}
	tt.Advance(150 * time.Millisecond)
	if !tt.FramePending() {
		t.Fatal("expected sidebar collapse to still be progressing at 150ms")
	}
	tt.Advance(450 * time.Millisecond)
	if tt.FramePending() {
		t.Fatal("expected sidebar collapse to settle after 600ms")
	}

	// Collapsed rail suppresses wide storage labels while keeping nav targets clickable.
	if tt.HasText("STORAGE") || tt.HasText("free of") {
		t.Fatalf("collapsed rail should not render expanded storage labels: %q", tt.Texts())
	}
	if err := tt.Click("Albums"); err != nil {
		t.Fatalf("clicking collapsed Albums icon failed: %v", err)
	}
	if store.State.Screen() != state.ScreenAlbums {
		t.Fatalf("screen after clicking collapsed Albums = %q", store.State.Screen())
	}
	tt.Advance(250 * time.Millisecond)

	// Expand sidebar rail back out.
	shell.navExpanded = true
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	if tt.FramePending() {
		t.Fatal("expected sidebar expand to settle after 600ms")
	}
	if !tt.HasText("STORAGE") || !tt.HasText("free of") {
		t.Fatalf("expanded storage gauge labels missing: %q", tt.Texts())
	}
}

func TestShellThemeSwitchDarkAndLight(t *testing.T) {
	shell, store := newTestShell()
	seedTestDrive(store)
	tt := mui.NewTesterWith(shell.View, 1200, 800, mui.TesterOptions{Dark: true})
	tt.Advance(300 * time.Millisecond)

	darkPixel := tt.Image().RGBAAt(10, 10)

	tt.SetDark(false)
	tt.Advance(300 * time.Millisecond)
	if tt.FramePending() {
		t.Fatal("expected light theme transition to settle")
	}
	lightPixel := tt.Image().RGBAAt(10, 10)

	if darkPixel == lightPixel {
		t.Fatalf("expected top bar background to differ between dark (%v) and light (%v) themes", darkPixel, lightPixel)
	}
}

func TestShellCaptureScreenshots(t *testing.T) {
	outDir := os.Getenv("PAINLESS_SCREENSHOT_DIR")
	if outDir == "" {
		t.Skip("PAINLESS_SCREENSHOT_DIR not set")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}

	save := func(name string, tt *mui.Tester) {
		t.Helper()
		f, err := os.Create(filepath.Join(outDir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}

	shell, store := newTestShell()
	seedTestDrive(store)
	win := &fakeWindow{}
	shell.SetWindow(win)

	tt := mui.NewTesterWith(shell.View, 1200, 800, mui.TesterOptions{Dark: true})
	tt.Advance(400 * time.Millisecond)
	if err := tt.Click("Library"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	save("shell_dark_expanded.png", tt)

	tt.SetDark(false)
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(350 * time.Millisecond)
	save("shell_light_expanded.png", tt)

	tt.SetDark(true)
	shell.navExpanded = false
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	save("shell_dark_collapsed.png", tt)
}
