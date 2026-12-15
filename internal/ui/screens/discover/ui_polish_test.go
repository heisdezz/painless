package discover

import (
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"painless/internal/domain"
	"painless/internal/fileops"
	"painless/internal/scanner"
	"painless/internal/state"
)

func TestDiscoverNoDriveAndActiveDriveBanner(t *testing.T) {
	store := state.NewStore()
	screen := New(Options{Store: store})

	tt := mui.NewTester(screen.View, 1000, 800)
	tt.Advance(400 * time.Millisecond)
	if !tt.HasText("No active drive selected") {
		t.Fatalf("expected no-drive prompt, got %q", tt.Texts())
	}

	root := t.TempDir()
	store.ApplyDrives([]domain.DriveInfo{{
		ID:         "drv-1",
		Name:       "PhotoArchive",
		Path:       root,
		Type:       domain.DriveTypeExternal,
		Status:     domain.DriveStatusMounted,
		TotalBytes: 2 * 1024 * 1024 * 1024,
	}})
	tt.Frame()
	tt.Advance(400 * time.Millisecond)

	if !tt.HasText("PhotoArchive") || !tt.HasText(root) {
		t.Fatalf("expected active drive banner, got %q", tt.Texts())
	}
	if tt.HasText("No active drive selected") {
		t.Fatalf("no-drive prompt should disappear when drive is active: %q", tt.Texts())
	}
}

func TestDiscoverMountRevealSettlesCleanly(t *testing.T) {
	screen := New(Options{CatalogCount: func() int { return 42 }})
	tt := mui.NewTester(screen.View, 1000, 800)
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("expected mount reveal animations to settle with no pending frames")
	}
}

func TestDiscoverScanningProgressPausedAndErrorStates(t *testing.T) {
	screen := New(Options{
		ScannerFactory: func(scanner.Config, func(scanner.Progress)) Scanner { return &mockScanner{} },
	})
	tt := mui.NewTester(screen.View, 1000, 800)
	tt.Advance(300 * time.Millisecond)

	screen.mu.Lock()
	screen.isScanning = true
	screen.scanProg = scanner.Progress{
		IsRunning:    true,
		FilesScanned: 48,
		MediaFound:   12,
		Duplicates:   3,
		CurrentPath:  "/media/usb/DCIM/2026/IMG_0048.JPG",
	}
	screen.mu.Unlock()
	tt.Frame()
	tt.Advance(250 * time.Millisecond)

	for _, want := range []string{"Scanning filesystem...", "48 scanned", "12 discovered", "3 duplicates"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q in %q", want, tt.Texts())
		}
	}

	screen.mu.Lock()
	screen.isPaused = true
	screen.mu.Unlock()
	tt.Frame()
	if !tt.HasText("Scan paused") || !tt.HasText("Resume") {
		t.Fatalf("expected paused progress UI, got %q", tt.Texts())
	}

	screen.mu.Lock()
	screen.isScanning = false
	screen.isPaused = false
	screen.lastScanErr = "Permission denied on /media/usb/locked"
	screen.mu.Unlock()
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	if !tt.HasText("Permission denied on /media/usb/locked") {
		t.Fatalf("expected scan error alert, got %q", tt.Texts())
	}
}

func TestDiscoverNarrowLayoutStacksCleanly(t *testing.T) {
	stager := fileops.NewStagingEngine()
	screen := New(Options{
		Stager:       stager,
		CatalogCount: func() int { return 320 },
	})
	screen.SetTargetPath("/media/usb/DCIM")
	screen.StageItem(domain.MediaItem{
		ID:                  1,
		FileHash:            "h1",
		CurrentRelativePath: "DCIM/2026/Summer/IMG_0001.JPG",
	}, "Summer")

	tt := mui.NewTester(screen.View, 620, 760)
	tt.Advance(400 * time.Millisecond)
	tt.Frame()

	scanHdr, ok := tt.Find("Scan Folder for Media")
	if !ok {
		t.Fatalf("scan header missing: %q", tt.Texts())
	}
	statusHdr, ok := tt.Find("Scanner Status")
	if !ok {
		t.Fatalf("status header missing: %q", tt.Texts())
	}
	if statusHdr.Y <= scanHdr.Y {
		t.Fatalf("expected Scanner Status (Y=%.1f) stacked below Scan Folder for Media (Y=%.1f) at narrow width", statusHdr.Y, scanHdr.Y)
	}

	for _, label := range []string{"Staging Ready", "Consolidate & Execute", "Send All to Unknown", "Clear Staging"} {
		r, found := tt.Find(label)
		if !found {
			t.Fatalf("missing %q at narrow width", label)
		}
		if r.W <= 0 || r.H <= 0 || r.X < 0 || r.X+r.W > 620 || r.Y+r.H > 760 {
			t.Fatalf("%q clipped at narrow width: %+v", label, r)
		}
	}
}

func TestDiscoverStagingTableAndExecuteModalStates(t *testing.T) {
	stager := fileops.NewStagingEngine()
	screen := New(Options{
		Stager:      stager,
		AlbumSource: staticAlbumSource{summaries: []domain.AlbumSummary{{Album: domain.Album{ID: 1, Name: "Trips"}}}},
	})
	screen.ReloadAlbums()
	screen.StageItem(domain.MediaItem{ID: 10, FileHash: "h10", CurrentRelativePath: "in/a.jpg"}, "Trips")
	screen.StageDeletion([]domain.MediaItem{{ID: 11, FileHash: "h11", CurrentRelativePath: "in/b.jpg"}})

	tt := mui.NewTester(screen.View, 1000, 800)
	tt.Advance(300 * time.Millisecond)

	if !tt.HasText("2 items ready for consolidation") || !tt.HasText("1 albums") || !tt.HasText("1 delete") {
		t.Fatalf("staging toolbar summary unexpected: %q", tt.Texts())
	}
	// Compact mode renders destination summary instead of all individual rows.
	if !tt.HasText("Album: Trips") || !tt.HasText("Marked for Deletion") {
		t.Fatalf("compact staging summary missing: %q", tt.Texts())
	}
	if tt.HasText("a.jpg") {
		t.Fatalf("compact mode should not render individual row a.jpg: %q", tt.Texts())
	}
	smallRect, _ := tt.Find("2 items ready for consolidation")

	// Expanding to full height hides the upper scan section and renders individual rows.
	if err := tt.Click("Show All"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("a.jpg") || !tt.HasText("b.jpg") || tt.HasText("Scan Folder for Media") {
		t.Fatalf("expanded mode should fill height and show individual rows: %q", tt.Texts())
	}
	expandedRect, _ := tt.Find("2 items ready for consolidation")
	if expandedRect.Y >= smallRect.Y {
		t.Fatalf("expanded staging header (Y=%.1f) should rise to fill upper height (was Y=%.1f)", expandedRect.Y, smallRect.Y)
	}
	if err := tt.Click("Summary"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Scan Folder for Media") || tt.HasText("a.jpg") {
		t.Fatalf("returning to Summary should restore upper section and summary view: %q", tt.Texts())
	}

	// Ignorelist collapses to a single summary row while items are staged and
	// expands cleanly on demand.
	if !tt.HasText("Edit rules") {
		t.Fatalf("expected collapsed ignorelist toggle when staged, got %q", tt.Texts())
	}
	if err := tt.Click("Edit rules"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("QUICK PRESETS") || !tt.HasText("Hide") {
		t.Fatalf("expected expanded ignorelist after Edit rules, got %q", tt.Texts())
	}
	if err := tt.Click("Hide"); err != nil {
		t.Fatal(err)
	}
	if tt.HasText("QUICK PRESETS") || !tt.HasText("Edit rules") {
		t.Fatalf("expected ignorelist collapsed after Hide, got %q", tt.Texts())
	}

	if err := tt.Click("Consolidate & Execute"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	for _, want := range []string{"Consolidate Files on Drive", "Total operations", "Named album moves", "Scheduled for deletion"} {
		if !tt.HasText(want) {
			t.Fatalf("modal missing %q: %q", want, tt.Texts())
		}
	}

	// Simulate partial failure: must show error/warning alert, NOT green success.
	screen.mu.Lock()
	screen.execFinished = true
	screen.execReport = &fileops.ExecutionReport{MovedCount: 1, FailedCount: 1}
	screen.execErr = errors.New("target read-only").Error()
	screen.mu.Unlock()
	tt.Frame()
	if !tt.HasText("Consolidation Completed with Errors") || !tt.HasText("target read-only") {
		t.Fatalf("expected error summary in modal, got %q", tt.Texts())
	}
	if tt.HasText("Consolidation Complete") && !tt.HasText("Consolidation Completed with Errors") {
		t.Fatalf("unexpected clean success title on error: %q", tt.Texts())
	}

	// Simulate clean completion with staging cleared and modal closed.
	screen.ClearStaging()
	screen.mu.Lock()
	screen.modalOpen = false
	screen.execFinished = true
	screen.execBannerDismissed = false
	screen.execReport = &fileops.ExecutionReport{MovedCount: 2, DeletedCount: 1}
	screen.execErr = ""
	screen.mu.Unlock()
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	if !tt.HasText("Consolidation Complete") || !tt.HasText("Successfully moved 2 files and deleted 1 items.") {
		t.Fatalf("expected post-execution summary banner, got %q", tt.Texts())
	}
}

// TestDiscoverRenderSnapshots writes full-window PNGs when PAINLESS_DISCOVER_SNAPSHOTS
// is set to an output directory, for visual verification during UI polish.
func TestDiscoverRenderSnapshots(t *testing.T) {
	outDir := os.Getenv("PAINLESS_DISCOVER_SNAPSHOTS")
	if outDir == "" {
		t.Skip("set PAINLESS_DISCOVER_SNAPSHOTS=<dir> to export discover PNG snapshots")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}

	root := t.TempDir()
	if err := fileops.ScaffoldLibrary(root); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "media", "albums"), 0o755); err != nil {
		t.Fatal(err)
	}

	store := state.NewStore()
	store.ApplyDrives([]domain.DriveInfo{{
		ID:         "usb-1",
		Name:       "TOSHIBA MQ01ABD100",
		Path:       root,
		Type:       domain.DriveTypeExternal,
		Status:     domain.DriveStatusMounted,
		TotalBytes: 932 * 1024 * 1024 * 1024,
	}})

	stager := fileops.NewStagingEngine()
	screen := New(Options{
		Store:          store,
		Stager:         stager,
		DriveRoot:      root,
		ScannerFactory: func(scanner.Config, func(scanner.Progress)) Scanner { return &mockScanner{} },
		AlbumScannerFactory: func(scanner.Config, func(scanner.Progress)) Scanner {
			return &mockScanner{}
		},
		AlbumSource: staticAlbumSource{summaries: []domain.AlbumSummary{
			{Album: domain.Album{ID: 1, Name: "Summer Vacation"}},
			{Album: domain.Album{ID: 2, Name: "Family"}},
		}},
		CatalogCount: func() int { return 15278 },
	})
	screen.ReloadAlbums()
	screen.ignoreRules = []string{"temp", "cache"}
	screen.StageItem(domain.MediaItem{ID: 1, FileHash: "h1", CurrentRelativePath: "DCIM/2026/Beach/IMG_1024.JPG"}, "Summer Vacation")
	screen.StageItem(domain.MediaItem{ID: 2, FileHash: "h2", CurrentRelativePath: "Downloads/CLIP_0088.MP4"}, "")
	screen.StageDeletion([]domain.MediaItem{{ID: 3, FileHash: "h3", CurrentRelativePath: "DCIM/.trashed/IMG_0003.JPG"}})

	tt := mui.NewTester(screen.View, 1100, 820)
	tt.SetDark(true)
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	writeSnapshotPNG(t, filepath.Join(outDir, "discover_dark_staged.png"), tt.Image())

	tt.SetDark(false)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	writeSnapshotPNG(t, filepath.Join(outDir, "discover_light_staged.png"), tt.Image())

	screen.mu.Lock()
	screen.isScanning = true
	screen.scanProg = scanner.Progress{
		IsRunning:    true,
		FilesScanned: 1234,
		MediaFound:   42,
		Duplicates:   5,
		CurrentPath:  filepath.Join(root, "DCIM/2026/Autumn/DSC_4021.JPG"),
	}
	screen.mu.Unlock()
	tt.SetDark(true)
	tt.SetSize(640, 800)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	writeSnapshotPNG(t, filepath.Join(outDir, "discover_narrow_scanning.png"), tt.Image())

	screen.mu.Lock()
	screen.isScanning = false
	screen.mu.Unlock()
	screen.ClearStaging()
	tt.SetSize(1100, 820)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	writeSnapshotPNG(t, filepath.Join(outDir, "discover_dark_idle.png"), tt.Image())
}

func writeSnapshotPNG(t *testing.T, path string, img *image.RGBA) {
	t.Helper()
	if img == nil {
		t.Fatal("nil image")
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}
