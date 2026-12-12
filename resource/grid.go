package resource

// GridPresentation supplies the initial table layout and optional named views.
// Columns are identified by public field key. Unlisted columns follow in declaration order.
type GridPresentation struct {
	Layout GridLayout `json:"layout"`
	Views  []GridView `json:"views,omitempty"`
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
