package panelweb

import (
	"net/url"
	"strconv"

	"go.laravel.com/inertia"
	"go.laravel.com/pagination"

	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/resource"
)

// ResourcePage describes a resource and its server-authorized create action.
type ResourcePage struct {
	resource.Descriptor
	URL       string `json:"url"`
	CanCreate bool   `json:"canCreate"`
}

// ResourceFileInfo carries display information for an authorized mixed file field.
type ResourceFileInfo struct {
	Size    *int64 `json:"size,omitempty"`
	MIME    string `json:"mime,omitempty"`
	Preview string `json:"preview,omitempty"`
}

// ResourceListRow carries display values and already-authorized row actions.
type ResourceListRow struct {
	ViewURL        string                      `json:"viewUrl,omitempty"`
	DetailURL      string                      `json:"detailUrl,omitempty"`
	FieldTooltips  map[string]string           `json:"fieldTooltips,omitempty"`
	FieldLinks     map[string]string           `json:"fieldLinks,omitempty"`
	ExportContext  string                      `json:"exportContext,omitempty"`
	RecordActions  []RecordActionLink          `json:"recordActions,omitempty"`
	InlineValues   map[string]any              `json:"inlineValues,omitempty"`
	InlineURL      string                      `json:"inlineUrl,omitempty"`
	DuplicateURL   string                      `json:"duplicateUrl,omitempty"`
	ID             string                      `json:"id"`
	Values         map[string]any              `json:"values"`
	RichTextDocs   map[string]string           `json:"richTextDocs,omitempty"`
	Pivot          map[string]any              `json:"pivot,omitempty"`
	PivotURL       string                      `json:"pivotUrl,omitempty"`
	FileInfo       map[string]ResourceFileInfo `json:"fileInfo,omitempty"`
	HistoryViewURL string                      `json:"historyViewUrl,omitempty"`
	HistoryURL     string                      `json:"historyUrl,omitempty"`
	RelationsURL   string                      `json:"relationsUrl,omitempty"`
	RepeaterURL    string                      `json:"repeaterUrl,omitempty"`
	DetachURL      string                      `json:"detachUrl,omitempty"`
	CanAttach      bool                        `json:"canAttach,omitzero"`
	EditURL        string                      `json:"editUrl,omitempty"`
	DeleteURL      string                      `json:"deleteUrl,omitempty"`
	RestoreURL     string                      `json:"restoreUrl,omitempty"`
	ForceDeleteURL string                      `json:"forceDeleteUrl,omitempty"`
	Trashed        bool                        `json:"trashed,omitempty"`
	Revision       string                      `json:"revision,omitempty"`
	Snapshot       string                      `json:"snapshot,omitempty"`
}

// RecordActionLink references one authorized description on the current page.
type RecordActionLink struct {
	resource.RecordActionState
	URL         string                     `json:"url"`
	Description *resource.RecordActionInfo `json:"description,omitempty"`
}

// BulkUpdateAction exposes presentation only; values stay in the server declaration.
type BulkUpdateAction struct {
	Tooltip string            `json:"tooltip,omitempty"`
	URL     string            `json:"url"`
	Label   string            `json:"label"`
	Labels  map[string]string `json:"labels,omitempty"`
}

// ResourceListProps is shared by built-in CRUD and application-owned lists.
func ResourceListProps(
	view ResourcePage, page datagrid.Page[ResourceListRow], filters map[string]string,
) inertia.Props {
	return inertia.Props{
		"resource": view, "rows": page.Rows, "filters": filters,
		"page": page.Page, "pageSize": page.PageSize, "total": page.Total,
	}
}

// ListPageURL carries only validated list parameters on panel-relative links.
func ListPageURL(path string, query resource.Query, size int) *url.URL {
	values := make(url.Values, len(query.Filters)+3)
	if query.View != "" {
		values.Set("view", query.View)
	}
	for key, value := range query.Filters {
		values.Set("filter."+key, value)
	}
	if query.Sort.Key != "" {
		key := query.Sort.Key
		if query.Sort.Direction == resource.Descending {
			key = "-" + key
		}
		values.Set("sort", key)
	}
	if size > 0 {
		values.Set("perPage", strconv.Itoa(size))
	}
	return &url.URL{Path: path, RawQuery: values.Encode()}
}

// Rebuild from the resource's list parameters, never a caller-supplied URL.
// Keep the current position, not the links to the next or previous page.
func ListSelection(query resource.Query) string {
	base := ListPageURL("", query, query.PageSize)
	if query.Cursor == "" && query.Page <= 1 {
		return base.RawQuery
	}
	params := base.Query()
	if query.Cursor != "" {
		params.Set("cursor", query.Cursor)
	} else {
		params.Set("page", strconv.Itoa(query.Page))
	}
	return params.Encode()
}

func ListLocation(path string, query resource.Query) string {
	if selection := ListSelection(query); selection != "" {
		return path + "?" + selection
	}
	return path
}

// ListPager is render-ready navigation sent to either panel client.
type ListPager struct {
	Previous string              `json:"previous,omitempty"`
	Next     string              `json:"next,omitempty"`
	First    string              `json:"first,omitempty"`
	Refresh  string              `json:"refresh,omitempty"`
	Links    []datagrid.PageLink `json:"links,omitempty"`
	Sizes    []PageSizeLink      `json:"sizes,omitempty"`
}

// PageSizeLink changes the size and resets the current page.
type PageSizeLink struct {
	Size int    `json:"size"`
	URL  string `json:"url"`
}

// ResourcePager selects which of the source's links the panel renders.
func ResourcePager(n datagrid.Navigation, style string) ListPager {
	pager := ListPager{Previous: n.PreviousURL, Next: n.NextURL, Refresh: n.ResetURL}
	switch style {
	case datagrid.Links:
		pager.Links = n.Links
	case datagrid.LoadMore:
		pager.Previous, pager.Next = "", ""
	}
	if n.Restart {
		pager.First = n.ResetURL
	}
	return pager
}

// ListScroll adapts projected rows without exposing models or permissions.
// Inertia handles append, deduplication, and the next cursor/number.
type ListScroll struct {
	Data     []ResourceListRow   `json:"data"`
	Position datagrid.ScrollPage `json:"-"`
}

// ScrollMetadata implements Inertia's scroll contract.
func (s ListScroll) ScrollMetadata() pagination.ScrollMetadata {
	return pagination.ScrollMetadata{
		PageName: s.Position.Name, PreviousPage: s.Position.Previous, CurrentPage: s.Position.Current, NextPage: s.Position.Next,
	}
}
