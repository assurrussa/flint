package panelweb

import "go.laravel.com/web"

// RouteSource is an immutable route declaration presented to module extensions.
type RouteSource struct {
	Route
	Name       string
	Navigation Navigation
	Document   bool
}

// DerivedRoute carries the session classification of a route contribution.
type DerivedRoute struct {
	Route
	Document bool
}

// RouteExtension contributes ordinary routes after the base declarations
// (including generated settings paths) have been collected.
type RouteExtension func([]RouteSource) ([]DerivedRoute, error)

func SetRouteExtension(module *Module, extend RouteExtension) { module.extendRoutes = extend }
func ModuleRouteExtension(module Module) RouteExtension       { return module.extendRoutes }

// PrepareRoute attaches a request-local policy after ordinary panel admission.
// The endpoint still uses standard route authorization and rendering.
func PrepareRoute(route *Route, prepare func(*web.Request, func(string) string) (*web.Request, *web.Response)) {
	route.prepare = prepare
}

func RoutePreparation(route Route) func(*web.Request, func(string) string) (*web.Request, *web.Response) {
	return route.prepare
}
