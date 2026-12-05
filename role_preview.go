package flint

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

const (
	// AccessPreview grants panel-wide inspection of a role's synthetic preview.
	AccessPreview   = "access.preview"
	rolePreviewID   = "flint.role-preview"
	rolePreviewPath = "/access/preview"
	previewInactive = "inactive"
	previewDepends  = "depends"
	previewDenied   = "denied"
	previewAllowed  = "allowed"
)

// RolePreview installs a read-only simulator without changing the viewer's identity.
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

type previewAction struct {
	Permission string `json:"permission"`
	Label      string `json:"label"`
	Status     string `json:"status"`
}

type previewPage struct {
	Title   string            `json:"title"`
	Titles  map[string]string `json:"titles,omitempty"`
	Status  string            `json:"status"`
	Actions []previewAction   `json:"actions,omitempty"`
}

type rolePreviewData struct {
	Roles       []previewChoice `json:"roles"`
	Role        *previewChoice  `json:"role,omitempty"`
	Pages       []previewPage   `json:"pages,omitempty"`
	Permissions []previewAction `json:"permissions,omitempty"`
}

func serveRolePreview(r *web.Request) *web.Response {
	h := rolePreviewPanel(r)
	if h == nil {
		return web.Abort(http.StatusNotFound)
	}
	snapshot, err := h.panel.loadRolePreview(r.Context())
	if errors.Is(err, ErrAccessDenied) {
		return web.Abort(http.StatusForbidden)
	}
	if err != nil {
		return web.Abort(http.StatusServiceUnavailable)
	}
	id := r.URL.Query().Get("role")
	data := rolePreviewData{Roles: []previewChoice{}}
	for _, role := range snapshot.Roles {
		choice := previewChoice{ID: role.ID, Name: role.Name}
		data.Roles = append(data.Roles, choice)
		if role.ID == id {
			data.Role = &choice
			data.Pages, data.Permissions = h.previewRole(role)
		}
	}
	if id != "" && data.Role == nil {
		return web.Abort(http.StatusNotFound)
	}
	return web.JSON(data)
}

// Recheck the viewer in the same committed catalogue used for the projection.
// This endpoint never runs the selected role's handlers or host policies.
func (p *Panel) loadRolePreview(ctx context.Context) (AccessSnapshot, error) {
	ctx, viewer, runtime, err := p.managementContext(ctx)
	if err != nil {
		return AccessSnapshot{}, err
	}
	snapshot, err := runtime.source.Load(ctx)
	if err != nil {
		return AccessSnapshot{}, err
	}
	index, err := rbac.NewIndex(snapshot)
	if err != nil {
		return AccessSnapshot{}, err
	}
	if !index.Superuser(viewer) && !index.Allows(viewer, AccessPreview) {
		return AccessSnapshot{}, ErrAccessDenied
	}
	return snapshot, nil
}

func (h *panelHandler) previewRole(role AccessRole) ([]previewPage, []previewAction) {
	cfg := h.config.Access
	decision := accessDecision{policies: cfg.Policies, delegated: cfg.Delegated}
	status := func(key string) string {
		switch {
		case !h.operations.permissions[key]:
			return previewInactive
		case decision.businessPolicy(key) != nil || cfg.Delegated[key] != nil:
			return previewDepends
		case slices.Contains(role.Permissions, key):
			return previewAllowed
		default:
			return previewDenied
		}
	}
	pages := []previewPage{}
	for _, item := range h.registry.navigation {
		if item.Hidden || item.Path == "" {
			continue
		}
		page := previewPage{Title: item.Title, Titles: item.Titles, Status: previewAllowed}
		route := h.registry.navRoutes[item.Path]
		switch {
		case item.ID == accessModuleID:
			page.Status = status(AccessManage)
			page.Actions = []previewAction{{AccessManage, "Manage", page.Status}}
		case strings.HasPrefix(item.ID, panelweb.ResourceIDPrefix) && route.Page == "Flint/Resources/Index":
			key := strings.TrimPrefix(item.ID, panelweb.ResourceIDPrefix)
			page.Status, page.Actions = previewResource(key, status)
		case item.ID == panelweb.AppearanceID:
			if h.registry.modules[panelweb.SettingsID] {
				page.Status = previewDepends
			}
			check := status(AppearanceUpdate)
			if check == previewAllowed {
				check = previewDepends
			} // A host may further restrict edits.
			page.Actions = []previewAction{{AppearanceUpdate, "Edit", check}}
		default:
			if route.Permission != "" {
				page.Status = status(route.Permission)
			}
			if (page.Status == previewAllowed && (item.Authorize != nil || route.Authorize != nil)) || item.ID == panelweb.SettingsID {
				page.Status = previewDepends
			}
		}
		pages = append(pages, page)
	}
	permissions := make([]previewAction, 0, len(role.Permissions))
	for _, key := range role.Permissions {
		permissions = append(permissions, previewAction{key, key, status(key)})
	}
	return pages, permissions
}

func previewResource(key string, status func(string) string) (string, []previewAction) {
	actions := make([]previewAction, 0, 4)
	for _, action := range []struct {
		op    resource.Operation
		label string
	}{
		{resource.List, "View list"}, {resource.Create, "Create"}, {resource.Update, "Edit"}, {resource.Delete, "Delete"},
	} {
		permission := ResourcePermission(key, action.op)
		// A grant is necessary but does not resolve record-, scope- or host-level rules.
		state := status(permission)
		if state == previewAllowed {
			state = previewDepends
		}
		actions = append(actions, previewAction{permission, action.label, state})
	}
	return actions[0].Status, actions
}
