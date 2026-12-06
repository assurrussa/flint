package crud

import (
	"go.laravel.com/web"

	"github.com/assurrussa/flint/resource"
)

func (h resourceHandler) tryChoiceSearch(r *web.Request, id string, op resource.Operation) *web.Response {
	params := r.URL.Query()
	keys, ok := params["choice"]
	if !ok {
		return nil
	}
	if len(keys) != 1 || len(params["q"]) > 1 {
		return h.resourceError(r, resource.ErrInvalidQuery)
	}
	options, err := h.resource.SearchChoices(r.Context(), id, op, keys[0], params.Get("q"))
	if err != nil {
		return h.resourceError(r, err)
	}
	return web.JSON(map[string]any{"choices": options}).WithHeader("Cache-Control", "private, no-store")
}
