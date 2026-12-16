package crud

import (
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

func (h resourceHandler) precognition(op resource.Operation) web.Handler {
	allowed := make(map[string]resource.Field)
	for _, f := range h.resource.Definition().Fields {
		if f.Precognitive && ((op == resource.Create && f.Create) || (op == resource.Update && f.Update)) {
			allowed[f.Key] = f
		}
	}
	if len(allowed) == 0 {
		return nil
	}
	return func(r *web.Request) *web.Response {
		field, ok := allowed[r.URL.Query().Get("field")]
		if !ok {
			return web.Abort(http.StatusNotFound)
		}
		// Apply the edit policy without projecting private media or relation choices.
		ctx := db.Writer(r.Context())
		var err error
		if op == resource.Create {
			err = h.resource.Authorize(ctx, op)
		} else if policy, ok := h.resource.(laravelmodel.EditAuthorizer); ok {
			err = policy.AuthorizeEditRow(ctx, r.PathValue("id"))
		} else {
			return web.Abort(http.StatusForbidden)
		}
		if err != nil {
			return h.resourceError(r, err)
		}
		var input laravelmodel.LiveText
		if err := r.ValidateInto(&input, input.RulesFor(field)); err != nil {
			return web.Fail(err)
		}
		return web.Abort(http.StatusBadRequest)
	}
}
