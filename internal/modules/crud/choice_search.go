package crud

import (
	"net/http"
	"net/url"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/resource"
)

func (h resourceHandler) createChoices(r *web.Request) *web.Response {
	return h.choiceSearch(r, "", resource.Create)
}

func (h resourceHandler) editChoices(r *web.Request) *web.Response {
	return h.choiceSearch(r, r.PathValue("id"), resource.Update)
}

func (h resourceHandler) choiceSearch(r *web.Request, id string, op resource.Operation) *web.Response {
	params, err := url.ParseQuery(r.URL.RawQuery)
	keys := params["choice"]
	if err != nil || len(keys) != 1 || len(params["q"]) > 1 {
		return web.Abort(http.StatusBadRequest)
	}
	choices, err := h.resource.SearchChoices(r.Context(), id, op, keys[0], params.Get("q"))
	if err != nil {
		return h.resourceError(r, err)
	}
	return web.JSON(map[string][]resource.Choice{"choices": choices}).WithHeader("Cache-Control", "private, no-store")
}
