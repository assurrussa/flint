package panelweb

import (
	"go.laravel.com/inertia"

	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/resource"
)

// ResourcePage describes a resource and its server-authorized create action.
type ResourcePage struct {
	resource.Descriptor
	URL       string `json:"url"`
	CanCreate bool   `json:"canCreate"`
}

// ResourceListRow carries display values and already-authorized row actions.
type ResourceListRow struct {
	ID         string         `json:"id"`
	Values     map[string]any `json:"values"`
	EditURL    string         `json:"editUrl,omitempty"`
	DeleteURL  string         `json:"deleteUrl,omitempty"`
	RestoreURL string         `json:"restoreUrl,omitempty"`
	Revision   string         `json:"revision,omitempty"`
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
