package shell

import (
	"time"

	mui "github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	lobemotion "github.com/lobehub/lobe-mygo/pkg/motion"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	uitheme "painless/internal/ui/theme"
)

var (
	topBarTransition = mui.ElementTransition{
		Duration: 180 * time.Millisecond,
		Ease:     lobemotion.SoftEase,
		Colors:   true,
	}
	driveTransition = mui.ElementTransition{
		Duration: 160 * time.Millisecond,
		Ease:     lobemotion.SoftEase,
		Enter:    &mui.Motion{Opacity: 0},
	}
)

func (s *Shell) topBar(c *mui.Context, tk *lobetheme.Tokens) {
	// The window hides its title bar and its window buttons, so this row is
	// the title bar: it drags the window, a double click on it zooms, and
	// the controls sit at its right end. c.TitleBar() is zero then; its
	// insets are kept so a platform that still reports a system band
	// leaves the view clear of it.
	bar := c.TitleBar()
	row := mui.Row(c).Height(max(titleBarHeight, bar.Height)).Shrink(0).
		Padding(0, bar.Right+16, 0, bar.Left+16).Gap(10).AlignItems(mui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(tk.BorderSecondary).
		Transition(topBarTransition).DragWindow()
	if !c.Vibrancy() {
		row.Background(tk.BgLayout)
	}
	row.Children(func() {
		mui.Row(c).Gap(8).AlignItems(mui.Center).Children(func() {
			mui.Icon(c, lucide.HardDrive()).FontSize(18).TextColor(tk.Primary)
			mui.Text(c, "painless").FontSize(16).FontWeight(600).TextColor(tk.Text)
		})
		mui.Box(c).Grow(1)
		mui.Text(c, "Active drive").FontSize(12).TextColor(tk.TextSecondary)
		s.driveSelect(c, tk)
		refresh := action.ActionIcon(c, lucide.RefreshCw(), action.ActionIconProps{
			Size:  lobetheme.Small,
			Title: "Refresh drives",
		})
		if refresh.Clicked() && s.refresh != nil {
			s.refresh()
		}
		if s.win != nil {
			mui.Box(c).Width(1).Height(16).Background(tk.BorderSecondary).Margin(0, 2)
			s.windowControls(c)
		}
	})
}

// windowControls draws the minimize, maximize and close buttons the view
// takes over from the system, as bare quiet icons: instrument-panel
// restraint, no boxed chrome. The maximize button is marked so Windows 11
// shows its snap layouts over it as it would over its own.
func (s *Shell) windowControls(c *mui.Context) {
	if s.win == nil {
		return
	}
	mui.Row(c).Gap(4).AlignItems(mui.Center).Children(func() {
		if action.ActionIcon(c, lucide.Minus(), action.ActionIconProps{
			Size:  lobetheme.Small,
			Title: "Minimize",
		}).Clicked() {
			s.win.Minimize()
		}

		icon, title := lucide.Square(), "Maximize"
		if s.maximized {
			icon, title = lucide.Copy(), "Restore"
		}
		maximize := action.ActionIcon(c, icon, action.ActionIconProps{
			Size:  lobetheme.Small,
			Title: title,
		}).MaximizeButton()
		if maximize.Clicked() {
			s.win.ToggleMaximize()
		}

		if action.ActionIcon(c, lucide.X(), action.ActionIconProps{
			Size:  lobetheme.Small,
			Title: "Close",
		}).Clicked() {
			s.win.Close()
		}
	})
}

// driveSelect binds to a local copy of the active drive ID. Lobe's Select
// writes the user's choice back into it during construction, so the change
// can be committed to the store in the same build pass.
func (s *Shell) driveSelect(c *mui.Context, tk *lobetheme.Tokens) {
	drives := s.store.State.Drives()
	if len(drives) == 0 {
		mui.Row(c).Key("drive-empty").Height(24).Padding(0, 10).Gap(6).AlignItems(mui.Center).
			Radius(tk.BorderRadiusSM).Background(tk.FillTertiary).Border(1, tk.BorderSecondary).
			Transition(driveTransition).Children(func() {
			mui.Box(c).Size(6, 6).Radius(3).Background(tk.TextQuaternary)
			mui.Text(c, "No drive connected").FontSize(12).TextColor(tk.TextSecondary).SingleLine()
		})
		return
	}

	options := make([]field.SelectOption, 0, len(drives))
	for _, drive := range drives {
		options = append(options, field.SelectOption{
			Value:    drive.ID,
			Label:    drive.Name,
			Icon:     lucide.HardDrive(),
			Disabled: drive.IsSystemBoot(),
		})
	}
	selected := s.store.State.ActiveDriveID()
	mui.Row(c).Key("drive-picker").AlignItems(mui.Center).Gap(6).
		Transition(driveTransition).Children(func() {
		if drive, ok := s.store.State.ActiveDrive(); ok {
			dotColor := tk.Success
			if drive.UsedPercentage >= 85 {
				dotColor = uitheme.UsageColor(drive.UsedPercentage, tk)
			}
			mui.Box(c).Size(6, 6).Radius(3).Background(dotColor)
		}
		field.Select(c, &selected, field.SelectProps{
			Options:     options,
			Placeholder: "Choose a drive",
			Size:        lobetheme.Small,
		}).MinWidth(160)
	})
	if selected != s.store.State.ActiveDriveID() {
		s.store.SetActiveDrive(selected)
	}
}
