package thumbnail

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"golang.org/x/image/webp"

	"painless/internal/domain"
	"painless/internal/state"
)

func TestServiceGetThumbnailsDisabled(t *testing.T) {
	store := state.NewStore()
	store.SetThumbnailsEnabled(false)
	svc := New(Options{Store: store})
	defer svc.Close()

	item := domain.MediaItem{FileHash: "a", CurrentRelativePath: "photos/a.jpg", MimeType: "image/jpeg", FileSize: 100}
	data, err := svc.Get(context.Background(), item)
	if err != nil {
		t.Fatalf("Get err = %v", err)
	}
	if len(data) != 0 {
		t.Fatalf("Get returned %d bytes with thumbnails disabled, want none", len(data))
	}
}

func TestDecodeImageOversizedRejected(t *testing.T) {
	orig := maxDecodePixels
	maxDecodePixels = 100 // below a normal photo's pixel count
	t.Cleanup(func() { maxDecodePixels = orig })

	path := filepath.Join(t.TempDir(), "big.jpg")
	writeTestJPEG(t, path, 512, 384)
	if _, err := decodeImage(path); !errors.Is(err, ErrOversizedImage) {
		t.Fatalf("decodeImage err = %v, want ErrOversizedImage", err)
	}
}

func TestDecodeImageNormal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "small.jpg")
	writeTestJPEG(t, path, 512, 384)
	img, err := decodeImage(path)
	if err != nil {
		t.Fatalf("decodeImage err = %v", err)
	}
	if img.Bounds().Dx() != 512 || img.Bounds().Dy() != 384 {
		t.Fatalf("bounds = %v, want 512x384", img.Bounds())
	}
}

func writeTestJPEG(t testing.TB, path string, width, height int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 128, A: 255})
		}
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := jpeg.Encode(file, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
}

func writeTestGIF(t testing.TB, path string, width, height int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	paletted := image.NewPaletted(image.Rect(0, 0, width, height), color.Palette{
		color.RGBA{R: 255, G: 0, B: 0, A: 255},
		color.RGBA{R: 0, G: 128, B: 255, A: 255},
	})
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			if (x+y)%2 == 0 {
				paletted.SetColorIndex(x, y, 0)
			} else {
				paletted.SetColorIndex(x, y, 1)
			}
		}
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := gif.Encode(file, paletted, nil); err != nil {
		t.Fatal(err)
	}
}

func assertWebP(t *testing.T, data []byte, maxDimension int) {
	t.Helper()
	if len(data) < 16 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		t.Fatalf("not a WebP image: % q", data[:min(len(data), 16)])
	}
	config, err := webp.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode WebP: %v", err)
	}
	if config.Width > maxDimension || config.Height > maxDimension {
		t.Fatalf("thumbnail too large: %dx%d", config.Width, config.Height)
	}
}

func testItem(path, hash, mime string) domain.MediaItem {
	return domain.MediaItem{
		FileHash:            hash,
		CurrentRelativePath: path,
		MimeType:            mime,
	}
}

func TestImageThumbnailAndDiskCache(t *testing.T) {
	root := t.TempDir()
	writeTestJPEG(t, filepath.Join(root, "photos", "a.jpg"), 640, 480)
	service := New(Options{DriveRoot: root, MaxDimension: 320})
	defer service.Close()
	item := testItem(filepath.Join("photos", "a.jpg"), "abcdef123456", "image/jpeg")

	data, err := service.Get(context.Background(), item)
	if err != nil {
		t.Fatal(err)
	}
	assertWebP(t, data, 320)

	path := filepath.Join(root, ".media_thumbnails", "ab", "abcdef123456.webp")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("thumbnail not cached on disk at %s: %v", path, err)
	}

	// Removing the source proves the second call is served from the cache.
	if err := os.Remove(filepath.Join(root, "photos", "a.jpg")); err != nil {
		t.Fatal(err)
	}
	again, err := service.Get(context.Background(), item)
	if err != nil || !bytes.Equal(data, again) {
		t.Fatalf("cached read: %d bytes, err %v", len(again), err)
	}

	// A fresh service must find the same thumbnail on disk.
	reopened := New(Options{DriveRoot: root, MaxDimension: 320})
	defer reopened.Close()
	fromDisk, err := reopened.Get(context.Background(), item)
	if err != nil || !bytes.Equal(data, fromDisk) {
		t.Fatalf("disk cache read: %d bytes, err %v", len(fromDisk), err)
	}

	reopened.Invalidate(item.FileHash)
	if _, err := reopened.Get(context.Background(), item); err == nil {
		t.Fatal("expected a miss after Invalidate")
	}
}

func TestImageFallbackGIFAndOversized(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not available")
	}
	orig := maxDecodePixels
	maxDecodePixels = 100
	t.Cleanup(func() { maxDecodePixels = orig })

	root := t.TempDir()
	writeTestJPEG(t, filepath.Join(root, "big.jpg"), 512, 384)
	writeTestGIF(t, filepath.Join(root, "anim.gif"), 400, 300)

	service := New(Options{DriveRoot: root, MaxDimension: 320})
	defer service.Close()

	oversized, err := service.Get(context.Background(), testItem("big.jpg", "oversized1", "image/jpeg"))
	if err != nil {
		t.Fatalf("oversized image Get err = %v", err)
	}
	assertWebP(t, oversized, 320)

	gifThumb, err := service.Get(context.Background(), testItem("anim.gif", "gifhash1", "image/gif"))
	if err != nil {
		t.Fatalf("gif Get err = %v", err)
	}
	assertWebP(t, gifThumb, 320)
}

func TestGetPath(t *testing.T) {
	root := t.TempDir()
	writeTestJPEG(t, filepath.Join(root, "b.png"), 8, 8)
	item := testItem("b.png", "hash01", "image/jpeg")
	service := New(Options{DriveRoot: root})
	defer service.Close()
	path, err := service.GetPath(context.Background(), item)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(path, filepath.Join("ha", "hash01.webp")) {
		t.Fatalf("cache path = %q", path)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}

func TestVideoThumbnail(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not available")
	}
	root := t.TempDir()
	video := filepath.Join(root, "clip.mp4")
	command := exec.Command("ffmpeg", "-y", "-f", "lavfi",
		"-i", "testsrc=duration=2:size=160x120:rate=5",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-loglevel", "error", video)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("create test video: %v: %s", err, output)
	}

	service := New(Options{DriveRoot: root, MaxDimension: 320})
	defer service.Close()
	item := testItem("clip.mp4", "videohash", "video/mp4")
	data, err := service.Get(context.Background(), item)
	if err != nil {
		t.Fatal(err)
	}
	assertWebP(t, data, 320)

	vertical := filepath.Join(root, "vertical.mp4")
	vcmd := exec.Command("ffmpeg", "-y", "-f", "lavfi",
		"-i", "testsrc=duration=1:size=240x480:rate=5",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-loglevel", "error", vertical)
	if output, err := vcmd.CombinedOutput(); err != nil {
		t.Fatalf("create vertical test video: %v: %s", err, output)
	}
	vdata, err := service.Get(context.Background(), testItem("vertical.mp4", "verticalhash", "video/mp4"))
	if err != nil {
		t.Fatal(err)
	}
	assertWebP(t, vdata, 320)
}

func TestServiceDeduplicatesConcurrentRequests(t *testing.T) {
	root := t.TempDir()
	writeTestJPEG(t, filepath.Join(root, "c.jpg"), 640, 480)
	service := New(Options{DriveRoot: root, MaxDimension: 320})
	defer service.Close()
	item := testItem("c.jpg", "deduphash", "image/jpeg")

	const callers = 8
	results := make([][]byte, callers)
	errs := make([]error, callers)
	var wg sync.WaitGroup
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			results[idx], errs[idx] = service.Get(context.Background(), item)
		}(i)
	}
	wg.Wait()
	for i := 0; i < callers; i++ {
		if errs[i] != nil {
			t.Fatalf("caller %d err = %v", i, errs[i])
		}
		assertWebP(t, results[i], 320)
		if !bytes.Equal(results[0], results[i]) {
			t.Fatalf("caller %d got mismatched bytes", i)
		}
	}
}

func TestThrottlerGate(t *testing.T) {
	root := t.TempDir()
	writeTestJPEG(t, filepath.Join(root, "c.jpg"), 100, 100)
	service := New(Options{DriveRoot: root})
	defer service.Close()
	item := testItem("c.jpg", "gatehash", "image/jpeg")

	service.Throttler().Pause()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer cancel()
	if _, err := service.Get(ctx, item); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("paused Get error = %v, want deadline exceeded", err)
	}

	service.Throttler().Resume()
	if _, err := service.Get(context.Background(), item); err != nil {
		t.Fatalf("Get after Resume: %v", err)
	}
}

func TestThrottlerSuspendsProcesses(t *testing.T) {
	if _, err := exec.LookPath("sleep"); err != nil {
		t.Skip("sleep not available")
	}
	throttle := NewThrottler()
	command := exec.Command("sleep", "10")
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	unregister := throttle.register(command)
	defer func() {
		_ = command.Process.Kill()
		_, _ = command.Process.Wait()
		unregister()
	}()

	pid := command.Process.Pid
	throttle.Pause()
	if err := waitForState(pid, "T"); err != nil {
		t.Fatalf("process not suspended: %v (state %q)", err, processState(pid))
	}
	throttle.Resume()
	if err := waitForState(pid, ""); err != nil {
		t.Fatalf("process still suspended: %v (state %q)", err, processState(pid))
	}
}

func processState(pid int) string {
	if runtime.GOOS != "linux" {
		return ""
	}
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return ""
	}
	fields := strings.Fields(string(data))
	if len(fields) < 3 {
		return ""
	}
	return fields[2]
}

func waitForState(pid int, want string) error {
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		state := processState(pid)
		if want == "" && state != "T" && state != "" {
			return nil
		}
		if state == want {
			return nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return errors.New("timed out")
}

func TestInvalidInputs(t *testing.T) {
	root := t.TempDir()
	service := New(Options{DriveRoot: root})
	defer service.Close()

	if _, err := service.Get(context.Background(), testItem("x.jpg", "", "image/jpeg")); !errors.Is(err, ErrNoHash) {
		t.Fatalf("empty hash error = %v", err)
	}
	if _, err := service.Get(context.Background(), testItem("../../etc/passwd", "h", "image/jpeg")); err == nil {
		t.Fatal("expected path traversal to be rejected")
	}
	if _, err := service.Get(context.Background(), testItem("/etc/passwd", "h", "image/jpeg")); err == nil {
		t.Fatal("expected absolute path to be rejected")
	}
	if _, err := service.Get(context.Background(), testItem("x.txt", "h", "text/plain")); !errors.Is(err, ErrUnsupportedType) {
		t.Fatalf("unsupported type error = %v", err)
	}
}

func BenchmarkImageThumbnail(b *testing.B) {
	root := b.TempDir()
	writeTestJPEG(b, filepath.Join(root, "bench.jpg"), 1200, 800)
	service := New(Options{DriveRoot: root, MaxDimension: 320})
	defer service.Close()
	item := testItem("bench.jpg", "benchhash", "image/jpeg")
	ctx := context.Background()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		service.Invalidate(item.FileHash)
		if _, err := service.Get(ctx, item); err != nil {
			b.Fatal(err)
		}
	}
}

func TestMemoryCacheEviction(t *testing.T) {
	cache := newMemoryCache(2)
	cache.put("a", []byte("1"))
	cache.put("b", []byte("2"))
	cache.get("a") // make a most recent
	cache.put("c", []byte("3"))
	if _, ok := cache.get("b"); ok {
		t.Fatal("b should have been evicted")
	}
	if _, ok := cache.get("a"); !ok {
		t.Fatal("a should still be cached")
	}
	if cache.len() != 2 {
		t.Fatalf("cache length = %d", cache.len())
	}
}

func TestDiskCachePathHandlesEmojiAndUnsafeKeys(t *testing.T) {
	root := t.TempDir()
	cache := newDiskCache(root)

	// Safe ASCII-prefixed keys keep the existing <hash[:2]>/<hash>.webp layout.
	legacyHash := "b1bee1817c747da9f8eec7c10129671e"
	wantLegacy := filepath.Join(cache.root, "b1", legacyHash+".webp")
	if got := cache.path(legacyHash); got != wantLegacy {
		t.Fatalf("legacy path = %q, want %q", got, wantLegacy)
	}

	// Emoji-prefixed, traversal, forbidden-char, invalid UTF-8, and long keys
	// must resolve to valid UTF-8 paths strictly inside cache.root and round-trip.
	keys := []string{
		"🔥 I got y’all - gracemaryelee [REDDIT.TUBE].mp4_2275251_1780000000000",
		"../escape",
		"a/b/c",
		"bad:name*?",
		"trailing.",
		"trailing ",
		"",
		string([]byte{0xff, 0xfe, 'a', 'b'}),
		strings.Repeat("x", 240),
	}
	for _, key := range keys {
		p := cache.path(key)
		if !utf8.ValidString(p) {
			t.Fatalf("path for %q is invalid UTF-8: %x", key, p)
		}
		dir := filepath.Base(filepath.Dir(p))
		if !utf8.ValidString(dir) || dir == "." || dir == ".." {
			t.Fatalf("invalid cache subdir %q for key %q", dir, key)
		}
		rel, err := filepath.Rel(root, p)
		if err != nil || strings.HasPrefix(rel, "..") {
			t.Fatalf("path %q escaped cache root %q (err=%v)", p, root, err)
		}
		payload := []byte("webp-bytes-" + dir)
		if err := cache.put(key, payload); err != nil {
			t.Fatalf("put(%q) failed: %v", key, err)
		}
		got, ok := cache.get(key)
		if !ok || !bytes.Equal(got, payload) {
			t.Fatalf("get(%q) = (%q, %v), want %q", key, got, ok, payload)
		}
	}
}
