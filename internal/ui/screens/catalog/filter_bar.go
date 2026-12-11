package catalog

import (
	"fmt"

	mui "github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/display"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"painless/internal/ui/components/mediafilter"
)

func (s *Screen) filterBar(c *mui.Context) {
	mediafilter.Bar(c, mediafilter.BarProps{
		Search:      &s.search.Query,
		Placeholder: "Search media",
		ShortKey:    "mod+f",
		Filter:      &s.filter,
		Sort:        &s.sort,
		Trailing: func() {
			if s.fetchKey != "" && s.page.Total == 0 {
				display.Tag(c, "Loading…", display.TagProps{
					Size:  lobetheme.Small,
					Color: display.TagBlue,
				}).Shrink(0)
			} else {
				display.Tag(c, fmt.Sprintf("%d items", s.page.Total), display.TagProps{
					Size:  lobetheme.Small,
					Color: display.TagGray,
				}).Shrink(0)
			}
		},
	})
}
