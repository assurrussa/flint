package flint

import (
	"net/http"
	"slices"
	"strings"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panelweb"
)

// Get declares a panel GET route. Use Renders for Inertia screens.
func Get(path string, handler web.Handler) Route {
	return Route{Method: http.MethodGet, Path: path, Handler: handler}
}

// Post declares a panel POST route handled by the application.
func Post(path string, handler web.Handler) Route {
	return Route{Method: http.MethodPost, Path: path, Handler: handler}
}

// Put declares a panel PUT route handled by the application.
func Put(path string, handler web.Handler) Route {
	return Route{Method: http.MethodPut, Path: path, Handler: handler}
}

// Patch declares a panel PATCH route handled by the application.
func Patch(path string, handler web.Handler) Route {
	return Route{Method: http.MethodPatch, Path: path, Handler: handler}
}

// Delete declares a panel DELETE route handled by the application.
func Delete(path string, handler web.Handler) Route {
	return Route{Method: http.MethodDelete, Path: path, Handler: handler}
}

// Prefix returns copies of the routes under a static panel-relative path.
// A child path of "/" selects the prefix itself. Access stays on each route.
func Prefix(prefix string, routes ...Route) []Route {
	group := slices.Clone(routes)
	for i, route := range group {
		if !panelweb.ValidBasePath(prefix) || !strings.HasPrefix(route.Path, "/") {
			group[i].Path = "" // Reject the declaration when the panel starts.
			continue
		}
		group[i].Path = panelweb.URL(prefix, route.Path)
	}
	return group
}
