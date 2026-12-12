package crud

import (
	"net/http"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

// OpenRecord renders the normal index and its existing detail component, even
// if the selected record is no longer on the first page.
func OpenRecord(r *web.Request, resources map[string]laravelmodel.Compiled, key, id string) *web.Response {
	source := resources[key]
	if source == nil {
		return web.Abort(http.StatusNotFound)
	}
	h := handlerFor(source, resources, source.Definition(), "/"+key)
	rows, err := laravelmodel.NavigationRecords(r, source, "", []string{id})
	if err != nil {
		return h.resourceError(r, err)
	}
	if len(rows) != 1 || rows[0].ID != id {
		return h.resourceError(r, resource.ErrNotFound)
	}
	h.focused = &rows[0]
	return h.index(r)
}
