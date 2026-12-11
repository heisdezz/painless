package thumbcache

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"sync/atomic"
	"testing"
	"time"

	"painless/internal/domain"
)

type fakeThumbs struct{ calls atomic.Int64 }

func (f *fakeThumbs) Get(context.Context, domain.MediaItem) ([]byte, error) {
	f.calls.Add(1)
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	img.Set(0, 0, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func waitCond(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("condition never met")
}

func TestCacheDisabledToggle(t *testing.T) {
	enabled := false
	thumbs := &fakeThumbs{}
	cache := New(thumbs, func() bool { return enabled }, nil)
	item := domain.MediaItem{ID: 1, FileHash: "h1", CurrentRelativePath: "a.jpg"}

	if got := cache.Bitmap(item); got != nil {
		t.Fatal("disabled cache served a bitmap")
	}
	time.Sleep(30 * time.Millisecond)
	if calls := thumbs.calls.Load(); calls != 0 {
		t.Fatalf("disabled cache scheduled %d fetches, want 0", calls)
	}

	enabled = true
	if got := cache.Bitmap(item); got != nil {
		t.Fatal("first fetch should be async")
	}
	waitCond(t, func() bool {
		cache.Bitmap(item)
		return cache.Has(item.FileHash)
	})

	enabled = false
	if got := cache.Bitmap(item); got != nil {
		t.Fatal("disabled cache served a cached bitmap")
	}
	if calls := thumbs.calls.Load(); calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}

	enabled = true
	if got := cache.Bitmap(item); got == nil {
		t.Fatal("re-enabled cache lost cached bitmap")
	}
	if calls := thumbs.calls.Load(); calls != 1 {
		t.Fatalf("re-enable refetched: %d calls, want 1", calls)
	}
}
