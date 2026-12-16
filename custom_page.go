package flint

import (
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panelweb"
)

// PageOptions declares an application screen and its optional API. ID names
// both the module and the navigation destination. All paths are panel-relative.
type PageOptions = panelweb.PageOptions

// Load adapts a typed loader func(*web.Request) (T, error) to [PageOptions].Load.
func Load[T any](fn func(*web.Request) (T, error)) func(*web.Request) (any, error) {
	return panelweb.Load(fn)
}

// PageWith registers one Inertia screen with a strongly typed loader func(*web.Request) (T, error).
func PageWith[T any](options PageOptions, load func(*web.Request) (T, error)) Module {
	return panelweb.PageWith(options, load)
}

// Page registers one Inertia screen, with no CRUD or model dependencies.
// Use Module with Route.WithNavigation directly for custom response handling.
func Page(options PageOptions) Module {
	return panelweb.Page(options)
}
