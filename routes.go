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

// GetGrid declares a GET handler that renders the built-in grid page.
func GetGrid(path string, handler web.Handler) Route {
	return Get(path, handler).Renders(GridPage)
}

// GetForm declares a GET handler that renders the built-in form page.
// Register the write handler separately with Post, Put or Patch.
func GetForm(path string, handler web.Handler) Route {
	return Get(path, handler).Renders(FormPage)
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

// Inertia declares a static GET page. Use Get(...).Renders(...) when
// the application handler needs to supply props.
func Inertia(path, component string) Route {
	return Get(path, nil).Renders(component)
}

// MenuGroup declares a sidebar heading. It appears only when it has
// visible children. Use Menu(...).Under(id) to add a link.
func MenuGroup(id, title string) Navigation {
	return Navigation{ID: id, Title: title, Parent: HomeDestination, Group: true}
}

// Routes is a slice of panel routes. Group methods return copies so a base
// declaration can be reused. Group access requirements and route checks add up.
type Routes []Route

// Can requires permission on every route, including routes with their own permissions.
func (routes Routes) Can(permission string) Routes {
	group := slices.Clone(routes)
	for i, route := range group {
		group[i] = route.Can(permission)
	}
	return group
}

// Policy checks the whole group before any route-specific host policy.
func (routes Routes) Policy(check func(*web.Request) error) Routes {
	group := slices.Clone(routes)
	for i, route := range group {
		group[i].Authorize = nil
		group[i] = group[i].Policy(check)
		if route.Authorize != nil {
			group[i] = group[i].Policy(route.Authorize)
		}
	}
	return group
}

// Prefix returns copies of the routes under a static panel-relative path.
// A child path of "/" selects the prefix itself. Access stays on each route.
func Prefix(prefix string, routes ...Route) Routes {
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
