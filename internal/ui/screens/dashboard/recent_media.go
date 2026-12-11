package dashboard

import (
	"fmt"
	"time"

	mui "github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"painless/internal/domain"
	"painless/internal/format"
	"painless/internal/ui/components/mediacard"
	"painless/internal/ui/components/mediagrid"
)

func (s *Screen) recentMediaSection(c *mui.Context, tk *lobetheme.Tokens) {
	s.mu.RLock()
	media := s.recentMedia
	loading := s.loading
	reveal := s.mediaReveal
	s.mu.RUnlock()

	mui.Column(c).Gap(12).Children(func() {
		// 1. Header with View All action
		mui.Row(c).AlignItems(mui.Center).Children(func() {
			mui.Text(c, "RECENTLY ADDED MEDIA").FontSize(12).FontWeight(800).
				TextColor(tk.TextSecondary).LetterSpacing(0.8)

			mui.Box(c).Grow(1)

			action.Button(c, "View All Media →", action.ButtonProps{
				Variant: action.Text,
				Size:    lobetheme.Small,
			}).OnClick(func() {
				s.actions.NavigateToMedia()
			})
		})

		// 2. Loading state
		if loading && len(media) == 0 {
			mui.Box(c.Key("recent-media-loading")).Children(func() {
				mediagrid.SkeletonStrip(c, 4)
			})
			return
		}

		// 3. Empty state
		if len(media) == 0 {
			empty := mui.Column(c.Key("recent-media-empty")).Fill().Center().Padding(36).Radius(14).
				Background(tk.BgContainer).Border(1, tk.BorderSecondary).Gap(12)
			empty.Children(func() {
				mui.Icon(c, lucide.Image()).FontSize(36).TextColor(tk.TextTertiary)
				mui.Text(c, "No Media Found").FontSize(14).FontWeight(700).TextColor(tk.Text)
				mui.Text(c, "This storage volume has not been cataloged yet. Switch to Discover to scan files.").
					FontSize(12).TextColor(tk.TextTertiary)

				action.Button(c, "Scan Folder", action.ButtonProps{
					Variant: action.Primary,
					Size:    lobetheme.Small,
				}).OnClick(func() {
					s.actions.NavigateToDiscover()
				})
			})
			mediacard.ApplyMountFade(c, empty, 6, 180*time.Millisecond)
			return
		}

		// 4. Wrapped strip of fixed-size tiles, identical to the library grid.
		cards := make([]mediagrid.Item, 0, len(media))
		for idx, item := range media {
			card := s.mediaPreviewCard(item, media)
			card.Reveal, card.RevealIndex = reveal, idx
			cards = append(cards, card)
		}
		mediagrid.Strip(c, cards)
	})
}

func (s *Screen) mediaPreviewCard(item domain.MediaItem, allItems []domain.MediaItem) mediagrid.Item {
	name := format.BaseName(item.CurrentRelativePath)
	duration := ""
	if item.DurationSeconds != nil && *item.DurationSeconds > 0 {
		duration = format.Duration(*item.DurationSeconds)
	}

	return mediagrid.Item{
		Key:           fmt.Sprintf("recent-media-%d", item.ID),
		Label:         "card " + name,
		Name:          name,
		SizeLabel:     format.Bytes(uint64(item.FileSize)),
		DurationLabel: duration,
		Bitmap:        s.thumbCache.Bitmap(item),
		Menu: []overlay.MenuItem{
			{Key: "open", Label: "Open in Viewer", Icon: lucide.Image()},
			{Key: "library", Label: "Go to Library", Icon: lucide.Library()},
		},
		OnClick: func(mui.Modifiers) {
			s.actions.OpenViewer(item, allItems)
		},
		OnContext: func(key string) {
			switch key {
			case "open":
				s.actions.OpenViewer(item, allItems)
			case "library":
				s.actions.NavigateToMedia()
			}
		},
	}
}
