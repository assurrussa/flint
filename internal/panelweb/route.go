package panelweb

import (
	"slices"
	"strings"

	"go.laravel.com/web"
)

// Name registers the route with Laravel for urls.Route and web.RedirectRoute.
// Names are application-wide. Flint reserves the "flint." prefix.
func (r Route) Name(name string) Route {
	if r.name != "" || name == "" || strings.HasPrefix(name, "flint.") || strings.ContainsAny(name, " \t\r\n") {
		r.problem = "invalid, repeated or reserved route name"
	}
	r.name = name
	return r
}

// RouteName returns the name chosen by the host or an empty string for an automatic name.
func RouteName(r Route) string { return r.name }

// Can requires an Access permission on direct requests and in navigation.
// Multiple requirements are cumulative.
func (r Route) Can(permission string) Route {
	r.requiresPermission = true
	if permission == "" {
		r.problem = "requires a nonempty permission"
	}
	if r.Permission == "" {
		r.Permission = permission
	} else if r.Permission != permission && !slices.Contains(r.additional, permission) {
		r.additional = append(slices.Clip(r.additional), permission)
	}
	return r
}

// AdditionalPermissions returns any further keys to register with Access.
func AdditionalPermissions(r Route) []string { return r.additional }

// CheckRouteAccess applies the same permission set and policy to both a
// direct request and the corresponding navigation entry.
func CheckRouteAccess(req *web.Request, r Route) error {
	for _, permission := range r.additional {
		if err := CheckAccess(req, permission, nil); err != nil {
			return err
		}
	}
	return CheckAccess(req, r.Permission, r.Authorize)
}

// Policy requires a host check for the route and its navigation. Each check
// must allow the request. Return resource.ErrForbidden to deny access.
func (r Route) Policy(check func(*web.Request) error) Route {
	if check == nil {
		r.problem = "requires a non-nil policy"
		return r
	}
	if previous := r.Authorize; previous != nil {
		r.Authorize = func(req *web.Request) error {
			if err := previous(req); err != nil {
				return err
			}
			return check(req)
		}
	} else {
		r.Authorize = check
	}
	return r
}

// WithMiddleware appends Laravel middleware after the module's middleware.
func (r Route) WithMiddleware(guards ...web.Middleware) Route {
	r.Middleware = slices.Concat(r.Middleware, guards)
	return r
}

// API serves a handler response without assembling an Inertia document,
// navigation or shared props. Admission, authorization and CSRF still apply.
func (r Route) API() Route { return APIRoute(r) }

// Renders declares the Inertia component required by this handler.
func (r Route) Renders(component string) Route {
	if strings.TrimSpace(component) == "" || r.Page != "" {
		r.problem = "requires one nonempty component"
	}
	r.Page = component
	return r
}

// WithNavigation describes a GET page and its navigation in one declaration.
// The route supplies the path and access policy. Parent defaults to home.
func (r Route) WithNavigation(item Navigation) Route {
	r.navigation = &item
	return r
}

// Menu adds the GET route to the sidebar and breadcrumb hierarchy.
func (r Route) Menu(id, title string) Route {
	return r.WithNavigation(Navigation{ID: id, Title: title})
}

// Child adds a hidden destination under parent with its own access policy.
func (r Route) Child(parent, id, title string) Route {
	return r.WithNavigation(Navigation{Parent: parent, ID: id, Title: title, Hidden: true})
}

// Under places a menu entry under an existing group or destination.
// A parent controls placement only.
func (r Route) Under(parent string) Route {
	if r.navigation == nil || parent == "" {
		r.problem = "Under requires a menu entry and a parent"
		return r
	}
	item := *r.navigation
	item.Parent = parent
	return r.WithNavigation(item)
}

// Icon sets the sidebar icon for a visible menu entry.
func (r Route) Icon(icon string) Route {
	if r.navigation == nil || r.navigation.Hidden || icon == "" {
		r.problem = "Icon requires a visible menu entry and an icon"
		return r
	}
	item := *r.navigation
	item.Icon = icon
	return r.WithNavigation(item)
}

// RouteNavigation exposes an inline declaration to the panel registry.
func RouteNavigation(r Route) *Navigation { return r.navigation }

// RouteProblem reports declaration errors when the panel starts.
func RouteProblem(r Route) string {
	if r.requiresPermission && r.Permission == "" {
		return "requires a nonempty permission"
	}
	return r.problem
}
