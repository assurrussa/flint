package crud

import (
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

// List state is an optional hint. A stale or malformed selection must not
// prevent opening a record or turn a committed write into a failed visit.
func (h resourceHandler) formSelection(r *web.Request) resource.Query {
	if r.URL.RawQuery == "" {
		return resource.Query{}
	}
	query, err := listQuery(r)
	if err != nil {
		return resource.Query{}
	}
	if scoped, ok := h.fieldScoped(); ok && scoped.HasFieldPolicy() {
		if scoped.ValidateListQueryFor(r, query) != nil {
			return resource.Query{}
		}
		return query
	}
	if h.resource.ValidateListQuery(query) != nil {
		return resource.Query{}
	}
	return query
}

func (h resourceHandler) listLocation(r *web.Request) string {
	return panelweb.ListLocation(h.collectionURL(r), h.formSelection(r))
}
