// Package mediacard renders the shared media tile used by the library grid and
// the dashboard's recent-media strip, so both stay visually identical.
package mediacard

import (
	"strings"
	"time"

	mui "github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/display"
	lobemotion "github.com/lobehub/lobe-mygo/pkg/motion"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"
)

var (
	// CardTransition animates border, background, and shadow changes on card hover/selection.
	CardTransition = mui.ElementTransition{
		Duration: 150 * time.Millisecond,
		Ease:     lobemotion.EaseOut,
		Colors:   true,
		Shadows:  true,
	}

	previewEnterTransition = mui.ElementTransition{
		Duration: 180 * time.Millisecond,
		Ease:     lobemotion.EaseOut,
		Enter:    &mui.Motion{},
	}
)

// Fixed tile metrics from the design system: 168x188 cells with a 148x110
// preview, 10px padding and an 8px internal gap.
const (
	CardWidth     float32 = 168
	CardHeight    float32 = 188
	PreviewWidth  float32 = 148
	PreviewHeight float32 = 110
)

// Reveal choreographs a staggered entrance for a batch of cards: each card
// waits Delay(index) from Start, then rises 8 DIP while fading in. Share one
// Reveal across the batch; nil means cards render without entrance motion.
type Reveal struct {
	Start    time.Time
	Per      time.Duration // added delay per card index
	Max      time.Duration // cap on the per-card slot delay
	Duration time.Duration // length of one card's rise and fade
}

// NewReveal starts a reveal choreography now.
func NewReveal(now time.Time, per, max, duration time.Duration) *Reveal {
	return &Reveal{Start: now, Per: per, Max: max, Duration: duration}
}

// Delay is the wait still owed to a card at index when it first builds: the
// card's slot minus the time already spent since Start.
func (r *Reveal) Delay(index int) time.Duration {
	slot := min(r.Per*time.Duration(index), r.Max)
	if elapsed := time.Since(r.Start); elapsed >= slot {
		return 0
	} else {
		return slot - elapsed
	}
}

// Active reports whether the choreography is still worth posing. After it
// returns false, cards render plainly and scrolled-in cards never re-animate.
func (r *Reveal) Active() bool {
	return time.Since(r.Start) < r.Max+r.Duration+150*time.Millisecond
}

// Props describes one media tile.
type Props struct {
	// Width fixes the tile width; zero lets the parent decide (grid cells).
	Width float32
	// Label is the accessible label used by testers and the a11y tree.
	Label string
	// Name is the file name shown under the preview.
	Name string
	// SizeLabel is the human-readable file size.
	SizeLabel string
	// DurationLabel is set for videos and rendered as a badge.
	DurationLabel string
	// FormatLabel, when set, renders a small Signal Blue format tag.
	FormatLabel string
	// Bitmap is the decoded preview; a skeleton shows while it is nil.
	Bitmap *mui.Bitmap
	// Selected draws the multi-select highlight.
	Selected bool
	// Pressed forces the pressed micro-motion when an ancestor handles pointer capture.
	Pressed bool
	// Handle optionally binds the card element for bounds/hit inspection.
	Handle *mui.Handle
	// Items is the context menu; empty disables the menu.
	Items []overlay.MenuItem
	// OnClick receives the click modifiers (Cmd/Shift) for select semantics.
	OnClick func(mods mui.Modifiers)
	// OnContext receives the chosen context menu key.
	OnContext func(key string)
	// Reveal, when set, plays the card's staggered entrance; RevealIndex is
	// the card's slot in that choreography.
	Reveal      *Reveal
	RevealIndex int
}

// revealState is what a revealing card keeps between frames: whether it has
// entered, and its frozen slot delay, so later rebuilds (thumbnail loads) do
// not restart or re-delay a mid-flight entrance.
type revealState struct {
	entered    bool
	interacted bool
	delay      time.Duration
}

// CardMotionProps configures shared hover, press, selection, and staggered reveal
// behavior on card containers.
type CardMotionProps struct {
	Interactive   bool
	Selected      bool
	PressFeedback bool
	ForcePressed  bool
	Reveal        *Reveal
	RevealIndex   int
}

// Render draws a media tile. Callers set c.Key before calling when they need a
// stable identity.
func Render(c *mui.Context, p Props) {
	tk := lobetheme.TokensOf(c)
	card := mui.Column(c).Gap(8).Padding(10).Radius(tk.BorderRadius).AlignSelf(mui.Stretch)
	if p.Handle != nil {
		card.Bind(p.Handle)
	}
	if p.Width > 0 {
		card.Width(p.Width)
	} else {
		card.FillWidth()
	}
	if p.Label != "" {
		card.Label(p.Label)
	}
	card.Children(func() {
		previewBox := mui.Box(c).Height(PreviewHeight).
			Radius(tk.BorderRadiusSM).Background(tk.FillQuaternary).Clip()
		if p.Width > 0 {
			previewBox.Width(PreviewWidth)
		} else {
			previewBox.FillWidth()
		}
		previewBox.Children(func() {
			if p.Bitmap != nil {
				img := mui.Image(c.Key("preview"), p.Bitmap).Height(PreviewHeight).
					Fit(mui.Cover).Radius(tk.BorderRadiusSM).Transition(previewEnterTransition)
				if p.Width > 0 {
					img.Width(PreviewWidth)
				} else {
					img.FillWidth()
				}
			} else {
				skelW := float32(0)
				if p.Width > 0 {
					skelW = PreviewWidth
				}
				display.Skeleton(c.Key("skel"), display.SkeletonProps{
					Width: skelW, Height: PreviewHeight, Animation: display.SkeletonStatic,
				})
			}
		})
		mui.Text(c, p.Name).FontSize(12).FontWeight(500).TextColor(tk.Text).SingleLine()
		mui.Row(c).Gap(6).AlignItems(mui.Center).Children(func() {
			if p.FormatLabel != "" {
				display.Tag(c, strings.ToUpper(p.FormatLabel), display.TagProps{
					Size: lobetheme.Small, Color: display.TagBlue,
				})
			}
			if p.SizeLabel != "" {
				mui.Text(c, p.SizeLabel).FontSize(11).TextColor(tk.TextTertiary).SingleLine()
			}
			if p.DurationLabel != "" {
				mui.Box(c).Grow(1)
				display.Tag(c, p.DurationLabel, display.TagProps{
					Size: lobetheme.Small, Color: display.TagGeekblue,
				})
			}
		})
	})
	if p.OnClick != nil {
		card.OnClick(func() { p.OnClick(card.ClickModifiers()) })
	}
	if len(p.Items) > 0 && p.OnContext != nil {
		if key := overlay.ContextMenu(c, card, overlay.DropdownMenuProps{Items: p.Items}); key != "" {
			p.OnContext(key)
		}
	}
	ApplyCardMotion(c, card, CardMotionProps{
		Interactive:   p.OnClick != nil,
		Selected:      p.Selected,
		PressFeedback: p.OnClick != nil,
		ForcePressed:  p.Pressed,
		Reveal:        p.Reveal,
		RevealIndex:   p.RevealIndex,
	})
}

// ApplyCardMotion applies consistent surface styling, hover/selection color and
// shadow transitions, subtle lift/press micro-motion, and staggered reveal to a card.
func ApplyCardMotion(c *mui.Context, card mui.Element, opts CardMotionProps) {
	tk := lobetheme.TokensOf(c)
	card.Transition(CardTransition)

	hovered := opts.Interactive && card.Hovered()
	pressed := opts.Interactive && opts.PressFeedback && (card.Pressed() || opts.ForcePressed)
	if opts.Interactive {
		card.Cursor(mui.CursorPointer)
	}

	switch {
	case opts.Selected:
		card.Background(tk.FillSecondary).Border(1, tk.Primary)
		if hovered {
			applyHoverShadow(card, tk)
		}
	case hovered:
		card.Background(tk.BgElevated).Border(1, tk.Border)
		applyHoverShadow(card, tk)
	default:
		card.Background(tk.BgContainer).Border(1, tk.BorderSecondary)
	}

	pose, anim, ok := cardPose(c, card, opts, hovered, pressed)
	if ok {
		card.AnimatePose(pose, anim)
	}
}

func applyHoverShadow(card mui.Element, tk *lobetheme.Tokens) {
	alpha := float32(0.06)
	if tk.Dark {
		alpha = 0.24
	}
	card.Shadow(0, 4, 12, 0, mui.RGBA(0, 0, 0, alpha))
}

func cardPose(c *mui.Context, card mui.Element, opts CardMotionProps, hovered, pressed bool) (mui.Pose, mui.Animation, bool) {
	r := opts.Reveal
	if r != nil && r.Active() {
		st := mui.Local(card, "painless.reveal", func() revealState { return revealState{} })
		if !st.entered {
			st.entered = true
			st.delay = r.Delay(opts.RevealIndex)
			c.Invalidate()
			return mui.Pose{Y: 8, Fade: 1}, mui.Animation{Duration: r.Duration, Delay: st.delay}, true
		}
		if hovered || pressed {
			st.interacted = true
		} else if !st.interacted {
			return mui.Pose{}, mui.Animation{Duration: r.Duration, Delay: st.delay}, true
		}
	}

	if pressed {
		return mui.Pose{Scale: 0.985}, mui.Animation{Duration: 100 * time.Millisecond, Ease: lobemotion.EaseOut}, true
	}
	if hovered {
		return mui.Pose{Y: -2}, mui.Animation{Duration: 150 * time.Millisecond, Ease: lobemotion.EaseOut}, true
	}
	if opts.Interactive {
		return mui.Pose{}, mui.Animation{Duration: 150 * time.Millisecond, Ease: lobemotion.EaseOut}, true
	}
	return mui.Pose{}, mui.Animation{}, false
}

// ApplyReveal plays a staggered entrance on any element: the first build shows
// it at the hidden pose and asks for another frame, the next animates it to
// rest after its slot delay. Cards in a batch share one Reveal and pass their
// index; a nil reveal renders without motion.
func ApplyReveal(c *mui.Context, e mui.Element, r *Reveal, index int) {
	if r == nil || !r.Active() {
		return
	}
	st := mui.Local(e, "painless.reveal", func() revealState { return revealState{} })
	pose := mui.Pose{}
	if !st.entered {
		st.entered = true
		st.delay = r.Delay(index)
		pose = mui.Pose{Y: 8, Fade: 1}
		c.Invalidate()
	}
	e.AnimatePose(pose, mui.Animation{Duration: r.Duration, Delay: st.delay})
}

// ApplyMountFade plays a subtle one-shot entrance fade and vertical slide when
// an element mounts, using AnimatePose so it works even on newly created parents
// and respects ReduceMotion.
func ApplyMountFade(c *mui.Context, e mui.Element, offsetY float32, duration time.Duration) {
	st := mui.Local(e, "painless.mountFade", func() bool { return false })
	pose := mui.Pose{}
	if !*st {
		*st = true
		pose = mui.Pose{Y: offsetY, Fade: 1}
		c.Invalidate()
	}
	e.AnimatePose(pose, mui.Animation{Duration: duration, Ease: lobemotion.EaseOut})
}

// SkeletonTile renders one card-shaped placeholder with the shared tile's
// chrome and metrics: a sweeping preview block plus name and meta rows. Grids
// show these while their pages load, so the skeleton matches the real card
// exactly and the grid does not shift when content arrives.
func SkeletonTile(c *mui.Context) {
	tk := lobetheme.TokensOf(c)
	mui.Column(c).Gap(8).Padding(10).Radius(tk.BorderRadius).
		Width(CardWidth).AlignSelf(mui.Stretch).
		Background(tk.BgContainer).Border(1, tk.BorderSecondary).
		Children(func() {
			display.Skeleton(c, display.SkeletonProps{
				Width: PreviewWidth, Height: PreviewHeight,
				Animation: display.SkeletonSweep,
			})
			display.Skeleton(c, display.SkeletonProps{Width: 96, Height: 12})
			display.Skeleton(c, display.SkeletonProps{Width: 60, Height: 11})
		})
}
