package viewer

import (
	"fmt"
	"math"
	"path/filepath"
	"time"

	mui "github.com/egoist/mygo/ui"
	uivideo "github.com/egoist/mygo/ui/video"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/choice"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"painless/internal/domain"
	"painless/internal/format"
)

const (
	// maxVideoZoom bounds zooming so a few notches cannot blow the frame up
	// into an unbounded texture, and zooming back out always reaches 1.
	maxVideoZoom = 8
	// videoZoomStep is one wheel notch: a quarter of the current size.
	videoZoomStep = 1.25
)

func (s *Screen) renderVideoPlayer(c *mui.Context, tk *lobetheme.Tokens, item *domain.MediaItem) {
	c.Key(item.FileHash)

	s.ensureVideoInitialized(item)

	// Theater stage: the frame fills the canvas and the slim control
	// strip sits at its foot, without a floating card around it.
	mui.Column(c).Grow(1).Basis(0).Children(func() {
		// Clip keeps a zoomed frame inside the stage instead of letting it
		// paint over the controls or the rest of the window.
		s.mu.RLock()
		zoomed := s.videoZoom > 1
		panning := s.videoPanning
		loading, videoErr := s.videoLoading, s.videoErr
		zoom, panX, panY := s.videoZoom, s.videoPanX, s.videoPanY
		s.mu.RUnlock()
		mui.Box(c).Grow(1).Basis(0).Children(func() {
			stageBox := mui.Box(c).Fill().Center().Clip().
				Cursor(stageCursor(zoomed, panning)).Bind(&s.stageHandle)
			// Take the wheel and drag anywhere on the stage, including the
			// letterboxed margins: the video element itself may not be under the
			// pointer, and the pressed element keeps the drag moves.
			stageBox.HandleInput(s.handleVideoInput).Children(func() {
				if s.videoPlayer != nil {
					// Contain keeps the player's aspect ratio while filling the
					// stage; the system engine decodes at the source ratio.
					// Scaling about the box's top-left and panning by the
					// pointer-anchored offset zooms into the pixel under the
					// mouse, not the middle of the frame.
					mui.Video(c, s.videoPlayer).Fill().Fit(mui.Contain).
						Transform(mui.Scaling(zoom, zoom).Then(mui.Translation(panX, panY))).
						TransformOrigin(0, 0)
					// Keep the spinner up until the first picture is ready. The
					// Video element above is still built, so the engine can
					// load and wake the frame that takes it away.
					if loading || !s.videoPlayer.Ready() {
						renderVideoLoading(c, tk, "Loading video…")
					}
				} else if loading {
					renderVideoLoading(c, tk, "Loading video…")
				} else if videoErr != "" {
					renderStageError(c, tk, lucide.Film(), videoErr, "Preview decoding is unavailable for this video.")
				} else {
					renderStageError(c, tk, lucide.Film(), "No video preview available", "Preview decoding is unavailable for this video.")
				}
			})
			if s.videoPlayer != nil && !loading && s.videoPlayer.Ready() && zoom > 1.01 {
				renderVideoZoomBadge(c, tk, zoom, func() { s.resetVideoZoom() })
			}
		})
		s.videoControlsBar(c, tk, item)
	})
}

func stageCursor(zoomed, panning bool) mui.Cursor {
	if panning {
		return mui.CursorGrabbing
	}
	if zoomed {
		return mui.CursorGrab
	}
	return mui.CursorDefault
}

// renderVideoLoading overlays a quiet spinner while a player opens or waits
// for its first frame, so the stage doesn't claim there is no video yet.
func renderVideoLoading(c *mui.Context, tk *lobetheme.Tokens, label string) {
	mui.Column(c).Absolute().Fill().Center().PassThrough().Children(func() {
		renderStageSpinner(c, tk, label)
	})
}

func renderStageError(c *mui.Context, tk *lobetheme.Tokens, icon *uiSVG, title, subtitle string) {
	mui.Column(c).Center().Gap(8).Padding(24).MaxWidth(360).Children(func() {
		mui.Icon(c, icon).FontSize(30).TextColor(tk.TextTertiary)
		mui.Text(c, title).FontSize(13).FontWeight(500).TextColor(tk.TextSecondary).TextAlign(mui.Center)
		if subtitle != "" {
			mui.Text(c, subtitle).FontSize(12).TextColor(tk.TextTertiary).TextAlign(mui.Center).Wrap()
		}
	})
}

func renderVideoZoomBadge(c *mui.Context, tk *lobetheme.Tokens, zoom float32, onReset func()) {
	mui.Row(c).Absolute().Top(12).Right(12).PassThrough().Children(func() {
		mui.Row(c).Key("video-zoom-badge").
			Padding(4, 10).Gap(6).Radius(999).AlignItems(mui.Center).
			Background(tk.BgElevated.Alpha(0.9)).
			Border(1, tk.BorderSecondary).
			Shadow(0, 4, 12, 0, tk.Shadow).
			Transition(hudPillTransition).
			Children(func() {
				mui.Text(c, fmt.Sprintf("%d%% · Drag to pan", int(math.Round(float64(zoom*100))))).
					FontSize(11).FontWeight(500).TextColor(tk.TextSecondary).
					FontFeatures("tnum").SingleLine()
				action.ActionIcon(c, lucide.X(), action.ActionIconProps{
					BlockSize: 20,
					GlyphSize: 12,
					Title:     "Reset Video Zoom",
				}).Radius(999).OnClick(onReset)
			})
	})
}

type uiSVG = mui.SVG

type zoomPanFields struct {
	zoom        *float32
	panX        *float32
	panY        *float32
	pointerDown *bool
	panning     *bool
	dragX       *float32
	dragY       *float32
	panStartX   *float32
	panStartY   *float32
	snapZoom    *bool
}

func (s *Screen) videoZoomPan() zoomPanFields {
	return zoomPanFields{
		zoom:        &s.videoZoom,
		panX:        &s.videoPanX,
		panY:        &s.videoPanY,
		pointerDown: &s.videoPointerDown,
		panning:     &s.videoPanning,
		dragX:       &s.videoDragX,
		dragY:       &s.videoDragY,
		panStartX:   &s.videoPanStartX,
		panStartY:   &s.videoPanStartY,
	}
}

func (s *Screen) handleStageZoomPan(ev mui.InputEvent, fields zoomPanFields, onDoubleClick func(x, y float32)) bool {
	switch ev.Kind {
	case mui.InputPointerDown:
		if ev.Button == 0 {
			if ev.Clicks >= 2 && onDoubleClick != nil {
				onDoubleClick(ev.X, ev.Y)
				return true
			}
			// Take the press so MyGo keeps sending its moves and release
			// to the stage even after the pointer leaves it. Panning is a
			// plain drag, but only while the frame is zoomed in.
			s.mu.Lock()
			*fields.pointerDown = true
			*fields.panning = *fields.zoom > 1
			*fields.dragX, *fields.dragY = ev.X, ev.Y
			*fields.panStartX, *fields.panStartY = *fields.panX, *fields.panY
			s.mu.Unlock()
			return true
		}
	case mui.InputPointerMove:
		s.mu.RLock()
		down := *fields.pointerDown
		s.mu.RUnlock()
		if down && ev.Button == 0 {
			s.mu.Lock()
			if *fields.zoom > 1 {
				// Pointer moves arrive in element-local (pre-transform)
				// coords; pan is a screen-space offset. Convert the drag
				// by the zoom so the picture follows the cursor exactly,
				// and the point under it is what the next zoom anchors on.
				zoom := *fields.zoom
				*fields.panning = true
				*fields.panX += (ev.X - *fields.dragX) * zoom
				*fields.panY += (ev.Y - *fields.dragY) * zoom
				if fields.snapZoom != nil {
					*fields.snapZoom = true
				}
			} else {
				// Back at 1x there is nothing to pan over.
				*fields.panning = false
			}
			*fields.dragX, *fields.dragY = ev.X, ev.Y
			s.mu.Unlock()
			s.requestRedraw()
			return true
		}
	case mui.InputPointerUp:
		s.mu.RLock()
		down := *fields.pointerDown
		s.mu.RUnlock()
		if down && ev.Button == 0 {
			s.mu.Lock()
			*fields.pointerDown = false
			*fields.panning = false
			if ev.Canceled {
				*fields.panX, *fields.panY = *fields.panStartX, *fields.panStartY
				if fields.snapZoom != nil {
					*fields.snapZoom = true
				}
			}
			s.mu.Unlock()
			s.requestRedraw()
			return true
		}
	case mui.InputZoom:
		if ev.Scale > 0 {
			s.zoomFieldsAt(fields, ev.X, ev.Y, ev.Scale, true)
			return true
		}
	case mui.InputScroll:
		if ev.DY == 0 {
			return false
		}
		factor := float32(1)
		if ev.Precise {
			// A touchpad sends many small, continuous deltas; map them to
			// a smooth zoom instead of one notch per event.
			factor = float32(math.Exp(-float64(ev.DY) / 240))
		} else if ev.DY < 0 {
			factor = videoZoomStep
		} else {
			factor = 1 / videoZoomStep
		}
		s.zoomFieldsAt(fields, ev.X, ev.Y, factor, true)
		return true
	}
	return false
}

// zoomFieldsAt scales the frame by factor. Zooming in keeps the picture point
// under the pointer fixed (MyGo reports it in element-local coords, so its
// screen offset is pan + zoom*p). Zooming out keeps the *original* zoom-in
// anchor instead of the cursor: pan grows as zoom-1, so scaling it by the
// change in zoom-1 retraces the zoom. The frame returns to center at 1x no
// matter where the cursor is when the user zooms out.
func (s *Screen) zoomFieldsAt(fields zoomPanFields, x, y, factor float32, snap bool) {
	if factor <= 0 || factor == 1 {
		return
	}
	s.mu.Lock()
	oldZoom := *fields.zoom
	zoom := oldZoom * factor
	if zoom < 1 {
		zoom, factor = 1, 1/oldZoom
	} else if zoom > maxVideoZoom {
		zoom, factor = maxVideoZoom, maxVideoZoom/oldZoom
	}
	if factor != 1 {
		if factor < 1 {
			// Retrace the existing zoom rather than re-anchoring at the
			// cursor, which would displace the frame on the way out.
			scale := float32(0)
			if oldZoom > 1 {
				scale = (zoom - 1) / (oldZoom - 1)
			}
			*fields.panX *= scale
			*fields.panY *= scale
		} else {
			// The cursor's screen offset is pan + zoom*p. Keep that point
			// at the same offset after the zoom, wherever we panned to.
			anchorX := *fields.panX + oldZoom*x
			anchorY := *fields.panY + oldZoom*y
			*fields.panX, *fields.panY = anchorX-zoom*x, anchorY-zoom*y
		}
		*fields.zoom = zoom
		if fields.snapZoom != nil && snap {
			*fields.snapZoom = true
		}
	}
	s.mu.Unlock()
	s.requestRedraw()
}

func resetFieldsZoomLocked(fields zoomPanFields, snap bool) {
	*fields.zoom, *fields.panX, *fields.panY = 1, 0, 0
	*fields.panning = false
	*fields.pointerDown = false
	if fields.snapZoom != nil && snap {
		*fields.snapZoom = true
	}
}

// handleVideoInput zooms on wheel notches, two-finger scroll and pinches,
// all at the pointer. X and Y here are element-local, as MyGo reports them.
func (s *Screen) handleVideoInput(ev mui.InputEvent) bool {
	return s.handleStageZoomPan(ev, s.videoZoomPan(), nil)
}

func (s *Screen) zoomVideoAt(x, y, factor float32) {
	s.zoomFieldsAt(s.videoZoomPan(), x, y, factor, true)
}

// resetVideoZoom returns the frame to its natural size.
func (s *Screen) resetVideoZoom() {
	s.mu.Lock()
	resetFieldsZoomLocked(s.videoZoomPan(), true)
	s.mu.Unlock()
	s.requestRedraw()
}

func (s *Screen) ensureVideoInitialized(item *domain.MediaItem) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.videoHash == item.FileHash {
		return
	}

	s.stopVideoLocked()
	s.videoHash = item.FileHash
	s.videoLoading = true
	s.videoErr = ""

	var fullPath string
	if s.driveRoot != "" {
		fullPath = filepath.Join(s.driveRoot, item.CurrentRelativePath)
	} else {
		fullPath = item.CurrentRelativePath
	}

	opener := s.videoOpener
	if opener == nil {
		opener = uivideo.Open
	}
	player, err := opener(fullPath)
	if err != nil {
		s.videoErr = "No video preview available"
		s.videoLoading = false
		return
	}
	// The player starts playing as soon as it is shown; with autoplay off,
	// open it paused so the first frame is there but nothing runs until the
	// user presses Play. stopVideoLocked already resumed the throttler.
	if s.autoplay != nil && !s.autoplay() {
		player.Pause()
	}
	s.videoPlayer = player
	s.videoLoading = false
}

func (s *Screen) videoControlsBar(c *mui.Context, tk *lobetheme.Tokens, item *domain.MediaItem) {
	mui.Row(c).Shrink(0).Padding(10, 16).AlignItems(mui.Center).Gap(12).
		Background(tk.BgContainer).BorderWidth(1, 0, 0, 0).BorderColor(tk.BorderSecondary).Children(func() {
		// Play/Pause button
		isPlaying := false
		if s.videoPlayer != nil {
			isPlaying = s.videoPlayer.Playing()
		}

		playIcon := lucide.Play()
		playTitle := "Play"
		if isPlaying {
			playIcon = lucide.Pause()
			playTitle = "Pause"
		}

		action.ActionIcon(c, playIcon, action.ActionIconProps{
			Variant: action.ActionIconFilled,
			Size:    lobetheme.Middle,
			Title:   playTitle,
		}).Radius(999).TextColor(tk.Text).OnClick(func() {
			s.togglePlayPause()
		})

		// Current Position and Duration
		var curPos, totalDur float64
		if s.videoPlayer != nil {
			curPos = s.videoPlayer.Position().Seconds()
			totalDur = s.videoPlayer.Duration().Seconds()
		}
		if totalDur <= 0 && item.DurationSeconds != nil {
			totalDur = float64(*item.DurationSeconds)
		}

		mui.Row(c).AlignItems(mui.Center).Gap(4).Shrink(0).Children(func() {
			mui.Text(c, format.DurationMMSS(curPos)).
				FontSize(12).FontWeight(500).TextColor(tk.Text).
				FontFeatures("tnum").SingleLine()
			mui.Text(c, "/").
				FontSize(12).TextColor(tk.TextTertiary).SingleLine()
			mui.Text(c, format.DurationMMSS(totalDur)).
				FontSize(12).TextColor(tk.TextSecondary).
				FontFeatures("tnum").SingleLine()
		})

		// Scrubber slider. While dragged, the slider keeps its own value; the
		// player seeks as the value settles instead of on every pixel.
		sliderPos := curPos
		if !s.seekAt.IsZero() && time.Since(s.seekAt) < time.Second {
			sliderPos = s.seekPos
		}
		slider := choice.Slider(c, &sliderPos, choice.SliderProps{
			Min:      0,
			Max:      totalDur,
			Disabled: s.videoPlayer == nil || totalDur <= 0,
		}).Grow(1)
		pressed := slider.Pressed()
		if pressed {
			s.scrubbing = true
		}
		if slider.Changed() {
			s.seekPos, s.seekAt = sliderPos, time.Now()
			if !s.scrubbing && s.videoPlayer != nil {
				s.videoPlayer.Seek(time.Duration(sliderPos * float64(time.Second)))
			}
		}
		if s.scrubbing && !pressed {
			s.scrubbing = false
			s.seekPos, s.seekAt = sliderPos, time.Now()
			if s.videoPlayer != nil {
				s.videoPlayer.Seek(time.Duration(sliderPos * float64(time.Second)))
			}
		}

		// Volume/Mute button
		isMuted := false
		if s.videoPlayer != nil {
			isMuted = s.videoPlayer.Muted()
		}

		muteIcon := lucide.Volume2()
		muteTitle := "Mute"
		if isMuted {
			muteIcon = lucide.VolumeX()
			muteTitle = "Unmute"
		}

		muteBtn := action.ActionIcon(c, muteIcon, action.ActionIconProps{
			Size:   lobetheme.Middle,
			Active: isMuted,
			Title:  muteTitle,
		}).TextColor(tk.TextSecondary)
		if isMuted {
			muteBtn.TextColor(tk.Text)
		}
		muteBtn.OnClick(func() {
			if s.videoPlayer != nil {
				s.videoPlayer.SetMuted(!isMuted)
				s.requestRedraw()
			}
		})

		// Zoom readout doubles as a reset: the current scale is visible, and
		// a click returns to the full frame without a reverse wheel gesture.
		s.mu.RLock()
		zoom := s.videoZoom
		s.mu.RUnlock()
		zoomVariant := action.Text
		if zoom > 1.01 {
			zoomVariant = action.Filled
		}
		zoomBtn := action.Button(c, fmt.Sprintf("%d%%", int(math.Round(float64(zoom*100)))), action.ButtonProps{
			Variant: zoomVariant,
			Size:    lobetheme.Small,
		}).Shrink(0).Radius(999).FontFeatures("tnum").Label("Reset Video Zoom")
		if zoom <= 1.01 {
			zoomBtn.TextColor(tk.TextSecondary)
		}
		zoomBtn.OnClick(func() { s.resetVideoZoom() })
	})
}

func (s *Screen) togglePlayPause() {
	if s.videoPlayer == nil {
		// If video player isn't active (e.g. test or unsupported), still toggle throttler for testing
		s.mu.Lock()
		if s.throttler != nil {
			s.throttler.Pause()
		}
		s.mu.Unlock()
		s.requestRedraw()
		return
	}

	if s.videoPlayer.Playing() {
		s.videoPlayer.Pause()
		if s.throttler != nil {
			s.throttler.Resume()
		}
	} else {
		s.videoPlayer.Play()
		if s.throttler != nil {
			s.throttler.Pause()
		}
	}
	s.requestRedraw()
}

func (s *Screen) stopVideo() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopVideoLocked()
}

func (s *Screen) stopVideoLocked() {
	if s.videoPlayer != nil {
		s.videoPlayer.Pause()
		s.videoPlayer.Close()
		s.videoPlayer = nil
	}
	s.videoHash = ""
	// A new frame starts at its natural size; zoom belongs to the video it
	// was applied to, not to the screen or the next item.
	s.videoZoom, s.videoPanX, s.videoPanY = 1, 0, 0
	s.videoPanning = false
	s.videoPointerDown = false
	s.videoLoading = false
	s.videoErr = ""

	if s.throttler != nil {
		s.throttler.Resume()
	}
}
