// Package thumbcache provides an asynchronous, worker-bounded UI thumbnail
// bitmap cache shared by screens displaying media tiles.
package thumbcache

import (
	"context"
	"sync"

	mui "github.com/egoist/mygo/ui"

	"painless/internal/domain"
)

// Thumbnailer returns cached or freshly generated thumbnail image bytes.
type Thumbnailer interface {
	Get(ctx context.Context, item domain.MediaItem) ([]byte, error)
}

// Cache serves decoded thumbnails from a UI-thread bitmap map and loads
// missing ones on a bounded worker pool. Workers never touch *mui.Context.
type Cache struct {
	thumbs   Thumbnailer
	enabled  func() bool
	onLoaded func()

	mu       sync.Mutex
	pending  map[string]bool
	fetched  map[string][]byte
	limits   chan struct{}
	services mui.Services
	bitmaps  map[string]*mui.Bitmap
}

// New creates a thumbnail cache backed by thumbs. If enabled is non-nil,
// thumbnails are hidden and no workers are scheduled while it returns false.
func New(thumbs Thumbnailer, enabled func() bool, onLoaded func()) *Cache {
	return &Cache{
		thumbs:   thumbs,
		enabled:  enabled,
		onLoaded: onLoaded,
		pending:  make(map[string]bool),
		fetched:  make(map[string][]byte),
		limits:   make(chan struct{}, 4),
		bitmaps:  make(map[string]*mui.Bitmap),
	}
}

// Bind updates the UI services used to request a frame when a worker finishes.
// Must be called from the UI thread.
func (c *Cache) Bind(services mui.Services) {
	c.mu.Lock()
	c.services = services
	c.mu.Unlock()
}

// Len returns the number of decoded bitmaps currently cached.
func (c *Cache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.bitmaps)
}

// Has reports whether a decoded bitmap is cached for hash.
func (c *Cache) Has(hash string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.bitmaps[hash] != nil
}

// Bitmap returns the decoded thumbnail for item, scheduling an asynchronous
// fetch if needed. Must be called from the UI thread.
func (c *Cache) Bitmap(item domain.MediaItem) *mui.Bitmap {
	if c == nil || c.disabled() {
		return nil
	}
	c.mu.Lock()
	if bitmap, ok := c.bitmaps[item.FileHash]; ok {
		c.mu.Unlock()
		return bitmap
	}
	if data, ok := c.fetched[item.FileHash]; ok {
		delete(c.fetched, item.FileHash)
		c.mu.Unlock()
		bitmap, err := mui.DecodeBitmap(data)
		if err != nil {
			return nil
		}
		c.mu.Lock()
		c.bitmaps[item.FileHash] = bitmap
		c.mu.Unlock()
		return bitmap
	}
	if c.pending[item.FileHash] || c.thumbs == nil {
		c.mu.Unlock()
		return nil
	}
	c.pending[item.FileHash] = true
	services := c.services
	c.mu.Unlock()

	go func(hash string, media domain.MediaItem) {
		defer func() {
			c.mu.Lock()
			delete(c.pending, hash)
			c.mu.Unlock()
		}()
		select {
		case c.limits <- struct{}{}:
			defer func() { <-c.limits }()
		default:
			return
		}
		data, err := c.thumbs.Get(context.Background(), media)
		if err != nil || len(data) == 0 {
			return
		}
		c.mu.Lock()
		c.fetched[hash] = data
		c.mu.Unlock()
		services.Invalidate()
		if c.onLoaded != nil {
			c.onLoaded()
		}
	}(item.FileHash, item)

	return nil
}

func (c *Cache) disabled() bool {
	return c.enabled != nil && !c.enabled()
}
