package flint

import (
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/modules/modelfields"
)

// ModelFieldsView is the permission registered for the model field map with Access.
const ModelFieldsView = modelfields.View

// ModelFields installs an optional read-only diagnostic page. Authorize must
// explicitly permit disclosure of a resource's storage metadata. The ordinary
// CRUD policy grants no such access. With Access, check Can(r, ModelFieldsView).
func ModelFields(authorize func(r *web.Request, resource string) bool) Module {
	return modelfields.New(authorize, func(r *web.Request) map[string]laravelmodel.Compiled {
		p := From(r)
		if p.accessService().Superseded(r.Context()) {
			return nil
		}
		return p.operations.Load().resources
	})
}
