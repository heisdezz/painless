package dashboard

import (
	"fmt"
	"strings"
	"time"

	mui "github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"painless/internal/domain"
	"painless/internal/format"
	"painless/internal/ui/components/mediacard"
)

func (s *Screen) driveHeader(c *mui.Context, tk *lobetheme.Tokens, drive *domain.DriveInfo) {
	s.mu.RLock()
	stats := s.stats
	s.mu.RUnlock()

	header := mui.Row(c.Key("dashboard-drive-header")).Padding(20, 24).Radius(14).Background(tk.BgContainer).
		Border(1, tk.BorderSecondary).AlignItems(mui.Center).Gap(18)
	header.Children(func() {
		// 1. Green Drive Squircle Icon
		mui.Column(c).Width(48).Height(48).Radius(14).Shrink(0).
			Background(tk.Success).Center().Children(func() {
			if drive.Type == "external" || drive.Type == "removable" {
				mui.Icon(c, lucide.Usb()).FontSize(24).TextColor(tk.White)
			} else {
				mui.Icon(c, lucide.HardDrive()).FontSize(24).TextColor(tk.White)
			}
		})

		// 2. Drive Identity & Album Path
		mui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(4).Children(func() {
			driveName := drive.Name
			if driveName == "" {
				driveName = "External Media Volume"
			}
			mui.Row(c).AlignItems(mui.Center).Gap(8).Children(func() {
				mui.Text(c, driveName).FontSize(18).FontWeight(800).TextColor(tk.Text).SingleLine().Shrink(1).MinWidth(0)
				display.Tag(c, "Connected", display.TagProps{
					Size:    lobetheme.Small,
					Color:   display.TagSuccess,
					Variant: display.TagFilled,
				}).Shrink(0)
			})

			subtitle := fmt.Sprintf("%s · %s TOTAL", strings.ToUpper(drive.Path), format.BytesWhole(drive.TotalBytes))
			mui.Text(c, subtitle).FontSize(11).FontWeight(700).
				TextColor(tk.TextTertiary).LetterSpacing(0.5).SingleLine()

			albumLoc := stats.AlbumLocation
			if albumLoc == "" {
				albumLoc = fmt.Sprintf("%s/media/albums", drive.Path)
			}
			mui.Row(c).AlignItems(mui.Center).Gap(6).Children(func() {
				mui.Text(c, "Album folder:").FontSize(12).TextColor(tk.TextSecondary).Shrink(0)
				mui.Text(c, albumLoc).FontSize(12).TextColor(tk.Text).SingleLine().MinWidth(0)
			})
		})

		// 3. Right Action Controls
		mui.Row(c).AlignItems(mui.Center).Gap(8).Shrink(0).Children(func() {
			// Scan Volume button
			action.Button(c, "Scan Volume", action.ButtonProps{
				Variant: action.Default,
				Size:    lobetheme.Middle,
			}).OnClick(func() {
				s.actions.NavigateToDiscover()
			})

			// Refresh action
			action.ActionIcon(c, lucide.RefreshCw(), action.ActionIconProps{
				Size:  lobetheme.Middle,
				Title: "Refresh dashboard",
			}).OnClick(func() {
				s.actions.Refresh()
				s.Reload()
			})

			// Power / Disconnect action
			action.ActionIcon(c, lucide.Power(), action.ActionIconProps{
				Size:   lobetheme.Middle,
				Danger: true,
				Title:  "Disconnect drive",
			}).OnClick(func() {
				s.actions.DisconnectDrive()
			})
		})
	})
	mediacard.ApplyMountFade(c, header, 6, 200*time.Millisecond)
}
