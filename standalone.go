package flint

import (
	"errors"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/form"
	"github.com/assurrussa/flint/internal/panelregistry"
	"github.com/assurrussa/flint/internal/panelweb"
)

const (
	// FormPage renders an application form without a resource registration.
	FormPage = panelregistry.FormPage
	// GridPage renders a host-projected DataGrid without a resource registration.
	GridPage = panelregistry.GridPage
)

// RenderForm displays a form that sends flat JSON to a panel-relative endpoint.
// Title defaults to the current menu or child title and Submit defaults to Save.
// Return a successful JSON response or 204/205, or Laravel's JSON validation errors.
func RenderForm(r *web.Request, method, target string, f form.Form) *web.Response {
	title, titles := panelweb.PageTitle(r, f.Title)
	f.Title = title
	if f.Submit == "" {
		f.Submit = "Save"
	}
	if !writeMethod(method) || method == http.MethodDelete || !viewPath(target) ||
		f.Title == "" || len(f.Fields) == 0 {
		return web.Fail(errors.New("flint: invalid form declaration"))
	}
	action := PanelMutationURL(r, target)
	if action == "" {
		return web.Abort(http.StatusForbidden)
	}
	prepared, err := f.Prepare()
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render(FormPage, inertia.Props{"form": struct {
		form.Form
		Titles map[string]string `json:"titles,omitempty"`
		Method string            `json:"method"`
		URL    string            `json:"url"`
		Back   NavigationItem    `json:"back"`
	}{prepared, titles, method, action, PanelBack(r)}})
}

// Grid is a page of authorized display data. All paths, including pagination
// links, are relative to the configured panel base.
type Grid struct {
	Tooltip     string       `json:"tooltip,omitempty"`
	Title       string       `json:"title"`
	Description string       `json:"description,omitempty"`
	Columns     []GridColumn `json:"columns"`
	Rows        []GridRow    `json:"rows"`
	Links       []GridAction `json:"links,omitempty"`
	EmptyLabel  string       `json:"emptyLabel"`
	Previous    string       `json:"previous,omitempty"`
	Next        string       `json:"next,omitempty"`
	Searchable  bool         `json:"searchable,omitempty"`
	// SummaryFields lists the columns shown before expanding a narrow row.
	// By default every declared column is shown. Only declared keys are valid.
	SummaryFields []string `json:"summaryFields,omitempty"`
	// Summaries supplies optional table footer aggregations keyed by column key.
	Summaries map[string][]datagrid.SummaryItem `json:"summaries,omitempty"`
	// Filters accepts form.Text, form.Date, form.Checkbox, form.Select and form.MultiSelect controls. The host applies them.
	Filters []form.Field `json:"filters,omitempty"`
	// PageSizes lists the allowed sizes. The first is the default.
	PageSizes []int `json:"pageSizes,omitempty"`
	// Query is the current selection, supplied by the host or filled by ReadQuery.
	Query datagrid.Query `json:"-"`
	// Navigation accepts the native pager result, including numbered links.
	Navigation datagrid.Navigation `json:"-"`
}

// GridColumn names a visible column in the projected rows.
type GridColumn struct {
	Tooltip  string `json:"tooltip,omitempty"`
	Key      string `json:"key"`
	Label    string `json:"label"`
	Sortable bool   `json:"sortable,omitempty"`
	// Format "datetime" localizes an RFC 3339 value in the reader's time zone.
	// Use "timestamp" to include seconds, for example in an audit log.
	Format string `json:"format,omitempty"`
}

// GridRow contains only values and actions this reader may see.
type GridRow struct {
	FieldTooltips map[string]string `json:"fieldTooltips,omitempty"`
	ID            string            `json:"id"`
	Values        map[string]any    `json:"values"`
	Actions       []GridAction      `json:"actions,omitempty"`
}

// GridAction navigates to Path unless Method names a write. The application
// authorizes each action again on receipt, including its row and Body.
// Writes expect a successful JSON response or 204/205, as in RenderForm.
type GridAction struct {
	Tooltip string `json:"tooltip,omitempty"`
	Key     string `json:"key"`
	Label   string `json:"label"`
	Path    string `json:"url"`
	// Icon is a panel icon name. Unrecognized custom actions keep their label in the row menu.
	Icon string `json:"icon,omitempty"`
	// Overflow moves an icon action into the row menu. It applies only to row actions.
	Overflow bool              `json:"overflow,omitempty"`
	Method   string            `json:"method,omitempty"`
	Body     map[string]string `json:"body,omitempty"`
	Confirm  string            `json:"confirm,omitempty"`
	Success  string            `json:"success,omitempty"`
}

// RenderGrid adds the panel prefix to links on a private copy of the page.
// Title defaults to the current destination. EmptyLabel has a localized default.
// It makes no model queries and registers no write endpoints.
func RenderGrid(r *web.Request, grid Grid) *web.Response {
	title, titles := panelweb.PageTitle(r, grid.Title)
	grid.Title = title
	if grid.EmptyLabel == "" {
		grid.EmptyLabel = "No records available yet."
	}
	if !grid.valid() {
		return web.Fail(errors.New("flint: invalid grid declaration"))
	}
	selection, err := grid.selection(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := grid.prepareNavigation(r); err != nil {
		return web.Fail(err)
	}
	grid.Links, err = gridActions(r, grid.Links, true)
	if err != nil {
		return web.Fail(err)
	}
	grid.Rows = slices.Clone(grid.Rows)
	if grid.Rows == nil {
		grid.Rows = []GridRow{}
	}
	for i, row := range grid.Rows {
		visible := make(map[string]any, len(grid.Columns))
		var tips map[string]string
		for _, column := range grid.Columns {
			if value, ok := row.Values[column.Key]; ok {
				visible[column.Key] = value
				if tip := row.FieldTooltips[column.Key]; tip != "" {
					if tips == nil {
						tips = make(map[string]string)
					}
					tips[column.Key] = tip
				}
			}
		}
		grid.Rows[i].Values = visible
		grid.Rows[i].FieldTooltips = tips
		grid.Rows[i].Actions, err = gridActions(r, row.Actions, false)
		if err != nil {
			return web.Fail(err)
		}
	}
	if len(grid.Summaries) > 0 {
		projected := make(map[string][]datagrid.SummaryItem, len(grid.Summaries))
		for _, column := range grid.Columns {
			if items := grid.Summaries[column.Key]; len(items) > 0 {
				projected[column.Key] = slices.Clone(items)
			}
		}
		grid.Summaries = projected
	}
	return inertia.Render(GridPage, inertia.Props{"grid": struct {
		Grid
		Titles    map[string]string   `json:"titles,omitempty"`
		Selection gridSelection       `json:"selection,omitzero"`
		Numbers   []datagrid.PageLink `json:"numbers,omitempty"`
		Reset     string              `json:"reset,omitempty"`
	}{grid, titles, selection, grid.Navigation.Links, grid.Navigation.ResetURL}})
}

func (grid Grid) valid() bool {
	if grid.Title == "" || len(grid.Columns) == 0 {
		return false
	}
	keys := make(map[string]bool, len(grid.Columns))
	for _, col := range grid.Columns {
		if col.Key == "" || keys[col.Key] || col.Label == "" ||
			(col.Format != "" && col.Format != "datetime" && col.Format != "timestamp") {
			return false
		}
		keys[col.Key] = true
	}
	for _, key := range grid.SummaryFields {
		if !keys[key] {
			return false
		}
		delete(keys, key)
	}
	ids := make(map[string]bool, len(grid.Rows))
	for _, row := range grid.Rows {
		if row.ID == "" || ids[row.ID] || row.Values == nil {
			return false
		}
		ids[row.ID] = true
	}
	return true
}

func gridActions(r *web.Request, actions []GridAction, linksOnly bool) ([]GridAction, error) {
	result := make([]GridAction, 0, len(actions))
	seen := make(map[string]bool, len(actions))
	for _, action := range actions {
		if action.Key == "" || seen[action.Key] || action.Label == "" || !viewPath(action.Path) {
			return nil, errors.New("flint: invalid or duplicate grid action")
		}
		seen[action.Key] = true
		if linksOnly && action.Overflow {
			return nil, errors.New("flint: only row actions can use the overflow menu")
		}
		if action.Method == "" {
			action.Path = PanelURL(r, action.Path)
		} else {
			if linksOnly || !writeMethod(action.Method) {
				return nil, errors.New("flint: invalid grid action method")
			}
			action.Path = PanelMutationURL(r, action.Path)
			if action.Path == "" {
				continue
			}
		}
		result = append(result, action)
	}
	return result, nil
}

func writeMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

// Reject ambiguous paths before joining the panel base. Query parameters
// are allowed, including those supplied by a Laravel paginator.
func viewPath(target string) bool {
	u, err := url.ParseRequestURI(target)
	return err == nil && panelweb.LocalURL(target) && !strings.Contains(target, "#") &&
		path.Clean(u.Path) == u.Path && !strings.ContainsAny(u.Path, "\\%\x00\r\n") && u.RawPath == ""
}
