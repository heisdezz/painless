package mediacard

import (
	"image"
	"image/color"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"
)

func testBitmap() *mui.Bitmap {
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 15), G: uint8(y * 15), B: 220, A: 255})
		}
	}
	return mui.NewBitmap(img)
}

func TestCardRevealAndHoverMotionSettle(t *testing.T) {
	reveal := NewReveal(time.Now(), 20*time.Millisecond, 100*time.Millisecond, 200*time.Millisecond)
	var clicked int
	selected := false

	tt := mui.NewTester(func(c *mui.Context) {
		lobetheme.Apply(c)
		mui.Column(c).Fill().Padding(24).Children(func() {
			Render(c.Key("card-1"), Props{
				Width:         CardWidth,
				Label:         "card photo.jpg",
				Name:          "photo.jpg",
				SizeLabel:     "2.4 MB",
				FormatLabel:   "jpeg",
				DurationLabel: "0:12",
				Bitmap:        testBitmap(),
				Selected:      selected,
				OnClick:       func(mui.Modifiers) { clicked++ },
				Reveal:        reveal,
				RevealIndex:   1,
			})
		})
	}, 400, 300)

	// Reveal schedules animation frames and settles after advancing past delay+duration.
	if !tt.FramePending() {
		t.Fatal("expected active reveal to schedule animation frames")
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("expected reveal animation to settle after advancing")
	}

	rect, ok := tt.Find("card photo.jpg")
	if !ok {
		t.Fatal("missing card bounds")
	}

	// Hovering triggers hover micro-motion and color/shadow transition, then settles.
	tt.Move(rect.X+rect.W/2, rect.Y+rect.H/2)
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("expected hover animation to settle")
	}

	// Clicking invokes OnClick and selection transition settles cleanly.
	tt.ClickAt(rect.X+rect.W/2, rect.Y+rect.H/2)
	selected = true
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if clicked != 1 {
		t.Fatalf("clicked = %d, want 1", clicked)
	}
	if tt.FramePending() {
		t.Fatal("expected selection transition to settle")
	}

	// Un-hovering while Reveal is still wall-clock active uses the 150ms hover-out,
	// not the reveal's stagger delay/duration.
	tt.Move(5, 5)
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("expected un-hover animation to settle within 200ms even while reveal is active")
	}
}

func TestCardPreviewFadeWhenBitmapArrives(t *testing.T) {
	var bmp *mui.Bitmap
	tt := mui.NewTester(func(c *mui.Context) {
		lobetheme.Apply(c)
		mui.Column(c).Fill().Padding(24).Children(func() {
			Render(c.Key("card-bmp"), Props{
				Width:  CardWidth,
				Label:  "card lazy.jpg",
				Name:   "lazy.jpg",
				Bitmap: bmp,
			})
		})
	}, 400, 300)

	if !tt.HasText("lazy.jpg") {
		t.Fatal("expected card title before bitmap arrives")
	}

	bmp = testBitmap()
	tt.Frame()
	if !tt.FramePending() {
		t.Fatal("expected preview fade-in when bitmap replaces skeleton")
	}
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("expected preview fade-in to settle")
	}
}

func TestMountFadeRespectsReduceMotion(t *testing.T) {
	tt := mui.NewTesterWith(func(c *mui.Context) {
		lobetheme.Apply(c)
		box := mui.Column(c.Key("panel")).Fill().Padding(20)
		box.Children(func() {
			mui.Text(c, "Content")
		})
		ApplyMountFade(c, box, 8, 180*time.Millisecond)
	}, 300, 200, mui.TesterOptions{
		Preferences: mui.Preferences{ReduceMotion: true},
	})

	// Fade still animates non-motion opacity and settles after duration.
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("expected mount fade to settle under ReduceMotion")
	}
}
