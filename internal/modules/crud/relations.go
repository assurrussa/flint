package crud

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const relationsPath = "/relations"

// The parent and the relation name determine the target registration. Only the
// two read endpoints can participate in a read-only panel presentation.
func (h resourceHandler) installRelationRoutes(module *panelweb.Module) {
	base := h.base + "/{parent}" + relationsPath
	tab := base + "/{relation}"
	records := tab + "/records"
	record := records + "/{id}"
	module.Routes = append(module.Routes,
		panelweb.Route{Method: http.MethodGet, ReadOnlyView: true, Path: base, Handler: h.relationTabs},
		panelweb.Route{Method: http.MethodGet, ReadOnlyView: true, Path: tab, Handler: h.relation(relationHandler.list)},
		panelweb.Route{Method: http.MethodGet, Path: tab + "/candidates", Handler: h.relation(relationHandler.candidates)},
		panelweb.Route{Method: http.MethodGet, Path: tab + "/create", Handler: h.relation(relationHandler.form)},
		panelweb.Route{Method: http.MethodGet, Path: record + "/edit", Handler: h.relation(relationHandler.form)},
		panelweb.Route{Method: http.MethodPost, Path: tab + "/create/preview", Handler: h.relation(relationHandler.preview)},
		panelweb.Route{Method: http.MethodPost, Path: record + "/edit/preview", Handler: h.relation(relationHandler.preview)},
		panelweb.Route{Method: http.MethodPost, Path: records, Handler: h.relation(relationHandler.save)},
		panelweb.Route{Method: http.MethodPatch, Path: record, Handler: h.relation(relationHandler.save)},
		panelweb.Route{Method: http.MethodPost, Path: tab + "/attach", Handler: h.relation(relationHandler.attach)},
		panelweb.Route{Method: http.MethodPatch, Path: record + "/pivot", Handler: h.relation(relationHandler.updatePivot)},
		panelweb.Route{Method: http.MethodDelete, Path: record, Handler: h.relation(relationHandler.detach)},
	)
}

type relationTab struct {
	Key           string                       `json:"key"`
	Title         string                       `json:"title"`
	URL           string                       `json:"url"`
	Count         *int                         `json:"count,omitempty"`
	CreateURL     string                       `json:"createUrl,omitempty"`
	CandidatesURL string                       `json:"candidatesUrl,omitempty"`
	AttachURL     string                       `json:"attachUrl,omitempty"`
	PivotFields   []resource.Field             `json:"pivotFields,omitempty"`
	PivotChoices  map[string][]resource.Choice `json:"pivotChoices,omitempty"`
}

func (h resourceHandler) relationsURL(r *web.Request, id string) string {
	return h.recordURL(r, id) + relationsPath
}

func (h resourceHandler) putRelationLinks(r *web.Request, rows []panelweb.ResourceListRow, filters map[string]string) {
	mgrs, hasMgrs := h.managers()
	hasManagers := hasMgrs && mgrs.HasManagers()
	react, hasReact := h.reactive()
	hasRepeaters := hasReact && react.HasRepeaters()
	if !hasManagers && !hasRepeaters {
		return
	}
	if trashed, _ := strconv.ParseBool(filters["deleted"]); trashed && h.resource.Definition().SoftDelete {
		return
	}
	for i := range rows {
		if hasManagers {
			rows[i].RelationsURL = h.relationsURL(r, rows[i].ID)
		}
		if hasRepeaters {
			rows[i].RepeaterURL = h.recordURL(r, rows[i].ID) + "/repeater"
		}
	}
}

func (h resourceHandler) relationTabs(r *web.Request) *web.Response {
	mgrs, ok := h.managers()
	if !ok {
		return h.resourceError(r, resource.ErrNotFound)
	}
	parent := r.PathValue("parent")
	available, err := mgrs.DescribeManagers(r, parent)
	if err != nil {
		return h.resourceError(r, err)
	}
	tabs := make([]relationTab, 0, len(available))
	for _, manager := range mgrs.Managers() {
		info, ok := available[manager.Key()]
		if !ok {
			continue
		}
		target := h.relationsURL(r, parent) + "/" + url.PathEscape(manager.Key())
		tab := relationTab{Key: manager.Key(), Title: info.Title, URL: target, Count: info.Count}
		if localized := info.Titles[panelweb.NoticeLocale(r)]; localized != "" {
			tab.Title = localized
		}
		if info.CanCreate {
			tab.CreateURL = panelweb.MutationURL(r.Context(), target+"/create")
		}
		if info.CanAttach {
			tab.CandidatesURL = panelweb.MutationURL(r.Context(), target+"/candidates")
			tab.AttachURL = panelweb.MutationURL(r.Context(), target+"/attach")
		}
		if len(info.PivotFields) > 0 {
			prefix := "flint.resources." + h.resource.Definition().Key + ".relations." + manager.Key() + ".pivot"
			tab.PivotFields = panelweb.LocalizeFields(r, prefix, info.PivotFields)
			tab.PivotChoices = info.PivotChoices
		}
		tabs = append(tabs, tab)
	}
	result := map[string]any{"relations": tabs}
	if len(tabs) != 0 && r.URL.Query().Get("refresh") == "1" {
		row, err := h.resource.ReadRecord(db.Writer(r), parent)
		if err != nil {
			return h.resourceError(r, err)
		}
		values := make(map[string]any)
		for key, value := range row.Values {
			name, _, related := strings.Cut(key, ".")
			if related && slices.ContainsFunc(tabs, func(tab relationTab) bool { return tab.Key == name }) {
				values[key] = value
			}
		}
		result["values"] = values
	}
	return relationJSON(result)
}

func relationJSON(value any) *web.Response {
	return web.JSON(value).WithHeader("Cache-Control", "private, no-store")
}

// Keep the target's own base path for existing file, choice and media routes.
// Only the embedded editor's save and the relation controls use nested URLs.
type relationHandler struct {
	resourceHandler
	manager  laravelmodel.Manager
	parentID string
	tabURL   string
}

func (h resourceHandler) relation(
	serve func(relationHandler, *web.Request) *web.Response,
) func(*web.Request) *web.Response {
	return func(r *web.Request) *web.Response {
		mgrs, ok := h.managers()
		if !ok {
			return h.resourceError(r, resource.ErrNotFound)
		}
		for _, manager := range mgrs.Managers() {
			if manager.Key() != r.PathValue("relation") {
				continue
			}
			target := manager.Target()
			definition := target.Definition()
			parent := r.PathValue("parent")
			return serve(relationHandler{
				resourceHandler: handlerFor(target, h.resources, definition, "/"+definition.Key),
				manager:         manager, parentID: parent,
				tabURL: h.relationsURL(r, parent) + "/" + url.PathEscape(manager.Key()),
			}, r)
		}
		return h.resourceError(r, resource.ErrNotFound)
	}
}

func (h relationHandler) list(r *web.Request) *web.Response {
	return h.grid(r, h.tabURL, false)
}

func (h relationHandler) candidates(r *web.Request) *web.Response {
	return h.grid(r, h.tabURL+"/candidates", true)
}

func (h relationHandler) grid(r *web.Request, collection string, candidates bool) *web.Response {
	query, err := listQuery(r)
	if err != nil {
		return h.resourceError(r, err)
	}
	paging := h.resource.Pagination()
	query.PageURL = panelweb.ListPageURL(collection, query, sizeParameter(query.PageSize, paging.DefaultSize))
	page, err := h.manager.List(r, h.parentID, query, candidates)
	if err != nil {
		return h.resourceError(r, err)
	}
	definition, err := h.gridDescriptor(r)
	if err != nil {
		return h.resourceError(r, err)
	}
	rows := make([]panelweb.ResourceListRow, 0, len(page.Records))
	for _, record := range page.Records {
		row := panelweb.ResourceListRow{
			ID: record.ID, Values: record.Values, Pivot: record.Pivot, FileInfo: h.fileLinks(r, &record, false),
		}
		if candidates {
			row.CanAttach = page.CanAttach[row.ID]
		} else {
			target := h.tabURL + "/records/" + url.PathEscape(row.ID)
			if record.CanUpdate {
				row.EditURL = panelweb.MutationURL(r.Context(), target+"/edit")
			}
			if page.CanUpdatePivot {
				row.PivotURL = panelweb.MutationURL(r.Context(), target+"/pivot")
			}
			if page.CanDetach[row.ID] {
				row.DetachURL = panelweb.MutationURL(r.Context(), target)
			}
		}
		rows = append(rows, row)
	}
	props := panelweb.ResourceListProps(
		panelweb.ResourcePage{Descriptor: definition, URL: collection},
		datagrid.Page[panelweb.ResourceListRow]{Rows: rows, Page: page.Page.Page, PageSize: page.PageSize, Total: page.Total},
		query.Filters,
	)
	// A nested grid has no Inertia scroll page. Retain the resource's page
	// strategy and expose previous/next links even for an infinite main list.
	if paging.Style == datagrid.LoadMore {
		paging.Style = datagrid.PreviousNext
	}
	props["gridPager"] = listPager(collection, query, page.Navigation, paging)
	if query.Sort.Key != "" {
		props["sort"] = query.Sort
	}
	return relationJSON(props)
}

func (h relationHandler) gridDescriptor(r *web.Request) (resource.Descriptor, error) {
	d, err := h.descriptorFor(r, "", resource.List)
	if err != nil {
		return resource.Descriptor{}, err
	}
	columns := h.manager.Columns()
	fields := make([]resource.Field, 0, len(d.Fields))
	for _, f := range d.Fields {
		if f.Read && !f.HideOnIndex && (len(columns) == 0 || slices.Contains(columns, f.Key)) {
			fields = append(fields, f)
		}
	}
	if len(columns) != 0 {
		slices.SortFunc(fields, func(a, b resource.Field) int {
			return slices.Index(columns, a.Key) - slices.Index(columns, b.Key)
		})
	}
	if d.SoftDelete {
		d.Filters = slices.DeleteFunc(slices.Clone(d.Filters), func(f resource.Filter) bool { return f.Key == "deleted" })
		d.SoftDelete = false
	}
	// Relation grids filter their own collection without the main list's defaults.
	for i := range d.Filters {
		d.Filters[i].DefaultChecked = false
	}
	d.Fields, d.Presentation, d.OverflowActions = fields, nil, nil
	return d, nil
}
