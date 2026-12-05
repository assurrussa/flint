package flint

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

const (
	// AccessPreview grants entry to the read-only role preview.
	AccessPreview      = "access.preview"
	rolePreviewID      = "flint.role-preview"
	rolePreviewPath    = "/access/preview"
	previewRoutePrefix = "flint.preview."
	previewRoutePath   = rolePreviewPath + "/view/{flintPreviewRole}/{flintPreviewReturn}"
)

// RolePreview installs read-only views of the ordinary panel without changing the viewer's identity.
// It requires AccessConfig and a Profile module for the account-menu entry.
func RolePreview() Module {
	return Module{
		ID:     rolePreviewID,
		Routes: []Route{{Method: http.MethodGet, Path: rolePreviewPath, Permission: AccessPreview, Handler: serveRolePreview}},
		Share: func(r *web.Request, state *PanelState) error {
			ctx := r.Context()
			if decision := accesscheck.From(ctx); decision != nil && decision.Check(ctx, AccessPreview) == nil {
				state.Props["rolePreviewUrl"] = PanelURL(r, rolePreviewPath)
			}
			return nil
		},
	}
}

type rolePreviewPanelKey struct{}

func rolePreviewPanel(r *web.Request) *panelHandler {
	h, _ := r.Context().Value(rolePreviewPanelKey{}).(*panelHandler)
	return h
}

type previewChoice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func serveRolePreview(r *web.Request) *web.Response {
	h := rolePreviewPanel(r)
	if h == nil {
		return web.Abort(http.StatusNotFound)
	}
	snapshot, _, err := h.panel.loadRolePreview(r.Context())
	if errors.Is(err, ErrAccessDenied) {
		return web.Abort(http.StatusForbidden)
	}
	if err != nil {
		return web.Abort(http.StatusServiceUnavailable)
	}
	id := r.URL.Query().Get("role")
	if id != "" {
		for _, role := range snapshot.Roles {
			if role.ID == id {
				if r.ExpectsJSON() {
					return web.JSON(map[string]any{"role": previewChoice{ID: role.ID, Name: role.Name}})
				}
				return h.startRolePreview(r, role.ID)
			}
		}
	} else if r.ExpectsJSON() {
		roles := make([]previewChoice, 0, len(snapshot.Roles))
		for _, role := range snapshot.Roles {
			roles = append(roles, previewChoice{ID: role.ID, Name: role.Name})
		}
		return web.JSON(map[string]any{"roles": roles})
	}
	return web.Abort(http.StatusNotFound)
}

// Recheck the viewer in the same committed catalogue used for the projection.
// This endpoint never runs the selected role's handlers or host policies.
func (p *Panel) loadRolePreview(ctx context.Context) (AccessSnapshot, *rbac.Index, error) {
	ctx, viewer, runtime, err := p.managementContext(ctx)
	if err != nil {
		return AccessSnapshot{}, nil, err
	}
	snapshot, err := runtime.source.Load(ctx)
	if err != nil {
		return AccessSnapshot{}, nil, err
	}
	index, err := rbac.NewIndex(snapshot)
	if err != nil {
		return AccessSnapshot{}, nil, err
	}
	if !index.Superuser(viewer) && !index.Allows(viewer, AccessPreview) {
		return AccessSnapshot{}, nil, ErrAccessDenied
	}
	return snapshot, index, nil
}

// registerPreviewViews publishes only declared read handlers under a separate
// namespace. Normal routes and authentication cookies are not replaced.
func (h *panelHandler) registerPreviewViews(router *routing.Router) {
	router.Get(previewRoutePath, func(*web.Request) *web.Response {
		root := h.registry.root
		if root != "Flint/Dashboard" {
			root = rootPage
		}
		return inertia.Render(root)
	}).Name(previewRoutePrefix + rootRouteName)
	for _, route := range h.registry.routes {
		switch route.Method {
		case http.MethodGet:
			if route.PreviewRead {
				router.Get(previewRoutePath+route.Path, route.Handler).Name(previewRoutePrefix + route.name)
			}
		case http.MethodPost, http.MethodPatch, http.MethodPut, http.MethodDelete:
			router.Match([]string{route.Method}, previewRoutePath+route.Path, denyPreviewWrite)
		}
	}
	router.Match([]string{http.MethodPost, http.MethodPatch, http.MethodPut, http.MethodDelete},
		previewRoutePath, denyPreviewWrite)
	// Do not fall through to a broader host catch-all for an unregistered
	// document or action inside this namespace.
	router.Match([]string{
		http.MethodGet, http.MethodOptions, http.MethodPost,
		http.MethodPatch, http.MethodPut, http.MethodDelete, http.MethodConnect, http.MethodTrace,
	},
		rolePreviewPath+"/view/{flintPreviewRemainder...}", func(r *web.Request) *web.Response {
			if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
				return web.Abort(http.StatusNotFound)
			}
			return denyPreviewWrite(r)
		})
}

func denyPreviewWrite(*web.Request) *web.Response { return web.Abort(http.StatusForbidden) }

func (h *panelHandler) previewReturn(raw string) string {
	safe := h.returnTarget(raw)
	if safe == "" || strings.HasPrefix(safe, h.url(rolePreviewPath)) {
		return h.url("/")
	}
	return safe
}

func (h *panelHandler) startRolePreview(r *web.Request, role string) *web.Response {
	target := base64.RawURLEncoding.EncodeToString([]byte(h.previewReturn(r.URL.Query().Get("return_to"))))
	return web.Redirect(h.previewBase(role, target))
}

func (h *panelHandler) previewBase(role, encodedReturn string) string {
	return h.url(rolePreviewPath + "/view/" + role + "/" + encodedReturn)
}

type (
	previewViewKey struct{}
	previewView    struct{ roleName, returnTo string }
)

func (h *panelHandler) authorizePreviewView(r *web.Request, next web.Next, authorized *bool) *web.Response {
	if err := h.panelAdmission(r); err != nil {
		return web.Abort(http.StatusForbidden)
	}
	probe := registeredRoute{Route: Route{Method: http.MethodGet, Path: rolePreviewPath}}
	r, err := h.bindWebAccess(r, probe)
	if err != nil {
		return h.previewFailure(err)
	}
	snapshot, index, err := h.panel.loadRolePreview(r.Context())
	if err != nil {
		return h.previewFailure(err)
	}
	r, err = h.bindPreviewView(r, snapshot, index)
	if err != nil {
		return h.previewFailure(err)
	}
	route := r.Route()
	route.Name = strings.TrimPrefix(route.Name, previewRoutePrefix)
	r.SetRoute(route)
	declared := h.registry.routesByName[route.Name]
	*authorized = true
	if err := h.previewRouteAccess(r, declared); err != nil {
		if !isPolicyDenial(err) {
			return h.previewFailure(err)
		}
		return h.render(r, denyPreviewWrite, true)
	}
	return h.render(r, next, true)
}

func (h *panelHandler) previewRouteAccess(r *web.Request, route registeredRoute) error {
	if err := routeAccess(r, route); err != nil {
		return err
	}
	// Navigation and direct URLs in the preview must use the same view policy.
	if policy := h.registry.navByID[route.Destination].Authorize; policy != nil {
		return policy(r)
	}
	return nil
}

func (h *panelHandler) previewFailure(err error) *web.Response {
	if errors.Is(err, resource.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	if isPolicyDenial(err) {
		return web.Abort(http.StatusForbidden)
	}
	return web.Abort(http.StatusServiceUnavailable)
}

func (h *panelHandler) bindPreviewView(r *web.Request, snapshot AccessSnapshot, index *rbac.Index) (*web.Request, error) {
	roleID := r.PathValue("flintPreviewRole")
	idx := slices.IndexFunc(snapshot.Roles, func(role AccessRole) bool { return role.ID == roleID })
	if idx < 0 {
		return r, resource.ErrNotFound
	}
	rawReturn := r.PathValue("flintPreviewReturn")
	if len(rawReturn) > 2740 {
		return r, resource.ErrNotFound
	}
	returnTo, err := base64.RawURLEncoding.DecodeString(rawReturn)
	if err != nil {
		return r, resource.ErrNotFound
	}
	viewer, ok := accesscheck.From(r.Context()).(accessDecision)
	if !ok || (!h.panel.hasCustomAdmission() && !index.Member(viewer.principal)) {
		return r, resource.ErrForbidden
	}
	viewer.view.index, viewer.view.available = index, true
	viewer.view.observation = AccessObservation{Generation: index.Generation(), ObservedAt: time.Now()}
	if limit := h.config.Access.MaxAge; limit > 0 {
		viewer.view.observation.ValidUntil = viewer.view.observation.ObservedAt.Add(limit)
	}
	role := snapshot.Roles[idx]
	decision := previewDecision{viewer: viewer, permissions: role.Permissions, snapshot: snapshot}
	ctx := accesscheck.Bind(r.Context(), decision)
	ctx = panelweb.WithReadOnly(ctx)
	ctx = panelweb.WithBasePath(ctx, h.previewBase(role.ID, rawReturn))
	ctx = context.WithValue(ctx, previewViewKey{}, previewView{role.Name, h.previewReturn(string(returnTo))})
	return r.WithContext(ctx), nil
}

// A role by itself has no verified user or assignment scope. Apply its
// declared grants as a ceiling over the real viewer's current grants and row
// scopes; external business/delegated policies are not simulated as another user.
type previewDecision struct {
	viewer      accessDecision
	permissions []string
	snapshot    AccessSnapshot
}

func (d previewDecision) permits(key string) bool {
	return d.viewer.view.registered[key] && slices.Contains(d.permissions, key) &&
		d.viewer.delegated[key] == nil && d.viewer.businessPolicy(key) == nil
}

func (d previewDecision) Grants(ctx context.Context, key string) ([]ScopeRef, error) {
	if !d.permits(key) {
		return nil, nil
	}
	return d.viewer.Grants(ctx, key)
}

func (d previewDecision) Check(ctx context.Context, key string, scopes ...ScopeRef) error {
	if !d.permits(key) {
		return resource.ErrForbidden
	}
	return d.viewer.Check(ctx, key, scopes...)
}

// boundPreview refuses to use a preview decision after the context or
// authenticated principal has been replaced by a caller.
func (p *Panel) boundPreview(ctx context.Context) (previewDecision, error) {
	decision, ok := accesscheck.From(ctx).(previewDecision)
	if !ok || decision.viewer.panel != p || !p.isVerifiedAccess(ctx, decision.viewer.principal) {
		return previewDecision{}, resource.ErrForbidden
	}
	return decision, nil
}

func (h *panelHandler) shareReadOnlyLayout(r *web.Request, state *PanelState) {
	view, _ := r.Context().Value(previewViewKey{}).(previewView)
	state.Props["dashboardUrl"] = PanelURL(r, "/")
	state.Props["homeUrl"] = ""
	label, exitLabel := "Preview as", "Exit preview"
	if state.Locale == "ru" {
		label, exitLabel = "Просмотр как", "Выйти из предпросмотра"
	}
	state.Props["layoutNotice"] = map[string]string{
		"text": label + ": " + view.roleName, "linkUrl": view.returnTo, "linkLabel": exitLabel,
	}
	// The shell renders the same built-in slots in the same positions. Keep
	// only slots whose built-in implementation has no live write controls.
	slots := make(map[string][]Slot)
	for _, position := range []string{panelweb.SlotSidebar, panelweb.SlotBreadcrumbs, panelweb.SlotHeader, panelweb.SlotFooter} {
		for _, slot := range h.registry.slots[position] {
			switch slot.ID {
			case "flint.sidebar", "flint.breadcrumbs", "flint.search", "flint.version":
				slots[position] = append(slots[position], slot)
			}
		}
	}
	state.Props["slots"] = slots
}
