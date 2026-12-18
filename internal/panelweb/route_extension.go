package panelweb

import (
	"net/http"
	"reflect"

	"go.laravel.com/web"
)

// NilMiddleware also detects typed nil middleware in an interface.
func NilMiddleware(mw web.Middleware) bool {
	if mw == nil {
		return true
	}
	v := reflect.ValueOf(mw)
	return (v.Kind() == reflect.Pointer || v.Kind() == reflect.Func) && v.IsNil()
}

// FileRoute serves authorized bytes without building the Inertia document.
// The handler still checks record and field access before reading storage.
func FileRoute(path string, handler web.Handler, readOnlyView bool) Route {
	return Route{Method: http.MethodGet, Path: path, Handler: handler, ReadOnlyView: readOnlyView, binary: true}
}

func IsFileRoute(route Route) bool { return route.binary }

// APIRoute keeps the panel's authentication, policies and CSRF middleware
// without running navigation, shared props or Inertia for a data endpoint.
func APIRoute(route Route) Route {
	route.api = true
	return route
}

func IsAPIRoute(route Route) bool { return route.api }

// UploadRoute receives one bounded multipart file and a small set of controls.
func UploadRoute(path string, handler web.Handler, maxBytes int64) Route {
	return Route{Method: http.MethodPost, Path: path, Handler: handler, uploadLimit: maxBytes}
}

func IsUploadRoute(route Route) bool { return route.uploadLimit > 0 }

// UploadFormOverhead reserves space for multipart headers and form fields.
const UploadFormOverhead = 64 << 10

// LimitUpload narrows host limits before session/CSRF middleware or Laravel reads the body.
func LimitUpload(r *web.Request, route Route) {
	if route.uploadLimit == 0 {
		return
	}
	limits := r.Limits()
	if budget := route.uploadLimit + UploadFormOverhead; limits.Uploads < 0 || limits.Uploads > budget {
		limits.Uploads = budget
	}
	if limits.Body < 0 || limits.Body > 16<<10 {
		limits.Body = 16 << 10
	}
	if limits.Files < 0 || limits.Files > 1 {
		limits.Files = 1
	}
	if limits.Fields < 0 || limits.Fields > 3 {
		limits.Fields = 3
	}
	r.SetLimits(limits)
}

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

// DeriveDocument reuses the source route's page, navigation and admission
// policy. A replacement handler does not inherit the source's opt-in to
// restricted views.
func (source RouteSource) DeriveDocument(path string, handler web.Handler) DerivedRoute {
	route := source.Route
	route.Path, route.Handler, route.ReadOnlyView = path, handler, false
	return DerivedRoute{Route: route, Document: true}
}
