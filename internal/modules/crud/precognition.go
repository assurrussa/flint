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
		policy, ok := h.resource.(laravelmodel.Precognitive)
		if !ok {
			return web.Abort(http.StatusForbidden)
		}
		ctx, err := policy.PrecognitionFieldContext(db.Writer(r.Context()), op, r.PathValue("id"), field.Key)
		if err != nil {
			return h.resourceError(r, err)
		}
		var input laravelmodel.LiveText
		if err := r.WithContext(ctx).ValidateInto(&input, input.RulesFor(field)); err != nil {
			return web.Fail(err)
		}
		return web.Abort(http.StatusBadRequest)
	}
}
