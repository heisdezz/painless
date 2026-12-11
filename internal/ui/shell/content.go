package shell

import (
	"time"

	mui "github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	lobemotion "github.com/lobehub/lobe-mygo/pkg/motion"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"painless/internal/state"
)

var (
	// screenTransition gives workspace screens a crisp fade and subtle rise
	// on mount without leaving an Exit ghost behind, so navigating away
	// unmounts screens (including the Viewer's video stage) immediately.
	screenTransition = mui.ElementTransition{
		Duration: 180 * time.Millisecond,
		Ease:     lobemotion.SoftEase,
		Enter:    &mui.Motion{Opacity: 0, Y: 6},
	}

	// viewerTransition fades the theater stage cleanly without vertical shift
	// and without an Exit copy, preserving immediate playback teardown.
	viewerTransition = mui.ElementTransition{
		Duration: 160 * time.Millisecond,
		Ease:     lobemotion.SoftEase,
		Enter:    &mui.Motion{Opacity: 0},
	}
)

type screenInfo struct {
	title       string
	description string
	emptyTitle  string
	icon        func() *mui.SVG
}

func screenInfos() map[state.Screen]screenInfo {
	return map[state.Screen]screenInfo{
		state.ScreenDashboard: {
			"Dashboard",
			"Overview of the active drive and recently added media.",
			"No drive selected",
			lucide.House,
		},
		state.ScreenCatalog: {
			"Media library",
			"Browse everything indexed on the active drive.",
			"No media indexed yet",
			lucide.FolderHeart,
		},
		state.ScreenAlbums: {
			"Albums",
			"Group media into albums and keep them organized on disk.",
			"No albums yet",
			lucide.Images,
		},
		state.ScreenDiscover: {
			"Discover & scan",
			"Scan a drive and review the staged changes before applying them.",
			"Nothing staged",
			lucide.ScanSearch,
		},
		state.ScreenSettings: {
			"Settings",
			"Backups, mobile pairing and application preferences.",
			"Nothing to configure",
			lucide.Settings,
		},
		state.ScreenLogs: {
			"System logs",
			"Diagnostics from the scanner, staging engine and services.",
			"No log entries",
			lucide.ScrollText,
		},
		state.ScreenViewer: {
			"Viewer",
			"Inspect a photo or play a video from the library.",
			"Nothing open",
			lucide.Image,
		},
	}
}

// content hosts the active screen or a fallback empty state when a screen is unavailable.
func (s *Shell) content(c *mui.Context, tk *lobetheme.Tokens) {
	screen := s.store.State.Screen()
	if !screen.Valid() {
		screen = state.ScreenDashboard
	}
	info := screenInfos()[screen]
	tr := screenTransition
	if screen == state.ScreenViewer && s.viewer != nil {
		tr = viewerTransition
	}

	host := mui.Column(c).Key("shell-content-host").Grow(1).Basis(0).MinWidth(0).
		AlignItems(mui.Stretch).Clip()
	host.Children(func() {
		// Key every screen container so switches always trigger a clean mount
		// transition and leaving ScreenViewer unmounts its stage immediately.
		mui.Column(c).Key("screen-" + string(screen)).Grow(1).Basis(0).MinHeight(0).
			AlignItems(mui.Stretch).Transition(tr).Children(func() {
			if screen != state.ScreenAlbums && screen != state.ScreenDashboard && screen != state.ScreenViewer {
				mui.Column(c).Shrink(0).Padding(24, 28, 12).Gap(4).Children(func() {
					mui.Text(c, info.title).FontSize(22).FontWeight(600).TextColor(tk.Text)
					mui.Text(c, info.description).FontSize(13).TextColor(tk.TextSecondary)
				})
			}
			// These screens paint their own headers (or none), so they take the
			// whole content area without the generic screen heading.
			switch screen {
			case state.ScreenAlbums:
				if s.albums != nil {
					mui.Column(c).Grow(1).Basis(0).MinHeight(0).Children(func() { s.albums.View(c) })
					return
				}
			case state.ScreenDashboard:
				if s.dashboard != nil {
					mui.Column(c).Grow(1).Basis(0).MinHeight(0).Children(func() { s.dashboard.View(c) })
					return
				}
			case state.ScreenViewer:
				if s.viewer != nil {
					mui.Column(c).Key("screen-viewer-stage").Grow(1).Basis(0).MinHeight(0).Children(func() { s.viewer.View(c) })
					return
				}
			case state.ScreenCatalog:
				if s.catalog != nil {
					mui.Column(c).Grow(1).Basis(0).MinHeight(0).Children(func() { s.catalog.View(c) })
					return
				}
			case state.ScreenDiscover:
				if s.discover != nil {
					mui.Column(c).Grow(1).Basis(0).MinHeight(0).Children(func() { s.discover.View(c) })
					return
				}
			case state.ScreenSettings:
				if s.settings != nil {
					mui.Column(c).Grow(1).Basis(0).MinHeight(0).Children(func() { s.settings.View(c) })
					return
				}
			case state.ScreenLogs:
				if s.settings != nil {
					s.settings.ShowLogsTab()
					mui.Column(c).Grow(1).Basis(0).MinHeight(0).Children(func() { s.settings.View(c) })
					return
				}
			}
			mui.Scroll(c).Grow(1).Basis(0).Children(func() {
				mui.Column(c).Fill().Center().Padding(24).Children(func() {
					display.Empty(c, display.EmptyProps{
						Icon:        info.icon(),
						Title:       info.emptyTitle,
						Description: "Nothing to display.",
					})
				})
			})
		})
	})
}
