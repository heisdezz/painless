package settings

import (
	"strings"
	"time"

	mui "github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/display"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"painless/internal/domain"
	"painless/internal/ui/components/mediacard"
)

// scrollableTab hosts a settings tab inside a scrollable container with a
// consistent vertical stack and subtle entrance fade on tab switches.
func scrollableTab(c *mui.Context, key string, body func()) {
	mui.Scroll(c.Key(key + "-scroll")).Fill().Children(func() {
		col := mui.Column(c.Key(key)).FillWidth().Gap(12).Padding(0, 0, 12)
		col.Children(body)
		mediacard.ApplyMountFade(c, col, 6, 180*time.Millisecond)
	})
}

// card draws a titled section shared by every settings tab: a quiet panel
// step with a 1px hairline and a small uppercase-style section header.
func card(c *mui.Context, title string, body func()) {
	tk := lobetheme.TokensOf(c)
	mui.Column(c).Shrink(0).MaxWidthPercent(100).Padding(16, 20).Gap(12).
		Background(tk.BgContainer).Border(1, tk.BorderSecondary).
		Radius(tk.BorderRadiusLG).Children(func() {
		if title != "" {
			mui.Text(c, title).FontSize(tk.FontSizeSM - 2).FontWeight(800).
				LetterSpacing(1).TextColor(tk.TextTertiary)
		}
		body()
	})
}

// fieldRow is one label/value line inside a card.
func fieldRow(c *mui.Context, label, value string) {
	tk := lobetheme.TokensOf(c)
	mui.Row(c).Shrink(0).Gap(12).AlignItems(mui.Center).Children(func() {
		mui.Text(c, label).FontSize(tk.FontSizeSM - 1).TextColor(tk.TextTertiary).
			Width(120).Shrink(0)
		mui.Text(c, value).FontSize(tk.FontSizeSM).Grow(1).Basis(0).MinWidth(0)
	})
}

// emptyController fills a tab whose backing service is not wired.
func emptyController(c *mui.Context, icon *mui.SVG, title, description string) {
	col := mui.Column(c.Key("settings-empty")).Fill().Center().Padding(48)
	col.Children(func() {
		display.Empty(c, display.EmptyProps{
			Icon:        icon,
			Title:       title,
			Description: description,
		})
	})
	mediacard.ApplyMountFade(c, col, 6, 180*time.Millisecond)
}

// levelTag maps a log level to its severity-colored tag.
func levelTag(c *mui.Context, level domain.LogLevel) mui.Element {
	color := display.TagInfo
	switch level {
	case domain.LogLevelWarn:
		color = display.TagWarning
	case domain.LogLevelError:
		color = display.TagError
	}
	return display.Tag(c, strings.ToUpper(string(level)), display.TagProps{
		Color: color,
		Size:  lobetheme.Small,
	})
}
