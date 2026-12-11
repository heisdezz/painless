package viewer

import (
	"context"
	"fmt"
	"sync"
	"time"

	mui "github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"painless/internal/domain"
	"painless/internal/format"
	uitheme "painless/internal/ui/theme"
)

// Throttler pauses background work (like thumbnails) during active video playback.
type Throttler interface {
	Pause()
	Resume()
}

// FileOpener allows opening media files for pure Go decoding.
type FileOpener interface {
	ReadFile(relPath string) ([]byte, error)
}

// VideoOpener opens a video for the native player. uivideo.Open is the
// default; tests inject one backed by a synthetic decoder.
type VideoOpener func(path string) (*mui.VideoPlayer, error)

// Source fetches media metadata if not already loaded.
type Source interface {
	GetByID(ctx context.Context, id int64) (*domain.MediaItem, error)
}

// Options configures the media viewer screen.
type Options struct {
	DriveRoot     string
	Throttler     Throttler
	FileOpener    FileOpener
	VideoOpener   VideoOpener
	Autoplay      func() bool // nil means videos autoplay
	Source        Source
	RefreshWindow func()
	OnClose       func()
}

// Screen coordinates high-res photo inspection, video playback, and EXIF drawer.
type Screen struct {
	driveRoot     string
	throttler     Throttler
	fileOpener    FileOpener
	videoOpener   VideoOpener
	autoplay      func() bool
	source        Source
	refreshWindow func()
	onClose       func()

	// Navigation & items state
	items        []domain.MediaItem
	currentIndex int
	currentItem  *domain.MediaItem
	activeID     int64
	loading      bool
	loadErr      string

	// Info rail state
	drawerOpen bool

	// Image state
	currentImageSrc mui.ImageSource
	imageLoading    bool
	imageFailed     bool
	loadedHash      string

	// Video state
	videoPlayer  *mui.VideoPlayer
	videoHash    string
	videoLoading bool
	videoErr     string

	// Video zoom: scale about the video box's top-left, with a pan that
	// keeps the point under the pointer in place while zooming.
	videoZoom float32
	videoPanX float32
	videoPanY float32

	// Ctrl+drag pan: the press's last pointer point, and the pan to restore
	// if the system cancels the gesture.
	videoPointerDown bool
	videoPanning     bool
	videoDragX       float32
	videoDragY       float32
	videoPanStartX   float32
	videoPanStartY   float32

	// Image zoom/pan state (mirrors video zoom/pan interaction).
	imageZoom        float32
	imagePanX        float32
	imagePanY        float32
	imagePointerDown bool
	imagePanning     bool
	imageDragX       float32
	imageDragY       float32
	imagePanStartX   float32
	imagePanStartY   float32
	imageSnapZoom    bool

	stageHandle mui.Handle

	// Scrub state: the slider holds its own value while dragging and seeks
	// once on release so the player is not restarted every frame.
	seekPos   float64
	seekAt    time.Time
	scrubbing bool

	mu sync.RWMutex
}

var (
	viewerEase = mui.CubicBezier(0.22, 1, 0.36, 1)

	canvasTransition = mui.ElementTransition{
		Duration: 220 * time.Millisecond,
		Ease:     viewerEase,
		Width:    true,
	}

	hudPillTransition = mui.ElementTransition{
		Duration:     180 * time.Millisecond,
		ExitDuration: 120 * time.Millisecond,
		Ease:         mui.EaseOut,
		Position:     true,
		Enter:        &mui.Motion{Y: 6, Opacity: 0},
		Exit:         &mui.Motion{Y: 6, Opacity: 0},
	}

	imageEnterTransition = mui.ElementTransition{
		Duration: 180 * time.Millisecond,
		Ease:     mui.EaseOut,
		Position: true,
		Enter:    &mui.Motion{Scale: 0.985, Opacity: 0},
	}

	zoomButtonAnim = mui.Animation{
		Duration: 160 * time.Millisecond,
		Ease:     viewerEase,
	}
)

// New creates an initialized media viewer screen.
func New(opts Options) *Screen {
	return &Screen{
		driveRoot:     opts.DriveRoot,
		throttler:     opts.Throttler,
		fileOpener:    opts.FileOpener,
		videoOpener:   opts.VideoOpener,
		autoplay:      opts.Autoplay,
		source:        opts.Source,
		refreshWindow: opts.RefreshWindow,
		onClose:       opts.OnClose,
		drawerOpen:    true,
		videoZoom:     1,
		imageZoom:     1,
	}
}

func (s *Screen) resetMediaStateLocked() {
	s.stopVideoLocked()
	s.resetImageZoomLocked()
	s.loadedHash = ""
	s.currentImageSrc = nil
	s.imageLoading = false
	s.imageFailed = false
}

// Open loads a specific media item by ID using the provided source.
func (s *Screen) Open(id int64) {
	s.mu.Lock()
	s.resetMediaStateLocked()
	s.activeID = id
	s.currentItem = nil
	s.loading = true
	s.loadErr = ""
	s.mu.Unlock()

	s.requestRedraw()

	if s.source == nil {
		s.mu.Lock()
		s.loading = false
		s.loadErr = "No media repository source configured"
		s.mu.Unlock()
		s.requestRedraw()
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		item, err := s.source.GetByID(ctx, id)
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.activeID != id {
			return
		}
		s.loading = false
		if err != nil {
			s.loadErr = fmt.Sprintf("Failed to load media #%d: %v", id, err)
		} else {
			s.currentItem = item
		}
		s.requestRedraw()
	}()
}

// OpenItem opens the viewer for a specific media item with navigation context.
func (s *Screen) OpenItem(item domain.MediaItem, allItems []domain.MediaItem) {
	s.mu.Lock()
	s.resetMediaStateLocked()
	s.items = allItems
	s.currentItem = &item
	s.currentIndex = 0
	for i, it := range allItems {
		if it.ID == item.ID {
			s.currentIndex = i
			break
		}
	}
	s.activeID = item.ID
	s.loading = false
	s.loadErr = ""
	s.mu.Unlock()

	s.requestRedraw()
}

// CurrentItem returns the currently displayed media item.
func (s *Screen) CurrentItem() *domain.MediaItem {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.currentItem
}

// IsOpen reports whether a media item is currently being viewed.
func (s *Screen) IsOpen() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.currentItem != nil
}

// NextItem navigates to the next media item in sequence.
func (s *Screen) NextItem() {
	s.mu.Lock()
	if len(s.items) == 0 {
		s.mu.Unlock()
		return
	}
	s.resetMediaStateLocked()
	s.currentIndex = (s.currentIndex + 1) % len(s.items)
	s.currentItem = &s.items[s.currentIndex]
	s.activeID = s.currentItem.ID
	s.mu.Unlock()

	s.requestRedraw()
}

// PrevItem navigates to the previous media item in sequence.
func (s *Screen) PrevItem() {
	s.mu.Lock()
	if len(s.items) == 0 {
		s.mu.Unlock()
		return
	}
	s.resetMediaStateLocked()
	s.currentIndex = (s.currentIndex - 1 + len(s.items)) % len(s.items)
	s.currentItem = &s.items[s.currentIndex]
	s.activeID = s.currentItem.ID
	s.mu.Unlock()

	s.requestRedraw()
}

// ToggleDrawer opens or closes the EXIF metadata drawer.
func (s *Screen) ToggleDrawer() {
	s.mu.Lock()
	s.drawerOpen = !s.drawerOpen
	s.mu.Unlock()
	s.requestRedraw()
}

// Close closes the viewer and stops active playback.
func (s *Screen) Close() {
	s.mu.Lock()
	s.resetMediaStateLocked()
	s.currentItem = nil
	s.items = nil
	s.loading = false
	s.loadErr = ""
	s.drawerOpen = false
	s.mu.Unlock()

	if s.onClose != nil {
		s.onClose()
	}
	s.requestRedraw()
}

// View builds one frame of the media viewer screen.
func (s *Screen) View(c *mui.Context) {
	uitheme.Apply(c)
	tk := lobetheme.TokensOf(c)

	s.mu.RLock()
	itemPtr := s.currentItem
	loading := s.loading
	loadErr := s.loadErr
	drawerOpen := s.drawerOpen
	s.mu.RUnlock()

	// The stage is the screen's one root, keyed so it never passes for an
	// element of another screen. Whatever takes the screen away — a rail
	// item, a shortcut, the window closing — unmounts it, and playback
	// stops with it instead of running on behind the next screen.
	stage := mui.Column(c).Key("viewer-stage").Fill().Background(tk.BgLayout)
	stage.OnUnmount(s.stopVideo)

	if itemPtr == nil {
		stage.Center().Children(func() {
			switch {
			case loading:
				renderStageSpinner(c, tk, "Loading media…")
			case loadErr != "":
				s.renderLoadError(c, tk, loadErr)
			default:
				display.Empty(c, display.EmptyProps{
					Icon:        lucide.Image(),
					Title:       "No media selected",
					Description: "Select an image or video from the Library to inspect.",
				})
			}
		})
		return
	}

	item := *itemPtr
	isVideo := item.Type() == domain.MediaTypeVideo

	// Global key handlers for gallery navigation, inspector, and zoom
	c.OnWindowShortcut(0, mui.KeyLeft, func() {
		s.PrevItem()
	})
	c.OnWindowShortcut(0, mui.KeyRight, func() {
		s.NextItem()
	})
	c.OnWindowShortcut(0, mui.KeyEscape, func() {
		s.Close()
	})
	c.OnWindowShortcut(0, mui.KeyI, func() {
		s.ToggleDrawer()
	})
	if isVideo {
		c.OnWindowShortcut(0, mui.KeySpace, func() {
			s.togglePlayPause()
		})
	}
	c.OnWindowShortcut(0, mui.KeyEqual, func() {
		s.stepActiveZoom(c, isVideo, videoZoomStep)
	})
	c.OnWindowShortcut(0, mui.KeyMinus, func() {
		s.stepActiveZoom(c, isVideo, 1/videoZoomStep)
	})
	c.OnWindowShortcut(0, mui.Key0, func() {
		if isVideo {
			s.resetVideoZoom()
		} else {
			s.resetImageZoom(false)
		}
	})

	// Theater layout: slim chrome over the stage, inspector rail right.
	stage.Children(func() {
		// Top bar
		s.renderTopBar(c, tk, item, drawerOpen)

		// Stage + inspector rail
		mui.Row(c).Grow(1).Basis(0).AlignItems(mui.Stretch).Children(func() {
			mui.Box(c).Key("viewer-canvas").Grow(1).Basis(0).Transition(canvasTransition).Children(func() {
				if isVideo {
					s.renderVideoPlayer(c, tk, &item)
				} else {
					s.renderImageViewer(c, tk, &item)
				}
			})
			if drawerOpen {
				s.infoRail(c, tk, item)
			}
		})
	})
}

func (s *Screen) renderLoadError(c *mui.Context, tk *lobetheme.Tokens, loadErr string) {
	mui.Column(c).Center().Gap(10).Padding(24).MaxWidth(420).Children(func() {
		mui.Icon(c, lucide.AlertCircle()).FontSize(32).TextColor(tk.Error)
		mui.Text(c, "Unable to load media").FontSize(15).FontWeight(600).TextColor(tk.Text)
		mui.Text(c, loadErr).FontSize(12).TextColor(tk.TextSecondary).TextAlign(mui.Center).Wrap()
		if s.onClose != nil {
			mui.Box(c).Padding(4, 0, 0).Children(func() {
				action.Button(c, "Back to Library", action.ButtonProps{
					Variant: action.Default,
					Size:    lobetheme.Middle,
				}).OnClick(func() {
					s.Close()
				})
			})
		}
	})
}

func renderStageSpinner(c *mui.Context, tk *lobetheme.Tokens, label string) {
	mui.Column(c).Center().Gap(12).Children(func() {
		spin := mui.Icon(c, lucide.LoaderCircle()).FontSize(28).TextColor(tk.TextSecondary)
		spin.Rotate(spin.Loop("stage-loading", time.Second, mui.Linear) * 360)
		mui.Text(c, label).FontSize(12).TextColor(tk.TextSecondary)
	})
}

func (s *Screen) renderTopBar(c *mui.Context, tk *lobetheme.Tokens, item domain.MediaItem, drawerOpen bool) {
	mui.Row(c).Shrink(0).Height(50).Padding(0, 14).AlignItems(mui.Center).Gap(10).
		Background(tk.BgContainer).BorderWidth(0, 0, 1, 0).BorderColor(tk.BorderSecondary).Children(func() {
		// Back to the library
		action.ActionIcon(c, lucide.ArrowLeft(), action.ActionIconProps{
			Size:  lobetheme.Middle,
			Title: "Back to Library",
		}).OnClick(func() {
			s.Close()
		})

		fileName := format.BaseName(item.CurrentRelativePath)
		mui.Text(c, fileName).FontSize(13).FontWeight(600).TextColor(tk.Text).
			Shrink(1).MinWidth(0).SingleLine().TruncateMiddle()

		s.mu.RLock()
		total := len(s.items)
		currIdx := s.currentIndex + 1
		s.mu.RUnlock()
		if total > 0 {
			mui.Box(c).Padding(2, 8).Radius(999).Background(tk.FillTertiary).
				Border(1, tk.BorderSecondary).Shrink(0).Children(func() {
				mui.Text(c, fmt.Sprintf("%d of %d", currIdx, total)).
					FontSize(11).FontWeight(500).TextColor(tk.TextSecondary).
					FontFeatures("tnum").SingleLine()
			})
		}

		mui.Box(c).Grow(1)

		prevBtn := action.ActionIcon(c, lucide.ChevronLeft(), action.ActionIconProps{
			Size:  lobetheme.Middle,
			Title: "Previous Item",
		})
		if total <= 1 {
			prevBtn.Disabled(true)
		}
		prevBtn.OnClick(func() {
			s.PrevItem()
		})

		nextBtn := action.ActionIcon(c, lucide.ChevronRight(), action.ActionIconProps{
			Size:  lobetheme.Middle,
			Title: "Next Item",
		})
		if total <= 1 {
			nextBtn.Disabled(true)
		}
		nextBtn.OnClick(func() {
			s.NextItem()
		})

		mui.Box(c).Size(1, 16).Background(tk.BorderSecondary).Shrink(0)

		infoBtn := action.ActionIcon(c, lucide.Info(), action.ActionIconProps{
			Size:   lobetheme.Middle,
			Active: drawerOpen,
			Title:  "Toggle Media Details",
		})
		if drawerOpen {
			infoBtn.TextColor(tk.Text)
		}
		infoBtn.OnClick(func() {
			s.ToggleDrawer()
		})

		action.ActionIcon(c, lucide.X(), action.ActionIconProps{
			Size:  lobetheme.Middle,
			Title: "Close Viewer",
		}).OnClick(func() {
			s.Close()
		})
	})
}

func (s *Screen) stageCenter(c *mui.Context) (float32, float32) {
	b := s.stageHandle.Bounds(c)
	if b.W > 0 && b.H > 0 {
		return b.W / 2, b.H / 2
	}
	return 320, 240
}

func (s *Screen) stepActiveZoom(c *mui.Context, isVideo bool, factor float32) {
	cx, cy := s.stageCenter(c)
	if isVideo {
		s.zoomVideoAt(cx, cy, factor)
		return
	}
	s.zoomImageAt(cx, cy, factor, false)
}

func (s *Screen) requestRedraw() {
	if s.refreshWindow != nil {
		s.refreshWindow()
	}
}
