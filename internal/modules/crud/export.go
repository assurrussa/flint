package crud

import (
	"errors"
	"io"
	"net/http"
	"strings"

	excel "github.com/assurrussa/laravel-go-excel"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/exporting"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const exportPath = "/export"

// A stateless host can authorize requests without resolving a principal.
// With a journal, every generated file must have an identified actor.
func exportIdentityAvailable(r *web.Request) bool {
	journal, actor, _ := laravelmodel.ExportJournal(r)
	return journal == nil || (actor.Namespace != "" && actor.Subject != "")
}

func (h resourceHandler) putExport(r *web.Request, props inertia.Props, query resource.Query) error {
	formats := h.resource.ExportFormats()
	target := panelweb.MutationURL(r.Context(), h.collectionURL(r)+exportPath)
	if len(formats) == 0 || target == "" || !exportIdentityAvailable(r) {
		return nil
	}
	if _, err := h.resource.AuthorizeExport(r); err != nil {
		if errors.Is(err, resource.ErrForbidden) {
			return nil
		}
		return err
	}
	selection := resource.Query{Filters: query.Filters, Sort: query.Sort}
	props["exportUrl"] = panelweb.ListPageURL(target, selection, 0).String()
	props["exportFormats"] = formats
	return nil
}

func exportRequest(r *web.Request) (exporting.Request, error) {
	q, err := listQuery(r)
	if err != nil || r.ParseForm() != nil {
		return exporting.Request{}, resource.ErrInvalidQuery
	}
	for key := range r.URL.Query() {
		if key != "sort" && !strings.HasPrefix(key, "filter.") {
			return exporting.Request{}, resource.ErrInvalidQuery
		}
	}
	for key, values := range r.PostForm {
		if (key != "format" && key != "_token") || len(values) != 1 {
			return exporting.Request{}, resource.ErrInvalidQuery
		}
	}
	return exporting.Request{Format: excel.Format(r.PostForm.Get("format")), Filters: q.Filters, Sort: q.Sort}, nil
}

func (h resourceHandler) exportRecords(r *web.Request) *web.Response {
	if !exportIdentityAvailable(r) {
		return h.resourceError(r, resource.ErrForbidden)
	}
	req, err := exportRequest(r)
	if err != nil {
		return h.resourceError(r, err)
	}
	file, err := exporting.Prepare(r, h.resource, req)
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
	r.OnFinish(func() { _ = file.Close() })
	return web.StreamDownload(file.Name, func(dst io.Writer) error {
		_, err := io.Copy(dst, file)
		return err
	}).WithHeader("Content-Type", file.ContentType).WithHeader("Cache-Control", "private, no-store").
		WithHeader("X-Content-Type-Options", "nosniff")
}
