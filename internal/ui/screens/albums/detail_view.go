package albums

import (
	"fmt"
	"strings"
	"time"

	mui "github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	lobemotion "github.com/lobehub/lobe-mygo/pkg/motion"
	"github.com/lobehub/lobe-mygo/pkg/nav"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"painless/internal/format"
	"painless/internal/ui/components/mediacard"
	"painless/internal/ui/components/mediafilter"
)

var detailEnterTransition = mui.ElementTransition{
	Duration: 200 * time.Millisecond,
	Ease:     lobemotion.EaseOut,
	Enter:    &mui.Motion{X: 12},
}

func (s *Screen) detailView(c *mui.Context, tk *lobetheme.Tokens) {
	if s.selectedAlbum == nil {
		return
	}
	album := *s.selectedAlbum
	s.ensureDetailItems(album.ID)

	mui.Column(c.Key(fmt.Sprintf("album-detail-%d", album.ID))).Grow(1).Basis(0).Gap(10).
		Transition(detailEnterTransition).Children(func() {
		// Compact borderless album header: navigation, identity, and quiet actions
		// share one row, separated from the media controls by a 1px hairline.
		mui.Column(c).Shrink(0).Gap(4).Children(func() {
			mui.Row(c).Shrink(0).Gap(10).AlignItems(mui.Center).Children(func() {
				action.Button(c, "Back to Albums", action.ButtonProps{
					Variant: action.Text, Size: lobetheme.Small,
				}).Shrink(0).OnClick(func() { s.CloseDetail() })

				mui.Box(c).Width(1).Height(14).Shrink(0).Background(tk.BorderSecondary)

				mui.Row(c).Grow(1).Basis(0).MinWidth(0).AlignItems(mui.Center).Gap(8).Children(func() {
					mui.Text(c, album.Name).FontSize(16).FontWeight(800).SingleLine().Shrink(1).MinWidth(0)
					if s.detailLoading && s.detailTotal == 0 {
						display.Tag(c, "Loading…", display.TagProps{
							Size: lobetheme.Small, Color: display.TagBlue,
						}).Shrink(0)
					} else {
						display.Tag(c, fmt.Sprintf("%d items", s.detailTotal), display.TagProps{
							Size: lobetheme.Small, Color: display.TagBlue,
						}).Shrink(0)
					}
					if album.TotalBytes > 0 {
						display.Tag(c, format.Bytes(uint64(album.TotalBytes)), display.TagProps{
							Size: lobetheme.Small, Color: display.TagGray,
						}).Shrink(0)
					}
				})

				if !s.readOnly {
					mui.Row(c).Shrink(0).Gap(4).AlignItems(mui.Center).Children(func() {
						action.ActionIcon(c, lucide.Pencil(), action.ActionIconProps{
							Size: lobetheme.Small, Title: "Edit album info",
						}).OnClick(func() { s.openEditModal(album) })
						action.ActionIcon(c, lucide.GitMerge(), action.ActionIconProps{
							Size: lobetheme.Small, Title: "Merge into another album",
						}).OnClick(func() { s.openMergeModal(album) })
						action.ActionIcon(c, lucide.Trash2(), action.ActionIconProps{
							Size: lobetheme.Small, Danger: true, Title: "Delete album",
						}).OnClick(func() { s.openDeleteModal(album) })
					})
				}
			})

			if album.Description != nil {
				if desc := strings.TrimSpace(*album.Description); desc != "" {
					mui.Text(c, desc).FontSize(12).TextColor(tk.TextSecondary).SingleLine()
				}
			}

			mui.Box(c).Height(1).FillWidth().Background(tk.BorderSecondary).Margin(4, 0, 0)
		})

		s.detailFilterBar(c)

		if s.detailErr != nil {
			errCol := mui.Column(c.Key("album-detail-error")).Grow(1).Center().Padding(24).Gap(12)
			errCol.Children(func() {
				display.Empty(c, display.EmptyProps{
					Icon:        lucide.AlertTriangle(),
					Title:       "Could not load album media",
					Description: s.detailErr.Error(),
					Action: func() {
						if action.Button(c, "Retry", action.ButtonProps{Variant: action.Primary}).Clicked() {
							s.detailErr = nil
							s.membersFor = ""
						}
					},
				})
			})
			mediacard.ApplyMountFade(c, errCol, 6, 180*time.Millisecond)
			return
		}

		if len(s.detailItems) == 0 {
			if s.detailLoading {
				s.memberSkeleton(c)
				return
			}
			emptyTitle := "No media in this album"
			emptyDesc := "Assign items to this album from the Media Library or Discover screen."
			if s.detailSearch.Committed != "" || s.detailFilter != 0 {
				emptyTitle = "No matching media"
				emptyDesc = "Try a different search or filter."
			}
			mui.Scroll(c).Grow(1).Basis(0).Children(func() {
				empty := mui.Column(c.Key("album-detail-empty")).Fill().Center().Padding(40)
				empty.Children(func() {
					display.Empty(c, display.EmptyProps{
						Icon:        lucide.Images(),
						Title:       emptyTitle,
						Description: emptyDesc,
					})
				})
				mediacard.ApplyMountFade(c, empty, 6, 180*time.Millisecond)
			})
			return
		}

		s.detailBrowser.RenderGrid(c, s.detailItems, s.thumbCache, s.detailReveal, s.effectiveActions(), s.readOnly)
		s.memberPager(c)
		s.detailBrowser.RenderActionBar(c, "album-action-bar", s.effectiveActions(), s.readOnly)
	})
}

// detailFilterBar renders the search input, media-type filter, and sort selector
// for the album's content list, matching the catalog filter bar.
func (s *Screen) detailFilterBar(c *mui.Context) {
	mediafilter.Bar(c, mediafilter.BarProps{
		Search:      &s.detailSearch.Query,
		Placeholder: "Search album media",
		ShortKey:    "mod+f",
		Filter:      &s.detailFilter,
		Sort:        &s.detailSort,
	})
}

// memberSkeleton holds the grid's place while the album's members load.
func (s *Screen) memberSkeleton(c *mui.Context) {
	mui.GridView(c, &s.detailSkeletonGrid, 24, mediacard.CardWidth, mediacard.CardHeight, func(int) {
		mediacard.SkeletonTile(c)
	}).Grow(1).Label("album-members-loading")
}

// memberPager pages through the album's members below the member grid.
func (s *Screen) memberPager(c *mui.Context) {
	if s.detailTotal <= memberPageSize {
		return
	}
	mui.Row(c).Shrink(0).AlignItems(mui.Center).Children(func() {
		nav.Pagination(c, &s.memberPage, nav.PaginationProps{
			Total:            s.detailTotal,
			PageSize:         memberPageSize,
			HideOnSinglePage: true,
			Size:             lobetheme.Small,
			ShowTotal: func(total, from, to int) string {
				return fmt.Sprintf("%d-%d of %d", from, to, total)
			},
		})
	})
}
