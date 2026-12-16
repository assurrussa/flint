package crud

import (
	"net/http"
	"net/url"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

func (h resourceHandler) treeSource() (laravelmodel.TreeChoiceSource, bool) {
	src, ok := h.resource.(laravelmodel.TreeChoiceSource)
	return src, ok
}

func (h resourceHandler) createTree(r *web.Request) *web.Response {
	return h.treeLookup(r, "", resource.Create)
}

func (h resourceHandler) editTree(r *web.Request) *web.Response {
	return h.treeLookup(r, r.PathValue("id"), resource.Update)
}

func (h resourceHandler) treeLookup(r *web.Request, id string, op resource.Operation) *web.Response {
	src, ok := h.treeSource()
	if !ok || !src.HasTreeFields() {
		return h.resourceError(r, resource.ErrNotFound)
	}
	params, err := url.ParseQuery(r.URL.RawQuery)
	fields := params["field"]
	if err != nil || len(fields) != 1 || len(params["parent"]) > 1 || len(params["q"]) > 1 {
		return web.Abort(http.StatusBadRequest)
	}
	page, err := src.TreeChoices(r.Context(), id, op, fields[0], params.Get("parent"), params.Get("q"))
	if err != nil {
		return h.resourceError(r, err)
	}
	return web.JSON(page).WithHeader("Cache-Control", "private, no-store")
}
