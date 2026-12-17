package shell

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"painless/internal/domain"
	"painless/internal/fileops"
	"painless/internal/library"
	"painless/internal/scanner"
	"painless/internal/state"
	"painless/internal/storage"
	"painless/internal/thumbnail"
	"painless/internal/ui/screens/albums"
	"painless/internal/ui/screens/discover"
	"painless/internal/ui/screens/viewer"
)

// libraryActions routes catalog and album detail commands to the screens and
// services that own them. Start Scan and Delete open Discover, where the work
// is reviewed before it touches the disk. OpenInViewer and Inspect open the
// media viewer.
type libraryActions struct {
	store       *state.Store
	shell       *Shell
	media       *storage.MediaRepo
	albums      *storage.AlbumRepo
	discover    *discover.Screen
	viewer      *viewer.Screen
	driveRoot   string
	albumFolder string
	readOnly    bool
}

// openViewer loads an item into the viewer with its navigation context and
// navigates to it, so the viewer's Next/Prev can step through the same page.
func (a libraryActions) openViewer(item domain.MediaItem, all []domain.MediaItem) {
	if a.viewer != nil {
		a.viewer.OpenItem(item, all)
	}
	a.store.Navigate(state.ScreenViewer)
}

func (a libraryActions) OpenInViewer(item domain.MediaItem, all []domain.MediaItem) {
	a.openViewer(item, all)
}
func (a libraryActions) AssignToAlbum(ids []int64) {
	if a.readOnly || a.shell == nil || len(ids) == 0 {
		return
	}
	a.shell.openMoveToAlbumModal(ids, a.albums, a.media, a.driveRoot, a.albumFolder)
}
func (a libraryActions) RemoveFromAlbum(ids []int64) {
	if a.readOnly || a.media == nil || len(ids) == 0 {
		return
	}
	if a.shell == nil {
		_, _ = a.media.RemoveFromAlbum(context.Background(), ids)
		return
	}
	media, ch, services := a.media, a.shell.moveModal.removeChan, a.shell.moveModal.services
	copied := append([]int64(nil), ids...)
	go func() {
		_, err := media.RemoveFromAlbum(context.Background(), copied)
		ch <- removeDoneResult{count: len(copied), err: err}
		services.Invalidate()
	}()
}
func (a libraryActions) Reveal(item domain.MediaItem) {
	if a.driveRoot == "" || item.CurrentRelativePath == "" {
		return
	}
	absPath := filepath.Join(a.driveRoot, filepath.FromSlash(item.CurrentRelativePath))
	if !library.WithinDrive(a.driveRoot, absPath) {
		return
	}
	if _, err := os.Stat(absPath); err != nil {
		if a.shell != nil && a.shell.toaster != nil {
			a.shell.toaster.Error("File not found", err.Error())
		}
		return
	}
	go revealInFileManager(absPath)
}
func (a libraryActions) Inspect(item domain.MediaItem) { a.openViewer(item, nil) }
func (a libraryActions) StartScan()                    { a.store.Navigate(state.ScreenDiscover) }

func revealInFileManager(absPath string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", "-R", absPath)
	case "windows":
		cmd = exec.Command("explorer.exe", "/select,"+absPath)
	default:
		cmd = exec.Command("xdg-open", filepath.Dir(absPath))
	}
	_ = cmd.Start()
}

// newViewer builds a viewer screen; nil dependencies yield a viewer that
// shows its empty state until the library controller binds a drive.
func newViewer(store *state.Store, redraw func(), root string, source viewer.Source, throttle viewer.Throttler) *viewer.Screen {
	return viewer.New(viewer.Options{
		DriveRoot: root,
		Source:    source,
		Throttler: throttle,
		Autoplay: func() bool {
			return store == nil || store.AutoplayEnabled()
		},
		RefreshWindow: redraw,
		OnClose: func() {
			if store != nil {
				store.Navigate(store.State.BackScreen())
			}
		},
	})
}

// Delete stages the chosen items for deletion rather than removing them now.
func (a libraryActions) Delete(ids []int64) {
	if a.media == nil || a.discover == nil || len(ids) == 0 {
		return
	}
	items := make([]domain.MediaItem, 0, len(ids))
	for _, id := range ids {
		if item, err := a.media.GetByID(context.Background(), id); err == nil && item != nil {
			items = append(items, *item)
		}
	}
	a.discover.StageDeletion(items)
	a.store.Navigate(state.ScreenDiscover)
}

// libraryController keeps the catalog pointed at the active drive's portable
// SQLite library. It runs on the UI thread: the window bridge delivers drive
// events there, so opening, closing and replacing services need no locks.
type libraryController struct {
	store  *state.Store
	shell  *Shell
	db     *storage.DB
	thumbs *thumbnail.Service
	drive  string
	root   string
	update func(func())
}

func newLibraryController(store *state.Store, shell *Shell) *libraryController {
	return &libraryController{store: store, shell: shell}
}

// logf appends one entry to the shell's logs console when a logger exists
// (tests may build the shell without one). Safe from any goroutine.
func (l *libraryController) logf(level domain.LogLevel, format string, args ...any) {
	if l.shell != nil && l.shell.logger != nil {
		l.shell.logger.Log(level, "library", format, args...)
	}
}

// HandleEvent reopens the library when the active drive changes.
func (l *libraryController) HandleEvent(event state.Event) {
	switch event.Kind {
	case state.EventDrivesChanged, state.EventActiveDriveChange:
		l.sync()
	case state.EventLibraryRestored:
		// A backup snapshot replaced the database file; force sync to
		// reopen it even though the active drive did not change.
		l.drive = ""
		l.sync()
	case state.EventMediaChanged:
		if c := l.shell.Catalog(); c != nil {
			c.Reload()
		}
		l.shell.Albums().Reload()
		l.shell.Dashboard().Reload()
	case state.EventScreenChanged:
		if l.store.State.Screen() == state.ScreenDiscover {
			l.shell.Discover().ReloadAlbums()
		}
	}
}

// sync binds the catalog to the active drive. With no drive it installs the
// empty catalog source so the library shows its empty state.
func (l *libraryController) sync() {
	drive, ok := l.store.State.ActiveDrive()
	libraryRoot, albumFolder := "", ""
	if ok {
		libraryRoot = library.LoadRoot(drive.Path)
		if libraryRoot == "" {
			// Existing libraries keep their database at the drive root; the
			// album folder only becomes the library root once chosen.
			libraryRoot = drive.Path
			albumFolder = filepath.Join(drive.Path, "media", "albums")
		} else {
			albumFolder = libraryRoot
		}
	}
	if ok && drive.ID == l.drive && libraryRoot == l.root && l.db != nil {
		return
	}
	l.Close()
	if !ok {
		if l.drive != "" || l.root != "" {
			l.logf(domain.LogLevelInfo, "library detached: no active drive")
		}
		return
	}

	db, err := storage.Open(libraryRoot, storage.OpenOptions{})
	if err != nil {
		l.logf(domain.LogLevelError, "open library at %s failed: %v", libraryRoot, err)
		l.shell.toaster.Error("Could not open library", err.Error())
		return
	}
	thumbs := thumbnail.New(thumbnail.Options{DriveRoot: drive.Path, Store: l.store})
	mediaRepo, albumRepo := storage.NewMediaRepo(db), storage.NewAlbumRepo(db)
	l.db, l.thumbs, l.drive, l.root = db, thumbs, drive.ID, libraryRoot
	if db.IsReadOnly() {
		l.logf(domain.LogLevelWarn, "opened library at %s read-only (another instance may hold it)", libraryRoot)
	} else {
		l.logf(domain.LogLevelInfo, "opened library at %s", libraryRoot)
	}

	// Create the managed folders up front so the Discover scaffold banner only
	// reports genuinely absent folders instead of ones consolidation creates later.
	if !db.IsReadOnly() {
		if err := fileops.ScaffoldLibrary(drive.Path); err != nil {
			l.logf(domain.LogLevelError, "scaffold library folders failed: %v", err)
			l.shell.toaster.Error("Could not prepare library folders", err.Error())
		}
	}

	opts := discover.Options{Store: l.store, DriveRoot: drive.Path, Update: l.update,
		AlbumSource: albumRepo, MediaStore: mediaRepo, AlbumStore: albumRepo,
		AlbumFolder:          albumFolder,
		OnAlbumFolderChanged: func(path string) { l.selectLibraryRoot(drive.Path, path) },
	}
	opts.CatalogCount = cachedMediaCount(mediaRepo)
	var screen *discover.Screen
	if !db.IsReadOnly() {
		opts.ScannerFactory = func(cfg scanner.Config, progress func(scanner.Progress)) discover.Scanner {
			cfg.Albums = albumRepo
			return scanner.New(cfg, scanInserter{MediaRepo: mediaRepo, queue: screen.QueueDiscovered}, progress)
		}
		opts.AlbumScannerFactory = func(cfg scanner.Config, progress func(scanner.Progress)) discover.Scanner {
			cfg.Albums = albumRepo
			return scanner.New(cfg, scanInserter{MediaRepo: mediaRepo}, progress)
		}
	}
	screen = discover.New(opts)
	screen.ReloadAlbums()
	l.shell.SetDiscover(screen)
	l.shell.SetViewer(newViewer(l.store, l.redraw, drive.Path, mediaRepo, thumbs.Throttler()))
	actions := libraryActions{
		store:       l.store,
		shell:       l.shell,
		media:       mediaRepo,
		albums:      albumRepo,
		discover:    screen,
		viewer:      l.shell.Viewer(),
		driveRoot:   drive.Path,
		albumFolder: albumFolder,
		readOnly:    db.IsReadOnly(),
	}
	l.shell.SetCatalog(mediaRepo, thumbs, actions)
	l.syncDashboard(drive, mediaRepo, albumRepo, thumbs)
	l.shell.SetAlbums(albums.New(albums.Options{
		Albums: albumRepository{
			AlbumRepo:   albumRepo,
			media:       mediaRepo,
			driveRoot:   drive.Path,
			albumFolder: albumFolder,
		},
		Media: mediaRepo, Thumbs: thumbs,
		ThumbsEnabled: l.shell.thumbsEnabledFn(),
		RefreshWindow: l.redraw,
		DriveRoot:     drive.Path, ReadOnly: db.IsReadOnly(),
		Actions: actions,
	}))
}

// selectLibraryRoot persists the folder chosen in Discover and reopens every
// screen against its catalog. Media paths stay relative to the drive mount.
func (l *libraryController) selectLibraryRoot(driveRoot, path string) {
	if !library.WithinDrive(driveRoot, path) {
		l.shell.toaster.Error("Invalid library folder", "Choose a folder inside the active drive.")
		return
	}
	if err := library.SaveRoot(driveRoot, path); err != nil {
		l.logf(domain.LogLevelError, "save library folder failed: %v", err)
		l.shell.toaster.Error("Could not save library folder", err.Error())
		return
	}
	l.logf(domain.LogLevelInfo, "library folder changed to %s", path)
	l.drive = "" // force sync to reopen at the new location
	l.sync()
	// Background services (mobile sync, backups) resolve the location
	// themselves; tell them the folder moved so they follow immediately.
	l.store.Bus.Publish(state.Event{Kind: state.EventLibraryLocationChanged})
}

// Close detaches the old screens immediately, then releases the database
// once canceled scanner and staging jobs have left it.
func (l *libraryController) Close() {
	done := l.shell.Discover().Close()
	l.shell.closeMoveToAlbumModal()
	l.shell.SetDiscover(discover.New(discover.Options{}))
	l.shell.SetAlbums(albums.New(albums.Options{}))
	l.shell.SetCatalog(nil, nil, libraryActions{store: l.store})
	l.shell.SetViewer(newViewer(l.store, l.redraw, "", nil, nil))
	l.resetDashboard()
	if l.thumbs != nil {
		l.thumbs.Close()
	}
	if db := l.db; db != nil {
		root := l.root
		go func() {
			<-done
			_ = db.Close()
		}()
		l.logf(domain.LogLevelInfo, "closed library at %s", root)
	}
	l.db, l.thumbs, l.drive, l.root = nil, nil, "", ""
}

// cachedMediaCount backs discover's CatalogCount hook with a 500ms-TTL
// cached count so the per-frame status panel does not query SQLite on every
// render. Only the UI thread invokes the returned closure.
func cachedMediaCount(media *storage.MediaRepo) func() int {
	var (
		queried time.Time
		total   int
	)
	return func() int {
		if time.Since(queried) < 500*time.Millisecond {
			return total
		}
		count, err := media.Count(context.Background())
		if err != nil {
			return total
		}
		queried, total = time.Now(), int(count)
		return total
	}
}

type albumRepository struct {
	*storage.AlbumRepo
	media       *storage.MediaRepo
	driveRoot   string
	albumFolder string
}

func (r albumRepository) ListSummaries(ctx context.Context) ([]domain.AlbumSummary, error) {
	return r.List(ctx)
}

func (r albumRepository) Create(ctx context.Context, name, description string) (*domain.Album, error) {
	return r.AlbumRepo.Create(ctx, domain.CreateAlbumInput{Name: name, Description: &description})
}

func (r albumRepository) Update(ctx context.Context, album domain.Album) error {
	return r.AlbumRepo.Update(ctx, domain.EditAlbumInput{ID: album.ID, NewName: album.Name, Description: album.Description})
}

func (r albumRepository) Delete(ctx context.Context, id int64, soft bool) error {
	_, err := r.AlbumRepo.Delete(ctx, id, !soft)
	return err
}

func (r albumRepository) Merge(ctx context.Context, source, target int64) error {
	if r.driveRoot != "" && r.media != nil {
		if err := r.moveSourceFilesToTarget(ctx, source, target); err != nil {
			return err
		}
	}
	_, err := r.AlbumRepo.Merge(ctx, target, []int64{source})
	return err
}

func (r albumRepository) moveSourceFilesToTarget(ctx context.Context, sourceID, targetID int64) error {
	targetAlbum, err := r.AlbumRepo.GetByID(ctx, targetID)
	if err != nil {
		return err
	}
	if targetAlbum == nil {
		return fmt.Errorf("target album %d does not exist", targetID)
	}
	targetDirAbs, err := r.resolveTargetAlbumDir(ctx, targetAlbum)
	if err != nil {
		return err
	}

	var sourceItems []domain.MediaItem
	const pageSize = 500
	for offset := 0; ; offset += pageSize {
		page, err := r.media.List(ctx, domain.MediaListParams{
			AlbumID: &sourceID,
			Limit:   pageSize,
			Offset:  offset,
		})
		if err != nil {
			return fmt.Errorf("list source album %d items: %w", sourceID, err)
		}
		sourceItems = append(sourceItems, page.Items...)
		if len(page.Items) == 0 || offset+len(page.Items) >= page.Total {
			break
		}
	}

	srcDirs, err := r.moveFilesToDir(ctx, sourceItems, targetDirAbs)
	if err != nil {
		return err
	}

	// Best-effort cleanup of now-empty source album directories.
	for dir := range srcDirs {
		if dir != targetDirAbs {
			_ = os.Remove(dir)
		}
	}
	return nil
}

func (r albumRepository) moveFilesToDir(ctx context.Context, items []domain.MediaItem, targetDirAbs string) (map[string]struct{}, error) {
	srcDirs := make(map[string]struct{})
	for _, item := range items {
		relPath := item.CurrentRelativePath
		if relPath == "" {
			relPath = item.OriginalRelativePath
		}
		if relPath == "" {
			continue
		}
		srcAbs := filepath.Join(r.driveRoot, filepath.FromSlash(relPath))
		if _, err := os.Stat(srcAbs); os.IsNotExist(err) {
			continue
		}
		srcDirs[filepath.Dir(srcAbs)] = struct{}{}

		destAbs := filepath.Join(targetDirAbs, filepath.Base(srcAbs))
		finalDestAbs, isDup, colErr := fileops.ResolveCollision(destAbs, item.FileHash)
		if colErr != nil {
			return nil, fmt.Errorf("resolve collision for %s: %w", destAbs, colErr)
		}
		if finalDestAbs != srcAbs {
			if isDup {
				_ = os.Remove(srcAbs)
			} else if err := fileops.MoveFileNoReplace(srcAbs, finalDestAbs); err != nil {
				return nil, fmt.Errorf("move %s to %s: %w", srcAbs, finalDestAbs, err)
			}
		}

		newRel, relErr := filepath.Rel(r.driveRoot, finalDestAbs)
		if relErr != nil {
			continue
		}
		newRelSlash := filepath.ToSlash(newRel)
		if newRelSlash != item.CurrentRelativePath {
			if err := r.media.UpdatePath(ctx, item.ID, newRelSlash); err != nil {
				return nil, fmt.Errorf("update path for media %d: %w", item.ID, err)
			}
		}
	}
	return srcDirs, nil
}

func (r albumRepository) resolveTargetAlbumDir(ctx context.Context, target *domain.Album) (string, error) {
	if page, err := r.media.List(ctx, domain.MediaListParams{AlbumID: &target.ID, Limit: 1}); err == nil && len(page.Items) > 0 {
		rel := page.Items[0].CurrentRelativePath
		if rel == "" {
			rel = page.Items[0].OriginalRelativePath
		}
		if rel != "" {
			cand := filepath.Dir(filepath.Join(r.driveRoot, filepath.FromSlash(rel)))
			if library.WithinDrive(r.driveRoot, cand) {
				if info, statErr := os.Stat(cand); statErr == nil && info.IsDir() {
					return cand, nil
				}
			}
		}
	}

	if target.RelativePath != "" {
		cand := filepath.Join(r.driveRoot, filepath.FromSlash(target.RelativePath))
		if info, err := os.Stat(cand); err == nil && info.IsDir() {
			return cand, nil
		}
		if r.albumFolder != "" {
			alt := filepath.Join(r.albumFolder, fileops.SanitizePathSegment(target.Name))
			if info, err := os.Stat(alt); err == nil && info.IsDir() {
				return alt, nil
			}
		}
		if err := os.MkdirAll(cand, 0755); err != nil {
			return "", fmt.Errorf("create target album directory %s: %w", cand, err)
		}
		return cand, nil
	}

	return fileops.EnsureAlbumDir(r.driveRoot, target.Name)
}

type scanInserter struct {
	*storage.MediaRepo
	queue func([]domain.MediaItem)
}

func (r scanInserter) InsertBatch(ctx context.Context, items []domain.MediaItem) error {
	if r.queue == nil {
		_, err := r.MediaRepo.InsertBatch(ctx, items)
		return err
	}
	inserted, err := r.MediaRepo.InsertScanBatch(ctx, items)
	if err == nil {
		r.queue(inserted)
	}
	return err
}
