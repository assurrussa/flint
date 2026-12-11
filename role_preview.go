package flint

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

const (
	// AccessPreview grants entry to the read-only role preview.
	AccessPreview    = "access.preview"
	rolePreviewPath  = "/access/preview"
	roleViewPath     = rolePreviewPath + "/view"
	previewRoutePath = roleViewPath + "/{flintPreviewRole}/{flintPreviewReturn}"
)

// RolePreview installs read-only views of the ordinary panel without changing
// the viewer's identity. It requires AccessConfig and a Profile module for
// the account-menu entry.
func RolePreview() Module {
	module := Module{
		ID:     "flint.role-preview",
		Routes: []Route{{Method: http.MethodGet, Path: rolePreviewPath, Permission: AccessPreview, Handler: serveRolePreview}},
		Share: func(r *web.Request, state *PanelState) error {
			if path := PanelURL(r, rolePreviewPath); r.URL.Path != path {
				if _, err := rolePreviewAccess(r); err == nil {
					state.Props["rolePreviewUrl"] = path
				}
			}
			return nil
		},
	}
	panelweb.SetRouteExtension(&module, rolePreviewRoutes)
	return module
}

func rolePreviewRoutes(sources []panelweb.RouteSource) ([]panelweb.DerivedRoute, error) {
	var routes []panelweb.DerivedRoute
	documents := make(map[string]bool)
	for _, source := range sources {
		if source.Path == roleViewPath || strings.HasPrefix(source.Path, roleViewPath+"/") {
			return nil, fmt.Errorf("route %q overlaps the role preview namespace", source.Path)
		}
		if source.ReadOnlyView && source.Method != http.MethodGet {
			return nil, fmt.Errorf("only GET routes may opt into preview: %q", source.Path)
		}
		if source.Method != http.MethodGet || (!source.ReadOnlyView && source.Path != "/") {
			continue
		}
		documents[source.Path] = true
		routes = append(routes, rolePreviewRoute(source, documents))
	}
	for _, method := range []string{
		http.MethodGet, http.MethodOptions, http.MethodPost, http.MethodPatch,
		http.MethodPut, http.MethodDelete, http.MethodConnect, http.MethodTrace,
	} {
		routes = append(routes, panelweb.DerivedRoute{Route: Route{
			Method: method, Path: roleViewPath + "/{rolePreviewRemainder...}",
			Handler: func(r *web.Request) *web.Response {
				if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
					return web.Abort(http.StatusNotFound)
				}
				return web.Abort(http.StatusForbidden)
			},
		}})
	}
	return routes, nil
}

func rolePreviewRoute(source panelweb.RouteSource, documents map[string]bool) panelweb.DerivedRoute {
	path := previewRoutePath
	if source.Path != "/" {
		path += source.Path
	}
	handler := source.Handler
	if source.Path == "/" {
		page := source.Page
		if page != "Flint/Dashboard" {
			page = rootPage
		}
		handler = func(*web.Request) *web.Response { return inertia.Render(page) }
	}
	route := Route{
		Method: http.MethodGet, Path: path, Destination: source.Destination,
		Handler: handler, Permission: source.Permission,
		Authorize: func(r *web.Request) error {
			if check := source.Navigation.Authorize; check != nil {
				if err := check(r); err != nil {
					return err
				}
			}
			if check := source.Authorize; check != nil {
				return check(r)
			}
			return nil
		},
	}
	if panelweb.IsFileRoute(source.Route) {
		file := panelweb.FileRoute(path, handler, false)
		file.Destination, file.Permission, file.Authorize = route.Destination, route.Permission, route.Authorize
		route = file
	}
	panelweb.PrepareRoute(&route, func(r *web.Request, safeReturn func(string) string) (*web.Request, *web.Response) {
		view, err := bindRolePreview(r, safeReturn, documents)
		if err != nil {
			return r, readViewFailure(err)
		}
		matched := view.Route()
		matched.Name = source.Name
		view.SetRoute(matched)
		return view, nil
	})
	return panelweb.DerivedRoute{Route: route, Document: source.Document}
}

func rolePreviewAccess(r *web.Request) (accessDecision, error) {
	decision, err := rolePreviewGrant(r)
	if err != nil {
		return accessDecision{}, err
	}
	if err := decision.Check(r.Context(), AccessPreview); err != nil {
		return accessDecision{}, err
	}
	return decision, nil
}

func rolePreviewGrant(r *web.Request) (accessDecision, error) {
	decision, ok := accesscheck.From(r.Context()).(accessDecision)
	if !ok {
		return accessDecision{}, resource.ErrForbidden
	}
	// Entry is a local, global Flint grant. The entire view uses the same
	// indexed generation as this check, not a second source read.
	allowed, err := decision.view.Allows(AccessPreview)
	if err != nil {
		return accessDecision{}, err
	}
	if !allowed && !decision.view.index.Superuser(decision.principal) {
		return accessDecision{}, resource.ErrForbidden
	}
	return decision, nil
}

func serveRolePreview(r *web.Request) *web.Response {
	// The registered route already ran Check(AccessPreview).
	decision, err := rolePreviewGrant(r)
	if err != nil {
		return readViewFailure(err)
	}
	id := r.URL.Query().Get("role")
	if id == "" && r.ExpectsJSON() {
		return web.JSON(map[string][]rbac.RoleRef{"roles": decision.view.index.Roles()})
	}
	role, ok := decision.view.index.Role(id)
	if !ok {
		return web.Abort(http.StatusNotFound)
	}
	if r.ExpectsJSON() {
		return web.JSON(map[string]rbac.RoleRef{"role": role})
	}
	target := r.URL.Query().Get("return_to")
	if len(target) > 2048 || target == "" {
		target = PanelURL(r, "/")
	}
	return web.Redirect(roleViewBase(r, role.ID, base64.RawURLEncoding.EncodeToString([]byte(target))))
}

func roleViewBase(r *web.Request, role, encodedReturn string) string {
	return PanelURL(r, roleViewPath+"/"+role+"/"+encodedReturn)
}

func bindRolePreview(r *web.Request, safeReturn func(string) string, documents map[string]bool) (*web.Request, error) {
	decision, err := rolePreviewAccess(r)
	if err != nil {
		return r, err
	}
	role, ok := decision.view.index.Role(r.PathValue("flintPreviewRole"))
	if !ok {
		return r, resource.ErrNotFound
	}
	rawReturn := r.PathValue("flintPreviewReturn")
	if len(rawReturn) > 2740 {
		return r, resource.ErrNotFound
	}
	back, err := base64.RawURLEncoding.DecodeString(rawReturn)
	if err != nil {
		return r, resource.ErrNotFound
	}
	target := safeReturn(string(back))
	if target == "" || strings.HasPrefix(target, PanelURL(r, rolePreviewPath)) {
		target = PanelURL(r, "/")
	}

	// Narrow, never replace, the real viewer's grants and record scopes.
	// External, user-dependent policies cannot be replayed as a bare role.
	viewer := decision
	decision.mutationDenied = true
	decision.limitPermission = func(key string) bool {
		return viewer.view.index.RoleAllows(role.ID, key) &&
			viewer.delegated[key] == nil && viewer.businessPolicy(key) == nil
	}
	ctx := accesscheck.Bind(r.Context(), decision)
	ctx = panelweb.WithBasePath(ctx, roleViewBase(r, role.ID, rawReturn))
	previewBase := panelweb.BasePath(ctx)
	ctx = panelweb.WithPresentation(ctx, panelweb.Presentation{
		Document: func(path string) bool { return documents[path] },
		Module:   func(module Module) bool { return module.ShareReadOnly },
		Slot:     func(slot Slot) bool { return slot.ShowReadOnly },
		Setting: func(setting Setting) bool {
			return setting.ShowReadOnly && setting.URL == ""
		},
		Props: func(language string, props inertia.Props) {
			label, exit := "Role preview", "Exit preview"
			if language == "ru" {
				label, exit = "Режим просмотра ролей", "Выйти из предпросмотра"
			}
			props["layoutNotice"] = map[string]string{
				"text": label + ": " + role.Name, "linkUrl": target, "linkLabel": exit,
			}
			props["dashboardUrl"] = previewBase
			props["homeUrl"] = ""
		},
	})
	return r.WithContext(ctx), nil
}

func readViewFailure(err error) *web.Response {
	if errors.Is(err, resource.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	if isPolicyDenial(err) {
		return web.Abort(http.StatusForbidden)
	}
	return web.Abort(http.StatusServiceUnavailable)
}
