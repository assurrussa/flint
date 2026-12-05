package flint

import (
	"context"
	"encoding/base64"
	"net/http"
	"strings"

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
		ID:            "flint.role-preview",
		Routes:        []Route{{Method: http.MethodGet, Path: rolePreviewPath, Permission: AccessPreview, Handler: serveRolePreview}},
		ShareReadOnly: true,
		Share: func(r *web.Request, state *PanelState) error {
			if entry, ok := r.Context().Value(rolePickerKey{}).(rolePicker); ok {
				state.Props["rolePreviewUrl"] = entry.endpoint
				state.Props["rolePreviewReturn"] = entry.returnTo
				return nil
			}
			if path := PanelURL(r, rolePreviewPath); r.URL.Path != path {
				if _, err := rolePreviewAccess(r); err == nil {
					state.Props["rolePreviewUrl"] = path
				}
			}
			return nil
		},
	}
	panelweb.SetReadView(&module, panelweb.ReadView{
		Namespace: roleViewPath, Pattern: previewRoutePath, Bind: bindRolePreview,
	})
	return module
}

type (
	rolePickerKey struct{}
	rolePicker    struct{ endpoint, returnTo string }
)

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

func bindRolePreview(r *web.Request, safeReturn func(string) string) (*web.Request, error) {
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
	decision.limitPermission = func(key string) bool {
		return viewer.view.index.RoleAllows(role.ID, key) &&
			viewer.delegated[key] == nil && viewer.businessPolicy(key) == nil
	}
	ctx := accesscheck.Bind(r.Context(), decision)
	ctx = context.WithValue(ctx, rolePickerKey{}, rolePicker{endpoint: PanelURL(r, rolePreviewPath), returnTo: target})
	ctx = panelweb.WithBasePath(ctx, roleViewBase(r, role.ID, rawReturn))
	ctx = panelweb.WithLayoutNotice(ctx, func(language string) panelweb.LayoutNotice {
		label, exit, change := "Preview as", "Exit preview", "Change role"
		if language == "ru" {
			label, exit, change = "Просмотр как", "Выйти из предпросмотра", "Сменить роль"
		}
		return panelweb.LayoutNotice{Text: label + ": " + role.Name, LinkURL: target, LinkLabel: exit, ActionLabel: change}
	})
	return r.WithContext(ctx), nil
}
