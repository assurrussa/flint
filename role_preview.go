package flint

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/appearance"
	localestore "github.com/assurrussa/flint/internal/locale"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

const (
	// AccessPreview grants panel-wide inspection of a role's synthetic preview.
	AccessPreview   = "access.preview"
	rolePreviewID   = "flint.role-preview"
	rolePreviewPath = "/access/preview"
	rolePreviewPage = "Flint/Access/RolePreview"
	previewInactive = "inactive"
	previewDepends  = "depends"
	previewDenied   = "denied"
	previewAllowed  = "allowed"
)

// RolePreview installs a read-only simulator without changing the viewer's identity.
// It requires AccessConfig and a Profile module for the account-menu entry.
func RolePreview() Module {
	return Module{
		ID:    rolePreviewID,
		Pages: []string{rolePreviewPage},
		Routes: []Route{{
			Method: http.MethodGet, Path: rolePreviewPath, Page: rolePreviewPage,
			Permission: AccessPreview, Handler: serveRolePreview,
		}},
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
	ID      string            `json:"-"`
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
			if !r.ExpectsJSON() {
				return h.renderRolePreview(r, choice, role)
			}
			data.Role = &choice
			data.Pages, data.Permissions = h.previewRole(role)
		}
	}
	if id != "" && data.Role == nil {
		return web.Abort(http.StatusNotFound)
	}
	if !r.ExpectsJSON() {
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
		page := previewPage{ID: item.ID, Title: item.Title, Titles: item.Titles, Status: previewAllowed}
		route := h.registry.navRoutes[item.Path]
		switch {
		case item.ID == accessModuleID || item.ID == accessAdministratorsID:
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
			if route.Page == "" && item.ID != HomeDestination {
				page.Status = previewDenied
			}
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

// renderRolePreview uses the standard shell, but no live destination handler,
// host policy, module Share callback, or custom setting slot is run here.
func (h *panelHandler) renderRolePreview(r *web.Request, choice previewChoice, role AccessRole) *web.Response {
	pages, _ := h.previewRole(role)
	returnTo := h.url("/")
	if raw := r.URL.Query().Get("return_to"); len(raw) <= 2048 {
		if safe := h.returnTarget(raw); safe != "" && !strings.HasPrefix(safe, h.url(rolePreviewPath)) {
			returnTo = safe
		}
	}
	previewURL := func(id string) string {
		query := url.Values{"role": {choice.ID}, "return_to": {returnTo}}
		if id != HomeDestination {
			query.Set("destination", id)
		}
		return h.url(rolePreviewPath) + "?" + query.Encode()
	}

	projection := h.previewNavigation(pages, role, previewURL)
	id := r.URL.Query().Get("destination")
	if id == "" {
		id = HomeDestination
	}
	page, ok := projection.pages[id]
	if !ok {
		return web.Abort(http.StatusForbidden)
	}
	breadcrumbs, _ := h.registry.ancestry(id, projection.destinations)
	actions := []previewAction{}
	for _, action := range page.Actions {
		if action.Status != previewDenied && action.Status != previewInactive &&
			slices.Contains(role.Permissions, action.Permission) {
			actions = append(actions, action)
		}
	}
	if err := h.sharePreviewPresentation(r); err != nil {
		return web.Fail(err)
	}
	return inertia.Render(rolePreviewPage, inertia.Props{
		"navigation": projection.navigation, "navigationGroups": projection.groups, "breadcrumbs": breadcrumbs,
		"activeUrl": previewURL(id), "panelBasePath": h.config.BasePath,
		"slots": map[string][]Slot{
			panelweb.SlotSidebar:     {{ID: "flint.sidebar"}},
			panelweb.SlotBreadcrumbs: {{ID: "flint.breadcrumbs"}},
		},
		"rolePreview": map[string]any{
			"name": choice.Name, "dashboardUrl": previewURL(HomeDestination), "exitUrl": returnTo,
			"title": page.Title, "titles": page.Titles, "actions": actions, "status": page.Status,
		},
	})
}

type previewProjection struct {
	destinations map[string]NavigationItem
	pages        map[string]previewPage
	navigation   []NavigationItem
	groups       []NavigationItem
}

func (h *panelHandler) previewNavigation(pages []previewPage, role AccessRole, previewURL func(string) string) previewProjection {
	home := previewPage{ID: HomeDestination, Title: "Dashboard", Titles: map[string]string{"ru": "Главная"}, Status: previewAllowed}
	destinations := map[string]NavigationItem{
		HomeDestination: {ID: HomeDestination, Title: home.Title, Titles: home.Titles, URL: previewURL(HomeDestination)},
	}
	pageByID := map[string]previewPage{HomeDestination: home}
	for _, page := range pages {
		if page.Status != previewAllowed && page.Status != previewDepends {
			continue
		}
		// Unknown rules cannot grant permission to a protected destination.
		// A conditional resource is visible only with the declared list grant,
		// and is still a schematic page without records.
		if page.Status == previewDepends && !h.canPreviewDestination(role, page.ID) {
			continue
		}
		item := h.registry.navByID[page.ID]
		destinations[item.ID] = NavigationItem{
			ID: item.ID, Title: item.Title, Titles: item.Titles, Parent: item.Parent, URL: previewURL(item.ID),
		}
		pageByID[item.ID] = page
	}
	for _, item := range h.registry.navigation {
		if item.Group && item.Authorize == nil {
			destinations[item.ID] = NavigationItem{ID: item.ID, Title: item.Title, Titles: item.Titles, Parent: item.Parent, Group: true}
		}
	}
	visibleGroups := h.registry.navigationGroups(destinations)
	navigation := []NavigationItem{destinations[HomeDestination]}
	var groups []NavigationItem
	for _, entry := range h.registry.navigation {
		item, ok := destinations[entry.ID]
		if !ok || item.ID == HomeDestination {
			continue
		}
		if item.Group {
			if visibleGroups[item.ID] {
				groups = append(groups, item)
			}
			continue
		}
		if _, ok := destinations[item.Parent]; !ok {
			item.Parent = ""
		}
		navigation = append(navigation, item)
	}
	return previewProjection{destinations: destinations, pages: pageByID, navigation: navigation, groups: groups}
}

func (h *panelHandler) canPreviewDestination(role AccessRole, id string) bool {
	item := h.registry.navByID[id]
	if id == panelweb.SettingsID {
		// Settings has unprotected personal sections in the default modules.
		return true
	}
	if id == panelweb.AppearanceID {
		return slices.Contains(role.Permissions, AppearanceUpdate)
	}
	if id == accessModuleID || id == accessAdministratorsID {
		return slices.Contains(role.Permissions, AccessManage)
	}
	route := h.registry.navRoutes[item.Path]
	if strings.HasPrefix(item.ID, panelweb.ResourceIDPrefix) && route.Page == "Flint/Resources/Index" {
		key := strings.TrimPrefix(item.ID, panelweb.ResourceIDPrefix)
		return slices.Contains(role.Permissions, ResourcePermission(key, resource.List))
	}
	return route.Permission != "" && slices.Contains(role.Permissions, route.Permission)
}

// Public brand and the viewer's own personal presentation are safe to reuse.
func (h *panelHandler) sharePreviewPresentation(r *web.Request) error {
	principal, _ := panel.PrincipalFrom(r)
	key := panel.PreferenceKey(principal)
	language, revision := "en", "0"
	if h.registry.modules["flint.locale"] {
		preference, err := localestore.Read(r, key)
		if err != nil {
			return err
		}
		language, revision = preference.Locale, preference.Revision
	}
	theme := appearance.DefaultProject()
	preference := appearance.DefaultPreference()
	if h.registry.modules["flint.theme"] {
		saved, err := appearance.ReadMode(r, key)
		if err != nil {
			return err
		}
		preference = saved
	}
	if h.registry.modules[panelweb.AppearanceID] {
		var err error
		theme, err = (appearance.ProjectStore{}).Read(r.Context())
		if err != nil {
			return err
		}
		brand, err := appearance.ReadBrand(r.Context())
		if err != nil {
			return err
		}
		inertia.Share(r, "brand", brand)
		inertia.ViewData(r, "brandName", brand.Name)
	}
	inertia.Share(r, "locale", language)
	inertia.Share(r, "localeRevision", revision)
	inertia.Share(r, "appearance", panelweb.AppearanceView{Project: theme, Preference: preference})
	inertia.ViewData(r, "locale", language)
	inertia.ViewData(r, "palette", theme.Palette)
	inertia.ViewData(r, "mode", preference.Mode)
	return nil
}
