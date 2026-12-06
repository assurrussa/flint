package datagrid

import (
	"errors"
	"slices"
)

const (
	Counted = "counted"
	Simple  = "simple"
	Cursor  = "cursor"

	PreviousNext = "simple"
	Links        = "links"
	LoadMore     = "load-more"

	DefaultPageSize = 25
	MaxPageSize     = 100
	MaxPageNumber   = 100_000
	MaxCursorLength = 4096
)

var ErrPagination = errors.New("datagrid: invalid pagination")

// Pagination keeps the query strategy independent of the navigation controls.
// The zero value retains counted reads and Previous/Next with 25 rows.
type Pagination struct {
	Strategy    string `json:"strategy,omitempty"`
	Style       string `json:"style,omitempty"`
	DefaultSize int    `json:"defaultSize,omitempty"`
	Sizes       []int  `json:"sizes,omitempty"`
	// AutoLoad uses native Inertia scroll observers in a LoadMore Resource. The default is a manual button.
	AutoLoad bool `json:"autoLoad,omitempty"`
}

// Normalize validates a configuration and owns a copy of the allowed sizes.
func (p Pagination) Normalize() (Pagination, error) {
	if p.Strategy == "" {
		p.Strategy = Counted
	}
	if p.Style == "" {
		p.Style = PreviousNext
	}
	switch p.Strategy {
	case Counted, Simple, Cursor:
	default:
		return p, ErrPagination
	}
	switch p.Style {
	case PreviousNext, LoadMore:
	case Links:
		if p.Strategy != Counted {
			return p, ErrPagination
		}
	default:
		return p, ErrPagination
	}
	if p.AutoLoad && p.Style != LoadMore {
		return p, ErrPagination
	}
	p.Sizes = slices.Clone(p.Sizes)
	if p.DefaultSize == 0 {
		p.DefaultSize = DefaultPageSize
		if len(p.Sizes) > 0 {
			p.DefaultSize = p.Sizes[0]
		}
	}
	if p.DefaultSize < 1 || p.DefaultSize > MaxPageSize {
		return p, ErrPagination
	}
	for i, size := range p.Sizes {
		if size < 1 || size > MaxPageSize || slices.Contains(p.Sizes[:i], size) {
			return p, ErrPagination
		}
	}
	if len(p.Sizes) > 0 && !slices.Contains(p.Sizes, p.DefaultSize) {
		return p, ErrPagination
	}
	return p, nil
}

// Resolve checks a public page request. Only configured sizes may be selected.
func (p Pagination) Resolve(number, size int, cursor string) (pageNumber, pageSize int, err error) {
	if number < 0 || number > MaxPageNumber || len(cursor) > MaxCursorLength ||
		(p.Strategy == Cursor && number > 1) || (p.Strategy != Cursor && cursor != "") {
		return 0, 0, ErrPagination
	}
	if size == 0 {
		size = p.DefaultSize
	}
	if size != p.DefaultSize && !slices.Contains(p.Sizes, size) {
		return 0, 0, ErrPagination
	}
	return max(1, number), size, nil
}

// Navigation is the source's result for a page without a known total.
type Navigation struct {
	PreviousURL    string     `json:"previousUrl,omitempty"`
	NextURL        string     `json:"nextUrl,omitempty"`
	ResetURL       string     `json:"resetUrl,omitempty"`
	Links          []PageLink `json:"links,omitempty"`
	Scroll         ScrollPage `json:"-"`
	Restart        bool       `json:"restart,omitempty"`
	Previous       bool       `json:"previous,omitempty"`
	Next           bool       `json:"next,omitempty"`
	PreviousCursor string     `json:"previousCursor,omitempty"`
	NextCursor     string     `json:"nextCursor,omitempty"`
}

// PageLink is a ready-to-render numbered link, or a gap if Label and URL are empty.
type PageLink struct {
	URL    string `json:"url,omitempty"`
	Label  string `json:"label,omitempty"`
	Active bool   `json:"active,omitempty"`
}

// ScrollPage contains the opaque page identifiers from the data source.
type ScrollPage struct {
	Name     string
	Previous any
	Current  any
	Next     any
}
