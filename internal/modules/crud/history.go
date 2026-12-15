package crud

import (
	"net/http"
	"strconv"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/history"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const historyPath = "/history"

func (h resourceHandler) installHistoryRoutes(module *panelweb.Module) {
	base := h.base + "/{id}" + historyPath
	module.Routes = append(module.Routes,
		panelweb.Route{Method: http.MethodGet, Path: base, ReadOnlyView: true, Handler: h.historyList},
		panelweb.Route{Method: http.MethodGet, Path: base + "/compare", ReadOnlyView: true, Handler: h.historyCompare},
		panelweb.Route{Method: http.MethodGet, Path: base + "/restore", Handler: h.historyPreview},
		panelweb.Route{Method: http.MethodPost, Path: base + "/restore", Handler: h.historyRestore},
	)
	if aud, ok := h.auditable(); ok && aud.TracksViews() {
		module.Routes = append(module.Routes, panelweb.Route{Method: http.MethodPost, Path: base + "/view", Handler: h.logView})
	}
}

func (h resourceHandler) logView(r *web.Request) *web.Response {
	aud, ok := h.auditable()
	if !ok {
		return h.resourceError(r, resource.ErrNotFound)
	}
	if err := aud.LogView(r, r.PathValue("id")); err != nil {
		return h.resourceError(r, err)
	}
	return relationJSON(map[string]bool{"ok": true})
}

func (h resourceHandler) openHistory(r *web.Request) (history.View, error) {
	return history.Open(r, h.resource, r.PathValue("id"), panelweb.NoticeLocale(r))
}

func (h resourceHandler) historyList(r *web.Request) *web.Response {
	view, err := h.openHistory(r)
	if err != nil {
		return h.resourceError(r, err)
	}
	var cursor int64
	if raw := r.URL.Query().Get("cursor"); raw != "" {
		cursor, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || cursor <= 0 {
			return web.Abort(http.StatusBadRequest)
		}
	}
	page, err := view.List(r, cursor)
	if err != nil {
		return h.resourceError(r, err)
	}
	base := h.recordURL(r, r.PathValue("id")) + historyPath
	page.CompareURL = base + "/compare"
	if len(page.Restorable) != 0 {
		page.RestoreURL = panelweb.MutationURL(r.Context(), base+"/restore")
	}
	return relationJSON(page)
}

func (h resourceHandler) historyCompare(r *web.Request) *web.Response {
	view, err := h.openHistory(r)
	if err != nil {
		return h.resourceError(r, err)
	}
	q := r.URL.Query()
	changes, err := view.Compare(r, q.Get("from"), q.Get("to"))
	if err != nil {
		return h.resourceError(r, err)
	}
	return relationJSON(map[string]any{"changes": changes})
}

func (h resourceHandler) historyPreview(r *web.Request) *web.Response {
	view, err := h.openHistory(r)
	if err != nil {
		return h.resourceError(r, err)
	}
	preview, err := view.Preview(r, r.URL.Query().Get("version"))
	if err != nil {
		return h.resourceError(r, err)
	}
	return relationJSON(preview)
}

func (h resourceHandler) historyRestore(r *web.Request) *web.Response {
	command, invalid := panelweb.ReadJSON[history.RestoreCommand](r)
	if invalid != nil {
		return invalid
	}
	view, err := h.openHistory(r)
	if err != nil {
		return h.resourceError(r, err)
	}
	if _, err = view.Restore(r, command); err != nil {
		return h.resourceError(r, err)
	}
	return relationJSON(map[string]bool{"ok": true})
}

func (h resourceHandler) putHistoryLinks(r *web.Request, row *panelweb.ResourceListRow, record resource.Record) {
	if aud, ok := h.auditable(); ok && aud.TracksViews() && laravelmodel.Journal(r) != nil && !record.CanRestore {
		row.HistoryViewURL = panelweb.MutationURL(r.Context(), h.recordURL(r, row.ID)+historyPath+"/view")
	}
	if record.CanViewHistory {
		row.HistoryURL = h.recordURL(r, row.ID) + historyPath
	}
}
