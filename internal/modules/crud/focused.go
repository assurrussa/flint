package crud

import (
	"net/http"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/laravelmodel"
)

// OpenRecord renders the normal index and its existing detail component, even
// if the selected record is no longer on the first page.
func OpenRecord(r *web.Request, resources map[string]laravelmodel.Compiled, key, id string) *web.Response {
	source := resources[key]
	if source == nil {
		return web.Abort(http.StatusNotFound)
	}
	h := handlerFor(source, resources, source.Definition(), "/"+key)
	record, err := source.FocusedRecord(r, id)
	if err != nil {
		return h.resourceError(r, err)
	}
	h.focused = &record
	return h.index(r)
}
