package resource

// GridPresentation supplies the initial table layout, named views and empty state.
// Columns are identified by public field key. Unlisted columns follow in declaration order.
type GridPresentation struct {
	// SummaryFields enables a narrow-screen summary using readable index fields, in order.
	SummaryFields []string         `json:"summaryFields,omitempty"`
	FilterLinks   *GridFilterLinks `json:"filterLinks,omitempty"`
	Layout        GridLayout       `json:"layout"`
	Views         []GridView       `json:"views,omitempty"`
	EmptyState    *GridEmptyState  `json:"emptyState,omitempty"`
}

// GridFilterLinks shows shortcuts for one filterable text column above the list.
// Values are badge keys in display order. The list reuses the badge labels and
// adds an All link that clears only this filter.
type GridFilterLinks struct {
	Key    string   `json:"key"`
	Values []string `json:"values"`
}

// GridEmptyState supplies plain text for an empty, unfiltered resource list.
// Text is required and serves as the fallback for missing translations.
type GridEmptyState struct {
	Text         string            `json:"text"`
	Translations map[string]string `json:"translations,omitempty"`
}

// GridLayout describes a table independently of the rows currently loaded.
type GridLayout struct {
	Columns      []GridColumn `json:"columns,omitempty"`
	Density      string       `json:"density,omitempty"`
	StickyHeader bool         `json:"stickyHeader,omitempty"`
}

// GridColumn uses CSS pixels for an optional width and left/right for Pin.
type GridColumn struct {
	Key    string `json:"key"`
	Hidden bool   `json:"hidden,omitempty"`
	Width  int    `json:"width,omitempty"`
	Pin    string `json:"pin,omitempty"`
}

// GridView defines a reusable query and optional alternative layout.
// Sort is a sortable field key, prefixed with "-" for descending order.
type GridView struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Names    map[string]string `json:"names,omitempty"`
	Layout   *GridLayout       `json:"layout,omitempty"`
	Filters  map[string]string `json:"filters,omitempty"`
	Sort     string            `json:"sort,omitempty"`
	PageSize int               `json:"pageSize,omitempty"`
}
