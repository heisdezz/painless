// Package albums provides the album gallery grid, detail view, cover thumbnails,
// and management dialogs (create, edit, delete, merge).
package albums

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	mui "github.com/egoist/mygo/ui"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"painless/internal/domain"
	"painless/internal/ui/components/mediabrowser"
	"painless/internal/ui/components/mediacard"
	"painless/internal/ui/components/mediafilter"
	"painless/internal/ui/components/thumbcache"
	uitheme "painless/internal/ui/theme"
)

// AlbumRepository abstracts persistence operations for albums.
type AlbumRepository interface {
	ListSummaries(ctx context.Context) ([]domain.AlbumSummary, error)
	GetByID(ctx context.Context, id int64) (*domain.Album, error)
	Create(ctx context.Context, name, description string) (*domain.Album, error)
	Update(ctx context.Context, album domain.Album) error
	Delete(ctx context.Context, id int64, softDelete bool) error
	Merge(ctx context.Context, sourceID, targetID int64) error
}

// MediaRepository abstracts queries for member items in an album.
type MediaRepository interface {
	List(ctx context.Context, params domain.MediaListParams) (*domain.MediaListPage, error)
}

// memberPageSize is how many member cards one album detail page loads.
const memberPageSize = 60

// Reveal choreography of the cards' first entrance in the gallery and the
// detail strip: 18ms per card, the whole wave capped at 360ms of delays, each
// card rising for 300ms. Matches the catalog's reveal.
const (
	revealPer      = 18 * time.Millisecond
	revealMax      = 360 * time.Millisecond
	revealDuration = 300 * time.Millisecond
)

// albumsResult carries one finished summary fetch from its worker goroutine
// to the UI thread.
type albumsResult struct {
	summaries []domain.AlbumSummary
	err       error
}

// detailResult carries one finished member fetch. The key identifies the
// album|page it was fetched for, so a stale result is dropped.
type detailResult struct {
	key   string
	items []domain.MediaItem
	total int
	err   error
}

// Thumbnailer generates or serves cached previews.
type Thumbnailer interface {
	Get(ctx context.Context, item domain.MediaItem) ([]byte, error)
}

// Options configures the album screen.
type Options struct {
	Albums AlbumRepository
	Media  MediaRepository
	Thumbs Thumbnailer
	// ThumbsEnabled reports the live display-thumbnails setting; while it
	// returns false, cards render without preview images and no fetch
	// workers are scheduled. Nil means thumbnails are always enabled.
	ThumbsEnabled func() bool
	RefreshWindow func()
	DriveRoot     string
	ReadOnly      bool
	// OnOpenItem, when set, is invoked when a member card is clicked; the
	// shell attaches the media viewer deep-link here.
	OnOpenItem func(item domain.MediaItem, all []domain.MediaItem)
	// Actions handles shared media commands (viewer, move, remove, delete,
	// reveal, inspect) on album detail cards.
	Actions mediabrowser.Actions
}

// Screen manages album browsing, member viewing, and modal lifecycle.
type Screen struct {
	albums        AlbumRepository
	media         MediaRepository
	thumbCache    *thumbcache.Cache
	refreshWindow func()
	driveRoot     string
	readOnly      bool
	onOpenItem    func(domain.MediaItem, []domain.MediaItem)
	actions       mediabrowser.Actions

	services mui.Services

	// Gallery & Detail state
	summaries     []domain.AlbumSummary
	selectedAlbum *domain.AlbumSummary
	detailItems   []domain.MediaItem
	detailTotal   int
	searchQuery   string
	galleryFilter int
	gallerySort   int
	loadErr       error

	// Async gallery & detail loads. The channels carry worker results to the
	// UI thread, which drains them at the top of every frame; the flags keep
	// the views on their skeleton states while a fetch is in flight.
	albumsLoading bool
	albumsChan    chan albumsResult
	galleryReveal *mediacard.Reveal

	detailFetchKey     string
	detailLoading      bool
	detailErr          error
	detailChan         chan detailResult
	detailReveal       *mediacard.Reveal
	detailRevealedPage int
	detailLoadedPage   int
	detailBrowser      *mediabrowser.Browser
	detailSkeletonGrid mui.GridState

	// memberPage is the 1-based member page; nav.Pagination mutates it in
	// place. membersFor caches which album+page+query+filter+sort the member
	// list came from. Used on the UI thread only.
	memberPage        int
	membersFor        string
	detailSearch      mediafilter.DebouncedSearch
	detailFilter      int
	detailSort        int
	detailLastBaseKey string

	// Create Modal state
	createOpen bool
	createName string
	createDesc string
	createErr  string

	// Edit Modal state
	editOpen   bool
	editTarget *domain.AlbumSummary
	editName   string
	editDesc   string
	editErr    string

	// Delete Modal state
	deleteOpen   bool
	deleteTarget *domain.AlbumSummary
	deleteMode   string // "soft" or "permanent"
	deleteErr    string

	// Merge Modal state
	mergeOpen   bool
	mergeSource *domain.AlbumSummary
	mergeTarget string // album name or id string
	mergeSearch mediafilter.DebouncedSearch
	mergeErr    string

	mu sync.RWMutex
}

// New creates an initialized album screen.
func New(opts Options) *Screen {
	s := &Screen{
		albums:        opts.Albums,
		media:         opts.Media,
		thumbCache:    thumbcache.New(opts.Thumbs, opts.ThumbsEnabled, nil),
		refreshWindow: opts.RefreshWindow,
		driveRoot:     opts.DriveRoot,
		readOnly:      opts.ReadOnly || opts.Albums == nil,
		deleteMode:    "soft",
		onOpenItem:    opts.OnOpenItem,
		actions:       opts.Actions,
		albumsChan:    make(chan albumsResult, 1),
		detailChan:    make(chan detailResult, 1),
		detailBrowser: mediabrowser.New(),
	}
	s.Reload()
	return s
}

// SetOnOpenItem attaches the open-in-viewer action after construction. Call
// before the window is shown; the callback runs on the UI thread.
func (s *Screen) SetOnOpenItem(fn func(item domain.MediaItem, all []domain.MediaItem)) {
	s.onOpenItem = fn
}

// SetActions attaches shared media actions after construction.
func (s *Screen) SetActions(actions mediabrowser.Actions) {
	s.actions = actions
}

// SelectedIDs returns the media item IDs currently selected in album detail.
func (s *Screen) SelectedIDs() []int64 {
	return s.detailBrowser.SelectedIDs()
}

// ClearSelection empties the active selection in album detail.
func (s *Screen) ClearSelection() {
	s.detailBrowser.ClearSelection()
}

func (s *Screen) effectiveActions() mediabrowser.Actions {
	return albumActions{onOpenItem: s.onOpenItem, actions: s.actions}
}

type albumActions struct {
	onOpenItem func(domain.MediaItem, []domain.MediaItem)
	actions    mediabrowser.Actions
}

func (a albumActions) OpenInViewer(item domain.MediaItem, all []domain.MediaItem) {
	if a.onOpenItem != nil {
		a.onOpenItem(item, all)
		return
	}
	if a.actions != nil {
		a.actions.OpenInViewer(item, all)
	}
}

func (a albumActions) AssignToAlbum(ids []int64) {
	if a.actions != nil {
		a.actions.AssignToAlbum(ids)
	}
}

func (a albumActions) RemoveFromAlbum(ids []int64) {
	if a.actions != nil {
		a.actions.RemoveFromAlbum(ids)
	}
}

func (a albumActions) Delete(ids []int64) {
	if a.actions != nil {
		a.actions.Delete(ids)
	}
}

func (a albumActions) Reveal(item domain.MediaItem) {
	if a.actions != nil {
		a.actions.Reveal(item)
	}
}

func (a albumActions) Inspect(item domain.MediaItem) {
	if a.actions != nil {
		a.actions.Inspect(item)
	}
}

func (a albumActions) StartScan() {
	if a.actions != nil {
		a.actions.StartScan()
	}
}

// Reload refreshes the list of album summaries and invalidates any cached
// album detail page so an open album stays in sync with library mutations.
func (s *Screen) Reload() {
	s.mu.Lock()
	s.membersFor = ""
	if s.albums == nil {
		s.mu.Unlock()
		return
	}
	s.albumsLoading = true
	s.mu.Unlock()
	albums, ch, services := s.albums, s.albumsChan, s.services
	go func() {
		summaries, err := albums.ListSummaries(context.Background())
		ch <- albumsResult{summaries: summaries, err: err}
		services.Invalidate()
	}()
}

// drainResults applies finished gallery and member fetches. It runs at the top
// of every frame, before anything can start a new fetch, so a worker blocked
// on a one-slot channel is always released.
func (s *Screen) drainResults() {
	for {
		select {
		case r := <-s.albumsChan:
			s.mu.Lock()
			s.albumsLoading = false
			wasEmpty := len(s.summaries) == 0
			if r.err != nil {
				s.loadErr = r.err
			} else {
				s.summaries, s.loadErr = r.summaries, nil
				if s.selectedAlbum != nil {
					for i := range r.summaries {
						if r.summaries[i].ID == s.selectedAlbum.ID {
							updated := r.summaries[i]
							s.selectedAlbum = &updated
							break
						}
					}
				}
				if wasEmpty && len(s.summaries) > 0 {
					s.galleryReveal = mediacard.NewReveal(time.Now(), revealPer, revealMax, revealDuration)
				}
			}
			s.mu.Unlock()
		case r := <-s.detailChan:
			s.mu.Lock()
			if r.key == s.detailFetchKey {
				s.detailFetchKey = ""
				s.membersFor = r.key
				s.detailLoading = false
				s.detailErr = r.err
				wasEmpty := len(s.detailItems) == 0
				pageChanged := s.memberPage != s.detailRevealedPage
				if r.err == nil {
					s.detailItems, s.detailTotal = r.items, r.total
					s.detailBrowser.ClampSelected(len(s.detailItems))
					if len(s.detailItems) == 0 && s.detailTotal > 0 && s.memberPage > 1 {
						if pages := (s.detailTotal + memberPageSize - 1) / memberPageSize; pages > 0 && s.memberPage > pages {
							s.memberPage = pages
							s.membersFor = ""
						}
					}
					if len(r.items) > 0 && (wasEmpty || pageChanged) {
						s.detailRevealedPage = s.memberPage
						if wasEmpty {
							s.detailReveal = mediacard.NewReveal(time.Now(), revealPer, revealMax, revealDuration)
						} else {
							s.detailReveal = mediacard.NewReveal(time.Now(), 12*time.Millisecond, 180*time.Millisecond, 220*time.Millisecond)
						}
					}
				}
			}
			s.mu.Unlock()
		default:
			return
		}
	}
}

// View builds one frame of the album screen.
func (s *Screen) View(c *mui.Context) {
	s.services = c.Services()
	s.thumbCache.Bind(s.services)
	s.drainResults()
	uitheme.Apply(c)
	tk := lobetheme.TokensOf(c)

	paddingTop, paddingBottom, gap := float32(20), float32(24), float32(12)
	if s.selectedAlbum != nil {
		paddingTop, paddingBottom, gap = 14, 16, 10
	}
	container := mui.Column(c).Fill().Padding(paddingTop, 28, paddingBottom).Gap(gap)
	container.Children(func() {
		if s.selectedAlbum == nil {
			s.galleryView(c, tk)
		} else {
			s.detailView(c, tk)
		}

		// Modals
		s.createModal(c, tk)
		s.editModal(c, tk)
		s.deleteModal(c, tk)
		s.mergeModal(c, tk)
	})
}

// SelectedAlbum returns the currently inspected album in detail view, or nil if in gallery view.
func (s *Screen) SelectedAlbum() *domain.AlbumSummary {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.selectedAlbum
}

// OpenAlbum opens the detail view for an album.
func (s *Screen) OpenAlbum(summary domain.AlbumSummary) {
	s.mu.Lock()
	s.selectedAlbum = &summary
	s.detailItems = nil
	s.detailTotal = 0
	s.detailErr = nil
	s.memberPage = 1
	s.membersFor = ""
	s.detailFetchKey = ""
	s.detailSearch.Reset()
	s.detailFilter = 0
	s.detailSort = 0
	s.detailLastBaseKey = ""
	s.detailRevealedPage = 0
	s.detailLoadedPage = 0
	s.detailBrowser.Reset()
	s.mu.Unlock()

	s.loadDetailItems(summary.ID)
	s.requestRedraw()
}

// CloseDetail closes the detail view and returns to the album gallery.
func (s *Screen) CloseDetail() {
	s.mu.Lock()
	s.selectedAlbum = nil
	s.detailItems = nil
	s.detailErr = nil
	s.detailBrowser.Reset()
	s.mu.Unlock()
	s.Reload()
	s.requestRedraw()
}

// SetSearchQuery sets the search query filter thread-safely.
func (s *Screen) SetSearchQuery(q string) {
	s.mu.Lock()
	s.searchQuery = q
	s.mu.Unlock()
	s.requestRedraw()
}

func detailBaseKey(albumID int64, query string, filter, sort int) string {
	return strings.Join([]string{
		strconv.FormatInt(albumID, 10),
		query,
		strconv.Itoa(filter),
		strconv.Itoa(sort),
	}, "|")
}

func (s *Screen) detailListParams(albumID int64, page int) domain.MediaListParams {
	return mediafilter.ApplyParams(domain.MediaListParams{
		AlbumID: &albumID,
		Search:  s.detailSearch.Committed,
		Limit:   memberPageSize,
		Offset:  (page - 1) * memberPageSize,
	}, s.detailFilter, s.detailSort)
}

// loadDetailItems fetches one page of the album's members off-thread; the
// detail view shows its skeleton until the result drains. The album ID and
// query state are read on the calling (UI) thread and captured by the worker.
func (s *Screen) loadDetailItems(albumID int64) {
	if s.media == nil {
		return
	}
	s.mu.Lock()
	page := s.memberPage
	if page < 1 {
		page = 1
	}
	params := s.detailListParams(albumID, page)
	key := fmt.Sprintf("%s|%d", detailBaseKey(albumID, s.detailSearch.Committed, s.detailFilter, s.detailSort), page)
	s.detailLoading = true
	s.detailFetchKey = key
	s.mu.Unlock()
	media, ch, services := s.media, s.detailChan, s.services
	go func() {
		result, err := media.List(context.Background(), params)
		r := detailResult{key: key, err: err}
		if result != nil {
			r.items, r.total = result.Items, result.Total
		}
		ch <- r
		services.Invalidate()
	}()
}

// ensureDetailItems refetches members when the album, page, search, filter, or
// sort changed, e.g. after nav.Pagination mutates memberPage in place, or when
// a fetch for the wanted key is already in flight.
func (s *Screen) ensureDetailItems(albumID int64) {
	s.detailSearch.Sync(s.services)
	base := detailBaseKey(albumID, s.detailSearch.Committed, s.detailFilter, s.detailSort)
	if base != s.detailLastBaseKey {
		s.memberPage = 1
		s.detailLastBaseKey = base
	}
	want := fmt.Sprintf("%s|%d", base, s.memberPage)
	s.mu.RLock()
	current, fetching := s.membersFor, s.detailFetchKey
	s.mu.RUnlock()
	if current != want && fetching != want {
		if s.memberPage != s.detailLoadedPage {
			s.detailBrowser.ResetCursor()
			s.detailLoadedPage = s.memberPage
		}
		s.loadDetailItems(albumID)
	}
}

func (s *Screen) requestRedraw() {
	if s.refreshWindow != nil {
		s.refreshWindow()
	}
}
