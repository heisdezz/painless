package catalog

import (
	"fmt"
	"time"

	mui "github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	lobemotion "github.com/lobehub/lobe-mygo/pkg/motion"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"
)

var actionBarTransition = mui.ElementTransition{
	Duration: 160 * time.Millisecond,
	Ease:     lobemotion.EaseOut,
	Enter:    &mui.Motion{Y: 8},
}

func (s *Screen) actionBar(c *mui.Context) {
	count := s.selection.Len()
	if count == 0 {
		return
	}
	tk := lobetheme.TokensOf(c)
	bar := mui.Row(c.Key("catalog-action-bar")).Shrink(0).Gap(8).Padding(10, 16).
		Radius(tk.BorderRadiusLG).Background(tk.BgElevated).Border(1, tk.Border).
		AlignItems(mui.Center).Transition(actionBarTransition)
	tk.Elevate(bar, lobetheme.BoxShadowTertiary)
	bar.Children(func() {
		mui.Row(c).AlignItems(mui.Center).Gap(6).Children(func() {
			mui.Icon(c, lucide.CheckSquare()).FontSize(14).TextColor(tk.Primary)
			mui.Text(c, fmt.Sprintf("%d selected", count)).FontSize(13).FontWeight(600).TextColor(tk.Text)
		})
		mui.Box(c).Grow(1)
		if action.Button(c, "Move to Album...", action.ButtonProps{
			Variant: action.Primary, Size: lobetheme.Small,
		}).Clicked() {
			s.actions.AssignToAlbum(s.SelectedIDs())
		}
		if action.Button(c, "Remove from Album", action.ButtonProps{Size: lobetheme.Small}).Clicked() {
			s.actions.RemoveFromAlbum(s.SelectedIDs())
		}
		remove := action.Button(c, "Delete Selected", action.ButtonProps{Size: lobetheme.Small})
		remove.TextColor(tk.Error)
		if remove.Clicked() {
			s.actions.Delete(s.SelectedIDs())
			s.selection.Clear()
		}
		if action.ActionIcon(c, lucide.X(), action.ActionIconProps{
			Size: lobetheme.Small, Title: "Clear selection",
		}).Clicked() {
			s.selection.Clear()
		}
	})
}
