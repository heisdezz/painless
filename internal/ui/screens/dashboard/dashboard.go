package dashboard

import (
	"context"
	"sync"
	"time"

	mui "github.com/egoist/mygo/ui"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"painless/internal/domain"
	"painless/internal/ui/components/mediacard"
	"painless/internal/ui/components/thumbcache"
	uitheme "painless/internal/ui/theme"
)

const (
	revealPer      = 18 * time.Millisecond
	revealMax      = 300 * time.Millisecond
	revealDuration = 280 * time.Millisecond
)

// Screen coordinates the main entry landing: drive selection or drive overview dashboard.
type Screen struct {
	source        Source
	driveSource   DriveSource
	thumbCache    *thumbcache.Cache
	actions       Actions
	refreshWindow func()

	mu           sync.RWMutex
	activeDrive  *domain.DriveInfo
	stats        Stats
	recentMedia  []domain.MediaItem
	recentAlbums []domain.AlbumSummary
	drives       []domain.DriveInfo
	loading      bool
	lastLoadedAt time.Time
	drivesReveal *mediacard.Reveal
	mediaReveal  *mediacard.Reveal
	albumsReveal *mediacard.Reveal
}

// New creates an initialized Dashboard screen.
func New(opts Options) *Screen {
	actions := opts.Actions
	if actions == nil {
		actions = NoopActions{}
	}

	s := &Screen{
		source:        opts.Source,
		driveSource:   opts.DriveSource,
		actions:       actions,
		refreshWindow: opts.RefreshWindow,
		activeDrive:   opts.ActiveDrive,
	}
	s.thumbCache = thumbcache.New(opts.Thumbs, opts.ThumbsEnabled, s.requestRedraw)

	s.Reload()
	return s
}

// SetActiveDrive changes the active drive and refreshes the dashboard data.
func (s *Screen) SetActiveDrive(drive *domain.DriveInfo) {
	s.mu.Lock()
	s.activeDrive = drive
	s.stats = Stats{}
	s.recentMedia = nil
	s.recentAlbums = nil
	s.drivesReveal = nil
	s.mediaReveal = nil
	s.albumsReveal = nil
	s.mu.Unlock()

	s.Reload()
}

// Reload queries drives or dashboard metrics depending on whether a drive is active.
func (s *Screen) Reload() {
	s.mu.Lock()
	active := s.activeDrive
	src := s.source
	driveSrc := s.driveSource
	s.loading = true
	s.mu.Unlock()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		if active == nil || active.Status == "unmounted" {
			// Fetch connected drives for drive picker
			var drives []domain.DriveInfo
			if driveSrc != nil {
				if dList, err := driveSrc.ListDrives(ctx); err == nil {
					drives = dList
				}
			}

			s.mu.Lock()
			wasEmpty := len(s.drives) == 0
			s.drives = drives
			s.loading = false
			s.lastLoadedAt = time.Now()
			if wasEmpty && len(drives) > 0 {
				s.drivesReveal = mediacard.NewReveal(time.Now(), revealPer, revealMax, revealDuration)
			}
			s.mu.Unlock()
			s.requestRedraw()
			return
		}

		// Fetch dashboard statistics, recent media, and recent albums
		var (
			stats        Stats
			recentMedia  []domain.MediaItem
			recentAlbums []domain.AlbumSummary
		)

		if src != nil {
			if st, err := src.GetDashboardStats(ctx); err == nil {
				stats = st
			}
			if media, err := src.GetRecentMedia(ctx, 8); err == nil {
				recentMedia = media
			}
			if albums, err := src.GetRecentAlbums(ctx, 4); err == nil {
				recentAlbums = albums
			}
		}

		s.mu.Lock()
		wasMediaEmpty := len(s.recentMedia) == 0
		wasAlbumsEmpty := len(s.recentAlbums) == 0
		s.stats = stats
		s.recentMedia = recentMedia
		s.recentAlbums = recentAlbums
		s.loading = false
		s.lastLoadedAt = time.Now()
		now := time.Now()
		if wasMediaEmpty && len(recentMedia) > 0 {
			s.mediaReveal = mediacard.NewReveal(now, revealPer, revealMax, revealDuration)
		}
		if wasAlbumsEmpty && len(recentAlbums) > 0 {
			s.albumsReveal = mediacard.NewReveal(now, revealPer, revealMax, revealDuration)
		}
		s.mu.Unlock()
		s.requestRedraw()
	}()
}

// View renders the dashboard or drive picker screen for the current frame.
func (s *Screen) View(c *mui.Context) {
	s.thumbCache.Bind(c.Services())
	uitheme.Apply(c)
	tk := lobetheme.TokensOf(c)

	s.mu.RLock()
	active := s.activeDrive
	stale := s.source != nil && !s.loading && time.Since(s.lastLoadedAt) > 5*time.Second
	s.mu.RUnlock()
	if stale {
		// Keep counts fresh even when a database is changed by a worker or
		// another process without publishing a media-change event.
		s.Reload()
	}

	mui.Scroll(c).Grow(1).Basis(0).Children(func() {
		mui.Column(c).Fill().Padding(28, 28, 40).Gap(24).Children(func() {
			if active == nil || active.Status == "unmounted" {
				mui.Column(c.Key("dashboard-picker")).Fill().Gap(24).Children(func() {
					s.drivePicker(c, tk)
				})
			} else {
				mui.Column(c.Key("dashboard-active")).Fill().Gap(24).Children(func() {
					s.driveHeader(c, tk, active)
					s.statsPanel(c, tk, active)
					s.recentMediaSection(c, tk)
					s.recentAlbumsSection(c, tk)
				})
			}
		})
	})
}

func (s *Screen) requestRedraw() {
	if s.refreshWindow != nil {
		s.refreshWindow()
	}
}
