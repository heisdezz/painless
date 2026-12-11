package viewer

import (
	"fmt"
	"math"
	"os"
	"path/filepath"

	mui "github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"painless/internal/domain"
	"painless/internal/format"
)

func (s *Screen) renderImageViewer(c *mui.Context, tk *lobetheme.Tokens, item *domain.MediaItem) {
	c.Key(item.FileHash)

	s.ensureImageLoaded(item)

	s.mu.RLock()
	src := s.currentImageSrc
	loading := s.imageLoading
	failed := s.imageFailed
	zoom, panX, panY := s.imageZoom, s.imagePanX, s.imagePanY
	panning := s.imagePanning
	s.mu.RUnlock()

	fileName := format.BaseName(item.CurrentRelativePath)

	mui.Box(c).Grow(1).Basis(0).Children(func() {
		stageBox := mui.Box(c).Fill().Center().Clip().
			Cursor(stageCursor(zoom > 1, panning)).Bind(&s.stageHandle)
		stageBox.HandleInput(s.handleImageInput).Children(func() {
			switch {
			case loading:
				renderStageSpinner(c, tk, "Loading image…")
			case failed || src == nil:
				renderStageError(c, tk, lucide.ImageOff(), "Unable to load image", fileName)
			default:
				dispZoom, dispPanX, dispPanY := zoom, panX, panY
				if s.consumeImageSnap() {
					stageBox.Jump("img-zoom", zoom)
					stageBox.Jump("img-panx", panX)
					stageBox.Jump("img-pany", panY)
				} else {
					dispZoom = stageBox.AnimateTo("img-zoom", zoom, zoomButtonAnim)
					dispPanX = stageBox.AnimateTo("img-panx", panX, zoomButtonAnim)
					dispPanY = stageBox.AnimateTo("img-pany", panY, zoomButtonAnim)
				}

				mui.Image(c, src).Key(item.FileHash).Fill().Fit(mui.Contain).
					Label(fileName).IgnoreInput(true).
					Transform(mui.Scaling(dispZoom, dispZoom).Then(mui.Translation(dispPanX, dispPanY))).
					TransformOrigin(0, 0).
					Transition(imageEnterTransition)
			}
		})
		if !loading && !failed && src != nil {
			s.renderImageZoomHUD(c, tk, zoom)
		}
	})
}

func (s *Screen) renderImageZoomHUD(c *mui.Context, tk *lobetheme.Tokens, zoom float32) {
	mui.Row(c).Absolute().Bottom(16).Left(0).Right(0).Justify(mui.Center).PassThrough().Children(func() {
		mui.Row(c).Key("image-zoom-hud").
			Padding(4, 6).Gap(2).Radius(999).AlignItems(mui.Center).
			Background(tk.BgElevated.Alpha(0.92)).
			Border(1, tk.BorderSecondary).
			Shadow(0, 4, 14, 0, tk.Shadow).
			Transition(hudPillTransition).
			Children(func() {
				outBtn := action.ActionIcon(c, lucide.ZoomOut(), action.ActionIconProps{
					BlockSize: 28,
					GlyphSize: 15,
					Title:     "Zoom Out",
				}).Radius(999)
				if zoom <= 1.001 {
					outBtn.Disabled(true)
				}
				outBtn.OnClick(func() {
					cx, cy := s.stageCenter(c)
					s.zoomImageAt(cx, cy, 1/videoZoomStep, false)
				})

				pct := int(math.Round(float64(zoom * 100)))
				resetBtn := action.Button(c, fmt.Sprintf("%d%%", pct), action.ButtonProps{
					Variant: action.Text,
					Size:    lobetheme.Small,
				}).Radius(999).FontFeatures("tnum").Label("Reset Zoom")
				if zoom > 1.001 {
					resetBtn.TextColor(tk.Text)
				} else {
					resetBtn.TextColor(tk.TextSecondary)
				}
				resetBtn.OnClick(func() {
					s.resetImageZoom(false)
				})

				inBtn := action.ActionIcon(c, lucide.ZoomIn(), action.ActionIconProps{
					BlockSize: 28,
					GlyphSize: 15,
					Title:     "Zoom In",
				}).Radius(999)
				if zoom >= maxVideoZoom-0.001 {
					inBtn.Disabled(true)
				}
				inBtn.OnClick(func() {
					cx, cy := s.stageCenter(c)
					s.zoomImageAt(cx, cy, videoZoomStep, false)
				})

				if zoom > 1.001 {
					mui.Box(c).Size(1, 14).Background(tk.BorderSecondary).Shrink(0)
					action.ActionIcon(c, lucide.Shrink(), action.ActionIconProps{
						BlockSize: 28,
						GlyphSize: 14,
						Title:     "Fit to Screen",
					}).Radius(999).OnClick(func() {
						s.resetImageZoom(false)
					})
				}
			})
	})
}

func (s *Screen) imageZoomPan() zoomPanFields {
	return zoomPanFields{
		zoom:        &s.imageZoom,
		panX:        &s.imagePanX,
		panY:        &s.imagePanY,
		pointerDown: &s.imagePointerDown,
		panning:     &s.imagePanning,
		dragX:       &s.imageDragX,
		dragY:       &s.imageDragY,
		panStartX:   &s.imagePanStartX,
		panStartY:   &s.imagePanStartY,
		snapZoom:    &s.imageSnapZoom,
	}
}

func (s *Screen) handleImageInput(ev mui.InputEvent) bool {
	return s.handleStageZoomPan(ev, s.imageZoomPan(), func(x, y float32) {
		s.mu.RLock()
		zoomed := s.imageZoom > 1.01
		s.mu.RUnlock()
		if zoomed {
			s.resetImageZoom(false)
			return
		}
		s.zoomImageAt(x, y, 2, false)
	})
}

func (s *Screen) zoomImageAt(x, y, factor float32, snap bool) {
	s.zoomFieldsAt(s.imageZoomPan(), x, y, factor, snap)
}

func (s *Screen) resetImageZoom(snap bool) {
	s.mu.Lock()
	resetFieldsZoomLocked(s.imageZoomPan(), snap)
	s.mu.Unlock()
	s.requestRedraw()
}

func (s *Screen) resetImageZoomLocked() {
	resetFieldsZoomLocked(s.imageZoomPan(), true)
}

func (s *Screen) consumeImageSnap() bool {
	s.mu.Lock()
	snap := s.imageSnapZoom
	s.imageSnapZoom = false
	s.mu.Unlock()
	return snap
}

func (s *Screen) ensureImageLoaded(item *domain.MediaItem) {
	s.mu.Lock()
	if s.loadedHash == item.FileHash {
		s.mu.Unlock()
		return
	}
	s.loadedHash = item.FileHash
	s.currentImageSrc = nil
	s.imageLoading = true
	s.imageFailed = false
	s.mu.Unlock()

	go func(hash, relPath string) {
		var data []byte
		var err error

		if s.fileOpener != nil {
			data, err = s.fileOpener.ReadFile(relPath)
		} else if s.driveRoot != "" {
			fullPath := filepath.Join(s.driveRoot, relPath)
			data, err = os.ReadFile(fullPath)
		}

		if err != nil || len(data) == 0 {
			s.mu.Lock()
			if s.loadedHash == hash {
				s.imageLoading = false
				s.imageFailed = true
			}
			s.mu.Unlock()
			s.requestRedraw()
			return
		}

		imgSrc, decErr := mui.DecodeImage(data)
		s.mu.Lock()
		if s.loadedHash == hash {
			s.imageLoading = false
			if decErr != nil {
				s.imageFailed = true
			} else {
				s.currentImageSrc = imgSrc
			}
		}
		s.mu.Unlock()
		s.requestRedraw()
	}(item.FileHash, item.CurrentRelativePath)
}
