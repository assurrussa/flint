package crud

import (
	"strconv"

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
	if err != nil || h.resource.ValidateListQuery(query) != nil {
		return resource.Query{}
	}
	return query
}

// Rebuild from the resource's list parameters, never a caller-supplied URL.
// Keep the current position, not the links to the next or previous page.
func formQuery(query resource.Query) string {
	base := panelweb.ListPageURL("", query, query.PageSize)
	if query.Cursor == "" && query.Page <= 1 {
		return base.RawQuery
	}
	params := base.Query()
	if query.Cursor != "" {
		params.Set("cursor", query.Cursor)
	} else {
		params.Set("page", strconv.Itoa(query.Page))
	}
	return params.Encode()
}

func withSelection(path string, query resource.Query) string {
	if selection := formQuery(query); selection != "" {
		return path + "?" + selection
	}
	return path
}

func (h resourceHandler) listLocation(r *web.Request) string {
	return withSelection(h.collectionURL(r), h.formSelection(r))
}
