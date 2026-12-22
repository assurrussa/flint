package crud

import (
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	excel "github.com/assurrussa/laravel-go-excel"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/internal/exporting"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const (
	exportPath    = "/export"
	exportModeKey = "mode"
)

// A stateless host can authorize requests without resolving a principal.
// With a journal, every generated file must have an identified actor.
func exportIdentityAvailable(r *web.Request) bool {
	journal, actor, _ := laravelmodel.ExportJournal(r)
	return journal == nil || (actor.Namespace != "" && actor.Subject != "")
}

func (h resourceHandler) putExport(
	r *web.Request, props inertia.Props, query resource.Query, rows []panelweb.ResourceListRow,
) error {
	exp, ok := h.exportable()
	if !ok {
		return nil
	}
	formats := exp.ExportFormats()
	target := panelweb.MutationURL(r.Context(), h.collectionURL(r)+exportPath)
	if len(formats) == 0 || target == "" || !exportIdentityAvailable(r) {
		return nil
	}
	scope, err := exp.AuthorizeExport(r)
	if err != nil {
		if errors.Is(err, resource.ErrForbidden) {
			return nil
		}
		return err
	}
	exportFields := exp.ExportFields()
	if scoped, ok := h.fieldScoped(); ok && scoped.HasFieldPolicy() {
		exportFields, err = scoped.ExportFieldsFor(r)
		if err != nil {
			if errors.Is(err, resource.ErrForbidden) {
				return nil
			}
			return err
		}
	}
	if len(exportFields) == 0 {
		return nil
	}
	selection := resource.Query{Filters: query.Filters, Sort: query.Sort}
	props["exportUrl"] = panelweb.ListPageURL(target, selection, 0).String()
	if panelweb.OperationsEnabled(r) && exp.CanQueueExport() {
		props["exportQueueUrl"] = panelweb.ListPageURL(target+"/queue", selection, 0).String()
	}
	props["exportFormats"] = formats
	props["exportFields"] = exportFields
	props["exportMaxSelected"] = exp.ExportMaxSelected()
	key := exporting.SelectionContext(r, h.resource.Definition().Key, scope, query.Filters)
	props["exportContext"] = key
	// InfiniteScroll appends rows without replacing top-level page props.
	if h.resource.Pagination().Style == datagrid.LoadMore {
		for i := range rows {
			rows[i].ExportContext = key
		}
	}
	return nil
}

// ExportRequest decodes the shared synchronous and queued export form.
func ExportRequest(r *web.Request) (exporting.Request, error) {
	q, err := listQuery(r)
	if err != nil || r.ParseForm() != nil {
		return exporting.Request{}, resource.ErrInvalidQuery
	}
	for key := range r.URL.Query() {
		if key != "sort" && !strings.HasPrefix(key, "filter.") {
			return exporting.Request{}, resource.ErrInvalidQuery
		}
	}
	req := exporting.Request{Format: excel.Format(r.PostForm.Get("format")), Filters: q.Filters, Sort: q.Sort}
	if err := exportSelection(r, &req); err != nil {
		return exporting.Request{}, err
	}
	return req, nil
}

// The arrays travel in single controls so an empty selection cannot disappear
// when the browser serializes the form. Older clients send only the format.
func exportSelection(r *web.Request, req *exporting.Request) error {
	form := r.PostForm
	for key, values := range form {
		switch key {
		case "format", "_token", exportModeKey, "ids", "fields", "exportContext":
			if len(values) != 1 {
				return resource.ErrInvalidQuery
			}
		default:
			return resource.ErrInvalidQuery
		}
	}
	if form.Has("fields") && (json.Unmarshal([]byte(form.Get("fields")), &req.Fields) != nil || req.Fields == nil) {
		return resource.ErrInvalidQuery
	}
	if !form.Has(exportModeKey) && !form.Has("ids") && !form.Has("exportContext") {
		return nil
	}
	if form.Get(exportModeKey) != "selected" || form.Get("exportContext") == "" ||
		json.Unmarshal([]byte(form.Get("ids")), &req.RecordIDs) != nil || req.RecordIDs == nil {
		return resource.ErrInvalidQuery
	}
	return nil
}

func (h resourceHandler) exportRecords(r *web.Request) *web.Response {
	if !exportIdentityAvailable(r) {
		return h.resourceError(r, resource.ErrForbidden)
	}
	req, err := ExportRequest(r)
	if err != nil {
		return h.resourceError(r, err)
	}
	exp, ok := h.exportable()
	if !ok {
		return h.resourceError(r, resource.ErrNotFound)
	}
	file, err := exporting.Prepare(r, exp, req, r.PostForm.Get("exportContext"))
	if errors.Is(err, exporting.ErrSelectionEmpty) {
		return panelweb.PanelRejection(r, http.StatusConflict, "No records are available. Refresh your selection.")
	}
	if errors.Is(err, exporting.ErrSelectionChanged) {
		return panelweb.PanelRejection(r, http.StatusConflict, "The list changed. Refresh your selection.")
	}
	if errors.Is(err, laravelmodel.ErrExportLimit) {
		const message = "The export is too large. Narrow the filters."
		if !r.ExpectsJSON() && panelweb.FlashNotice(r, panelweb.Notice(r, "warning", message)) {
			selection := resource.Query{Filters: req.Filters, Sort: req.Sort}
			if len(selection.Filters) == 0 && selection.Sort.Key == "" {
				// An empty URL would reapply the user's default saved view.
				selection.View = "~"
			}
			target := panelweb.ListPageURL(h.collectionURL(r), selection, 0)
			return web.Redirect(target.String()).WithStatus(http.StatusSeeOther)
		}
		return panelweb.PanelRejection(r, http.StatusUnprocessableEntity, message)
	}
	if err != nil {
		return h.resourceError(r, err)
	}
	r.AfterResponse(func() { _ = file.Close() })
	return web.StreamDownload(file.Name, func(dst io.Writer) error {
		_, err := io.Copy(dst, file)
		return err
	}).WithHeader("X-Flint-Export-Rows", strconv.Itoa(file.Rows)).WithHeader("X-Flint-Export-Skipped", strconv.Itoa(file.Skipped)).
		WithHeader("Content-Type", file.ContentType).WithHeader("Cache-Control", "private, no-store").
		WithHeader("X-Content-Type-Options", "nosniff")
}
