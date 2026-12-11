// Package mediafilter provides shared debounced search, media-type filter,
// and sort controls for media browsing screens (catalog and album detail).
package mediafilter

import (
	"time"

	mui "github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/field"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"painless/internal/domain"
)

// DebounceDelay is the pause after typing before a search commits.
const DebounceDelay = 250 * time.Millisecond

// FilterOptions labels the media-type segmented control.
var FilterOptions = []string{"All", "Photos", "Videos"}

// SortOptions lists the sort orders supported by media grids.
var SortOptions = []field.SelectOption{
	{Value: "date_desc", Label: "Newest first"},
	{Value: "date_asc", Label: "Oldest first"},
	{Value: "name", Label: "Name A-Z"},
	{Value: "size", Label: "File size"},
}

// ApplyParams maps segmented filter and sort indices onto domain.MediaListParams.
func ApplyParams(params domain.MediaListParams, filter, sort int) domain.MediaListParams {
	params.SortBy = domain.SortByDate
	params.SortOrder = domain.SortOrderDesc

	switch filter {
	case 1:
		params.Filter = domain.MediaFilterImages
	case 2:
		params.Filter = domain.MediaFilterVideos
	}
	switch sort {
	case 1:
		params.SortOrder = domain.SortOrderAsc
	case 2:
		params.SortBy, params.SortOrder = domain.SortByName, domain.SortOrderAsc
	case 3:
		params.SortBy = domain.SortBySize
	}
	return params
}

// DebouncedSearch commits a SearchBar query only after DebounceDelay has
// elapsed without further edits. Safe for use on the UI thread.
type DebouncedSearch struct {
	Query     string
	Committed string

	lastQuery string
	changedAt time.Time
	timer     *time.Timer
}

// Sync updates debounce timing and commits Query once typing pauses.
func (d *DebouncedSearch) Sync(services mui.Services) {
	if d.Query != d.lastQuery {
		d.lastQuery = d.Query
		d.changedAt = time.Now()
		if d.timer != nil {
			d.timer.Stop()
		}
		d.timer = time.AfterFunc(DebounceDelay, services.Invalidate)
	}
	if d.Query != d.Committed && time.Since(d.changedAt) >= DebounceDelay {
		d.Committed = d.Query
	}
}

// Reset clears the search query and stops any pending debounce timer.
func (d *DebouncedSearch) Reset() {
	d.Query = ""
	d.lastQuery = ""
	d.Committed = ""
	if d.timer != nil {
		d.timer.Stop()
		d.timer = nil
	}
}

// BarProps configures a shared media filter bar row.
type BarProps struct {
	Search      *string
	Placeholder string
	ShortKey    string
	Filter      *int
	Sort        *int
	Trailing    func() // optional widgets placed right of the spacer before sort
}

// Bar renders a compact search, type-filter, and sort row.
func Bar(c *mui.Context, p BarProps) {
	mui.Row(c).Shrink(0).Wrap().Gap(10).AlignItems(mui.Center).Children(func() {
		field.SearchBar(c, p.Search, field.SearchBarProps{
			Placeholder: p.Placeholder,
			ShortKey:    p.ShortKey,
			Variant:     field.InputFilled,
			Size:        lobetheme.Small,
		}).Grow(1).Basis(220).MinWidth(140).MaxWidth(360)

		action.Segmented(c, p.Filter, FilterOptions, action.SegmentedProps{Size: lobetheme.Small})

		mui.Box(c).Grow(1)
		if p.Trailing != nil {
			p.Trailing()
		}

		selected := "date_desc"
		if *p.Sort >= 0 && *p.Sort < len(SortOptions) {
			selected = SortOptions[*p.Sort].Value
		}
		field.Select(c, &selected, field.SelectProps{
			Options:     SortOptions,
			Placeholder: "Sort by",
			Variant:     field.InputFilled,
			Size:        lobetheme.Small,
		}).Shrink(0)
		for index, option := range SortOptions {
			if option.Value == selected {
				*p.Sort = index
				break
			}
		}
	})
}
