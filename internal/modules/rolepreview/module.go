// Package rolepreview projects explicitly declared routes under a restricted access decision.
package rolepreview

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/locale"
	"github.com/assurrussa/flint/internal/modules/access"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

type safeMiddleware struct{ web.Middleware }

// AllowInPreview marks one read-only guard for use on both mounts.
func AllowInPreview(mw web.Middleware) web.Middleware {
	if panelweb.NilMiddleware(mw) {
		return nil
	}
	return safeMiddleware{mw}
}

func unsafeMiddleware(mw web.Middleware) bool {
	_, ok := mw.(safeMiddleware)
	return !ok
}

const (
	// AccessPreview grants entry to the read-only role preview.
	AccessPreview    = "access.preview"
	rolePreviewPath  = "/access/preview"
	roleViewPath     = rolePreviewPath + "/view"
	previewRoutePath = roleViewPath + "/{flintPreviewRole}/{flintPreviewReturn}"
)

// New installs read-only views of the ordinary panel without changing
// the viewer's identity. It requires AccessConfig and a Profile module for
// the account-menu entry.
func New() panelweb.Module {
	module := panelweb.Module{
		ID:     "flint.role-preview",
		Routes: []panelweb.Route{{Method: http.MethodGet, Path: rolePreviewPath, Permission: AccessPreview, Handler: serveRolePreview}},
		Share: func(r *web.Request, state *panelweb.PanelState) error {
			if path := panelweb.URL(panelweb.BasePath(r.Context()), rolePreviewPath); r.URL.Path != path {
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
		if slices.ContainsFunc(source.Middleware, unsafeMiddleware) {
			// Never execute unmarked callbacks or serve a page without its
			// guards. Keep a forbidden landing page with an exit link.
			if source.Path != "/" {
				continue
			}
			source.Middleware = nil
			source.Authorize = func(*web.Request) error { return resource.ErrForbidden }
		}
		documents[source.Path] = true
		routes = append(routes, rolePreviewRoute(source, documents))
	}
	for _, method := range []string{
		http.MethodGet, http.MethodOptions, http.MethodPost, http.MethodPatch,
		http.MethodPut, http.MethodDelete, http.MethodConnect, http.MethodTrace,
	} {
		routes = append(routes, panelweb.DerivedRoute{Route: panelweb.Route{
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
			page = panelweb.RootPage
		}
		handler = func(*web.Request) *web.Response { return inertia.Render(page) }
	}
	// Reuse the compiled route, including its feature, middleware and
	// response mode. The restricted view only adds checks.
	route := source.Route
	route.Path, route.Handler, route.ReadOnlyView = path, handler, false
	if check := source.Navigation.Authorize; check != nil {
		route.Authorize = func(r *web.Request) error {
			if err := check(r); err != nil {
				return err
			}
			if source.Authorize != nil {
				return source.Authorize(r)
			}
			return nil
		}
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

func rolePreviewAccess(r *web.Request) (access.Decision, error) {
	decision, err := rolePreviewGrant(r)
	if err != nil {
		return access.Decision{}, err
	}
	if err := decision.Check(r.Context(), AccessPreview); err != nil {
		return access.Decision{}, err
	}
	return decision, nil
}

func rolePreviewGrant(r *web.Request) (access.Decision, error) {
	decision, ok := accesscheck.From(r.Context()).(access.Decision)
	if !ok {
		return access.Decision{}, resource.ErrForbidden
	}
	// Entry is a local, global Flint grant. The entire view uses the same
	// indexed generation as this check, not a second source read.
	allowed, err := decision.AllowsSnapshot(AccessPreview)
	if err != nil {
		return access.Decision{}, err
	}
	if !allowed && !decision.IsSuperuser() {
		return access.Decision{}, resource.ErrForbidden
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
		return web.JSON(map[string][]rbac.RoleRef{"roles": decision.Roles()})
	}
	role, ok := decision.Role(id)
	if !ok {
		return web.Abort(http.StatusNotFound)
	}
	if r.ExpectsJSON() {
		return web.JSON(map[string]rbac.RoleRef{"role": role})
	}
	target := r.URL.Query().Get("return_to")
	if len(target) > 2048 || target == "" {
		target = panelweb.URL(panelweb.BasePath(r.Context()), "/")
	}
	return web.Redirect(roleViewBase(r, role.ID, base64.RawURLEncoding.EncodeToString([]byte(target))))
}

func roleViewBase(r *web.Request, role, encodedReturn string) string {
	return panelweb.URL(panelweb.BasePath(r.Context()), roleViewPath+"/"+role+"/"+encodedReturn)
}

func bindRolePreview(r *web.Request, safeReturn func(string) string, documents map[string]bool) (*web.Request, error) {
	decision, err := rolePreviewAccess(r)
	if err != nil {
		return r, err
	}
	role, ok := decision.Role(r.PathValue("flintPreviewRole"))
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
	if target == "" || strings.HasPrefix(target, panelweb.URL(panelweb.BasePath(r.Context()), rolePreviewPath)) {
		target = panelweb.URL(panelweb.BasePath(r.Context()), "/")
	}

	// Narrow, never replace, the real viewer's grants and record scopes.
	// External, user-dependent policies cannot be replayed as a bare role.
	viewer := decision
	decision = viewer.Narrow(func(key string) bool { return viewer.RoleAllowsStatic(role.ID, key) })
	ctx := accesscheck.Bind(r.Context(), decision)
	ctx = panelweb.WithBasePath(ctx, roleViewBase(r, role.ID, rawReturn))
	previewBase := panelweb.BasePath(ctx)
	ctx = panelweb.WithPresentation(ctx, panelweb.Presentation{
		Document: func(path string) bool { return documents[path] },
		Module:   func(module panelweb.Module) bool { return module.ShareReadOnly },
		Slot:     func(slot panelweb.Slot) bool { return slot.ShowReadOnly },
		Setting: func(setting panelweb.Setting) bool {
			return setting.ShowReadOnly && setting.URL == ""
		},
		Props: func(language string, props inertia.Props) {
			label, exit := "Role preview", "Exit preview"
			if locale.Base(language) == "ru" {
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
	if accesscheck.IsPolicyDenial(err) {
		return web.Abort(http.StatusForbidden)
	}
	return web.Abort(http.StatusServiceUnavailable)
}
