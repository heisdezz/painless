package shell

import (
	"fmt"
	"time"

	mui "github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/layout"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	lobemotion "github.com/lobehub/lobe-mygo/pkg/motion"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"painless/internal/format"
	"painless/internal/state"
	uitheme "painless/internal/ui/theme"
)

var (
	navRowTransition = mui.ElementTransition{
		Duration: 150 * time.Millisecond,
		Ease:     lobemotion.EaseOut,
		Colors:   true,
	}
	navIndicatorTransition = mui.ElementTransition{
		Duration:     180 * time.Millisecond,
		Ease:         lobemotion.SoftEase,
		ExitDuration: 100 * time.Millisecond,
		ExitEase:     lobemotion.ExitEase,
		Enter:        &mui.Motion{Opacity: 0, Scale: 0.4},
		Exit:         &mui.Motion{Opacity: 0, Scale: 0.4},
	}
	storageFadeTransition = mui.ElementTransition{
		Duration: 180 * time.Millisecond,
		Ease:     lobemotion.SoftEase,
		Enter:    &mui.Motion{Opacity: 0, Y: 4},
	}
)

type navItem struct {
	screen state.Screen
	label  string
	icon   func() *mui.SVG
}

// navigationItems returns the sidebar entries in navigation order.
func navigationItems() []navItem {
	return []navItem{
		{state.ScreenDashboard, "Home", lucide.House},
		{state.ScreenCatalog, "Library", lucide.FolderHeart},
		{state.ScreenAlbums, "Albums", lucide.Images},
		{state.ScreenDiscover, "Discover", lucide.ScanSearch},
		{state.ScreenSettings, "Settings", lucide.Settings},
		{state.ScreenLogs, "Logs", lucide.ScrollText},
	}
}

func (s *Shell) sidebar(c *mui.Context, tk *lobetheme.Tokens) {
	layout.DraggableSideNav(c, &s.navWidth, &s.navExpanded, layout.DraggableSideNavProps{
		MinWidth:                58,
		MaxWidth:                320,
		HighlightHandle:         true,
		ShowHandleWhenCollapsed: true,
		Background:              tk.BgLayout,
		Footer:                  func(nav layout.SideNavState) { s.storageGauge(c, tk, nav) },
	}, func(nav layout.SideNavState) {
		collapse := clamp01(nav.Collapse)
		mui.Column(c).Padding(12, lerp(12, 0, collapse)).Gap(6).Children(func() {
			active := string(s.store.State.Screen())
			for _, item := range navigationItems() {
				if s.navRow(c, tk, item, active == string(item.screen), nav) {
					s.store.Navigate(item.screen)
				}
			}
		})
	})
}

// navRow is a single-line navigation item that smoothly transitions colors on
// hover/press and highlights the active route with a subtle accent pill. When
// collapsed, the row narrows to a centered icon pill with a tooltip.
func (s *Shell) navRow(c *mui.Context, tk *lobetheme.Tokens, item navItem, active bool, nav layout.SideNavState) bool {
	collapse := clamp01(nav.Collapse)
	rail := nav.RailWidth
	if rail <= 0 {
		rail = 57
	}
	const rowHeight float32 = 36
	sideMargin := lerp(0, (rail-rowHeight)/2, collapse)
	row := mui.ButtonBase(c).Key(item.screen).Label(item.label).Row().Height(rowHeight).
		AlignItems(mui.Center).Justify(mui.Start).Gap(lerp(10, 0, collapse)).
		Radius(tk.BorderRadiusSM).FontSize(tk.FontSizeSM).
		Padding(0, lerp(14, (rowHeight-2-18)/2, collapse)).
		Margin(0, sideMargin).Cursor(mui.CursorPointer).Transition(navRowTransition)

	bg, border := mui.Color{}, mui.Color{}
	glyph, ink := tk.TextTertiary, tk.TextSecondary
	switch {
	case active:
		bg, border = tk.FillSecondary, tk.BorderSecondary
		glyph, ink = tk.Text, tk.Text
	case row.Pressed():
		bg = tk.Fill
		glyph, ink = tk.Text, tk.Text
	case row.Hovered():
		bg = tk.FillTertiary
		glyph, ink = tk.TextLabel, tk.Text
	}
	row.Background(bg).Border(1, border).TextColor(ink)
	if !nav.Expanded {
		overlay.Tooltip(c, row, item.label, overlay.TooltipProps{Placement: overlay.Right})
	}

	row.Children(func() {
		if active && nav.Expanded {
			mui.Box(c).Key("active-pill").Absolute().Left(4).Top(9).Width(3).Height(16).
				Radius(1.5).Background(tk.Primary).IgnoreInput(true).Transition(navIndicatorTransition)
		}
		mui.Row(c).Size(18, 18).Shrink(0).Center().TextColor(glyph).Children(func() {
			mui.Icon(c, item.icon()).FontSize(16)
		})
		if nav.Expanded {
			label := mui.Text(c, item.label).FontSize(tk.FontSizeSM).SingleLine().
				Opacity(1 - collapse)
			if active {
				label.FontWeight(600)
			}
		}
	})
	return row.Clicked()
}

// storageGauge shows the active drive's usage as a quiet, semantic gauge.
func (s *Shell) storageGauge(c *mui.Context, tk *lobetheme.Tokens, nav layout.SideNavState) {
	drive, ok := s.store.State.ActiveDrive()
	collapse := clamp01(nav.Collapse)
	mui.Column(c).Key("storage-gauge").Shrink(0).Padding(10, lerp(12, 8, collapse), 12).Gap(6).Children(func() {
		mui.Box(c).Height(1).FillWidth().Background(tk.BorderSecondary).Margin(0, 0, 4)
		if !nav.Expanded {
			if !ok {
				slot := mui.Row(c).FillWidth().Center().Padding(4, 0).TextColor(tk.TextTertiary).Children(func() {
					mui.Icon(c, lucide.HardDrive()).FontSize(16)
				})
				overlay.Tooltip(c, slot, "No drive connected", overlay.TooltipProps{Placement: overlay.Right})
				return
			}
			gauge := mui.Column(c).FillWidth().Gap(4).Padding(2, 4).Children(func() {
				mui.Row(c).FillWidth().Center().TextColor(uitheme.UsageColor(drive.UsedPercentage, tk)).Children(func() {
					mui.Icon(c, lucide.HardDrive()).FontSize(15)
				})
				feedback.Progress(c, float32(drive.UsedPercentage), feedback.ProgressProps{
					Size:  lobetheme.Middle,
					Color: uitheme.UsageColor(drive.UsedPercentage, tk),
				})
			})
			overlay.Tooltip(c, gauge, fmt.Sprintf("%s · %s free of %s",
				drive.Name, format.Bytes(drive.FreeBytes), format.Bytes(drive.TotalBytes)),
				overlay.TooltipProps{Placement: overlay.Right})
			return
		}
		mui.Text(c, "STORAGE").FontSize(tk.FontSizeSM - 2).FontWeight(700).
			LetterSpacing(0.9).TextColor(tk.TextTertiary).Opacity(1 - collapse)
		if !ok {
			mui.Text(c, "No drive connected").FontSize(tk.FontSizeSM - 1).
				TextColor(tk.TextTertiary).SingleLine().Opacity(1 - collapse)
			return
		}
		mui.Column(c).Key("storage-active-" + drive.ID).FillWidth().Gap(4).
			Transition(storageFadeTransition).Opacity(1 - collapse).Children(func() {
			feedback.Progress(c, float32(drive.UsedPercentage), feedback.ProgressProps{
				Size:     lobetheme.Middle,
				Color:    uitheme.UsageColor(drive.UsedPercentage, tk),
				Label:    drive.Name,
				ShowInfo: true,
			})
			mui.Text(c, fmt.Sprintf("%s free of %s",
				format.Bytes(drive.FreeBytes), format.Bytes(drive.TotalBytes))).
				FontSize(tk.FontSizeSM - 1).TextColor(tk.TextTertiary).SingleLine()
		})
	})
}

func clamp01(value float32) float32 {
	if value < 0 {
		return 0
	}
	if value > 1 {
		return 1
	}
	return value
}

func lerp(from, to, t float32) float32 {
	return from + (to-from)*t
}
