package flint

import (
	"net/http"
	"strings"

	"go.laravel.com/urls"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/form"
	"github.com/assurrussa/flint/internal/panelweb"
)

type panelRoutesKey struct{}

// RouteTarget is a named panel endpoint resolved for the current request.
// It generates links, not permissions. Check access before offering a link
// and authorize the request independently in the application.
type RouteTarget struct {
	request *web.Request
	method  string
	path    string
}

// To resolves a route declared with Name, using the same parameters as
// Laravel's urls.Route. Only names registered by this panel are accepted.
// A missing route or invalid parameter produces an empty Path and URL.
func To(r *web.Request, name string, params ...any) RouteTarget {
	h, _ := r.Context().Value(panelRoutesKey{}).(*panelHandler)
	if h == nil || name == "" {
		return RouteTarget{}
	}
	route, ok := h.registry.RoutesByName[name]
	if !ok || panelweb.RouteName(route.Route) != name {
		return RouteTarget{}
	}
	link, err := urls.Route(r, name, params...)
	if err != nil {
		return RouteTarget{}
	}
	// Remove the original mount once. The request's presentation can have
	// a different base. Never pass the Laravel origin to a panel renderer.
	root := strings.TrimSuffix(urls.To(r, "/"), "/") + strings.TrimSuffix(h.config.BasePath, "/")
	path, ok := strings.CutPrefix(link, root)
	if !ok || !viewPath(path) {
		return RouteTarget{}
	}
	if route.Method == http.MethodGet {
		current := h.registry.RoutesByName[r.Route().Name]
		if current.Destination != "" && h.registry.NavByID[route.Destination].Parent == current.Destination {
			path = panelweb.CarryQuery(r, current.Route, path)
		}
	}
	return RouteTarget{request: r, method: route.Method, path: path}
}

// Path returns the panel-relative path, including any query string.
// Write targets are unavailable in a read-only request.
func (t RouteTarget) Path() string {
	if t.request == nil || t.method == http.MethodGet {
		return t.path
	}
	return panelweb.MutationURL(t.request.Context(), t.path)
}

// URL returns a link under the current panel base for a custom page or redirect.
func (t RouteTarget) URL() string {
	path := t.Path()
	if path == "" {
		return ""
	}
	return PanelURL(t.request, path)
}

// Action uses the route's HTTP method for a grid link or row command.
// RenderGrid rejects unresolved targets and omits read-only writes.
func (t RouteTarget) Action(key, label string) GridAction {
	action := GridAction{Key: key, Label: label, Path: t.path}
	if t.method != http.MethodGet {
		action.Method = t.method
	}
	return action
}

// RenderForm uses the named route's HTTP method and path for the form.
func (t RouteTarget) RenderForm(f form.Form) *web.Response {
	if t.request == nil {
		return web.Abort(http.StatusInternalServerError)
	}
	return RenderForm(t.request, t.method, t.path, f)
}
