package flint

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/appearance"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

type panelHandler struct {
	panel                  *Panel
	config                 Config
	version                string
	registry               *registry
	operations             *panelOperations
	accountSecurityInShell bool
}

func (h *panelHandler) register(router *routing.Router, _ *config.Config) {
	group := router.Prefix(h.config.BasePath).Without(inertia.Middleware{}).Middleware(web.MiddlewareFunc(h.withTablePrefix))
	panel := group.Middleware(web.MiddlewareFunc(h.requireAccessInitialization))
	if h.config.IndependentAuth {
		group = group.Middleware(web.MiddlewareFunc(privateAdminResponse), web.MiddlewareFunc(h.presentAdminAuth))
		sessions := web.MiddlewareFunc(adminauth.Sessions)
		csrf := web.MiddlewareFunc(adminauth.CSRF)
		guestCSRF := web.MiddlewareFunc(h.guestAuthCSRF)
		authGroup := group.Middleware(sessions, guestCSRF)
		h.registerAdminSignIn(group.Middleware(web.MiddlewareFunc(h.requireAccessInitialization), sessions, guestCSRF))
		h.registerAdminSecurity(authGroup)
		h.registerAdminSSO(authGroup)
		h.registerAdminSetup(authGroup)
		panel = group.Middleware(web.MiddlewareFunc(h.requireAccessInitialization), web.MiddlewareFunc(h.panelSessions),
			web.MiddlewareFunc(panelFormCSRF))
		group.Middleware(sessions, csrf).Post(panelweb.AdminLogoutPath, h.signOutAdmin).Name("flint.admin.logout")
	}
	panel = panel.Middleware(web.MiddlewareFunc(h.access))
	panel.Inertia("/", h.registry.root).Name(rootRouteName)
	if h.registry.modules[rolePreviewID] {
		h.registerPreviewViews(panel)
	}
	for _, route := range h.registry.routes {
		panel.Match([]string{route.Method}, route.Path, route.Handler).Name(route.name)
	}
	if h.config.BasePath != "/" {
		panel.Fallback(func(*web.Request) *web.Response { return web.Abort(http.StatusNotFound) })
	}
}

func (h *panelHandler) panelSessions(r *web.Request, next web.Next) *web.Response {
	if r.Method == http.MethodGet && r.Route().Name != rootRouteName && h.registry.routesByName[r.Route().Name].Page == "" {
		return adminauth.BackgroundSessions(r, next)
	}
	return adminauth.Sessions(r, next)
}

func (h *panelHandler) requireAccessInitialization(r *web.Request, next web.Next) *web.Response {
	if h.config.Access == nil || h.panel.accessRuntime().initialized() || h.panel.allowsAutonomousColdStart() {
		return next(r)
	}
	res := h.serverFailure(r, web.Abort(http.StatusServiceUnavailable), false)
	return res.WithHeader("Cache-Control", "private, no-store")
}

func (h *panelHandler) access(r *web.Request, next web.Next) *web.Response {
	authorized := false
	previewRoute := strings.HasPrefix(r.Route().Name, previewRoutePrefix)
	res := web.Handler(func(request *web.Request) *web.Response {
		principal, admitted, err := h.resolvePrincipal(request)
		if err != nil {
			r = h.identityFailureRequest(request)
			return principalFailure(request, err)
		}
		if !admitted {
			return h.signIn(request)
		}

		r = withAccessPanel(request.WithContext(WithPrincipal(request.Context(), principal)), h.panel)
		if h.registry.modules[rolePreviewID] {
			r = r.WithContext(context.WithValue(r.Context(), rolePreviewPanelKey{}, h))
		}
		return h.authorized(r, next, &authorized)
	}).Respond(r)
	if res.Status >= http.StatusInternalServerError && (!previewRoute || !authorized) {
		res = h.serverFailure(r, res, authorized && !previewRoute)
	}
	if res.Status >= http.StatusBadRequest && res.Status < http.StatusInternalServerError &&
		r.Method != http.MethodGet && r.Method != http.MethodHead && panelweb.IsInertiaForm(r) {
		// A rejection from the write itself is conclusive. An error returned
		// later by the redirect's GET may follow a committed write.
		res.WithHeader("X-Flint-Form-Rejected", "1")
	}

	return res.WithHeader("Cache-Control", "private, no-store")
}

func (h *panelHandler) panelAdmission(r *web.Request) error {
	if policy := h.config.AuthorizePrincipal; policy != nil {
		ctx := r.Context()
		principal, err := verifiedPrincipal(ctx)
		if err != nil {
			return err
		}
		return policy(ctx, principal)
	}
	if h.config.Authorize != nil {
		return h.config.Authorize(r)
	}

	return nil
}

func (h *panelHandler) authorized(r *web.Request, next web.Next, authorized *bool) (result *web.Response) {
	if strings.HasPrefix(r.Route().Name, previewRoutePrefix) {
		return h.authorizePreviewView(r, next, authorized)
	}
	err := h.panelAdmission(r)
	route := h.registry.routesByName[r.Route().Name]
	if err == nil && h.config.Access != nil {
		r, err = h.bindWebAccess(r, route)
	}
	panelAuthorized := err == nil
	if h.firstReturn(r) && panelAuthorized {
		defer func() {
			if result.Status == http.StatusForbidden || result.Status == http.StatusNotFound {
				result = authRedirect(h.url("/"))
			}
		}()
	}
	if panelAuthorized {
		err = routeAccess(r, route)
	}
	switch {
	case err == nil:
		*authorized = true
		if isPanelMutation(r) || (h.isAccessRoute(route) && r.Method == http.MethodPost) {
			return next(r)
		}

		return h.render(r, next, true)
	case errors.Is(err, ErrAccessUnavailable):
		return web.Abort(http.StatusServiceUnavailable)
	case errors.Is(err, auth.ErrUnauthenticated):
		return h.signIn(r)
	case errors.Is(err, resource.ErrForbidden), errors.Is(err, ErrAccessDenied):
		denied := func(r *web.Request) *web.Response {
			return panelweb.PanelRejection(r, http.StatusForbidden, "Access denied.")
		}
		if r.ExpectsJSON() {
			return denied(r)
		}

		return h.render(r, denied, panelAuthorized)
	default:
		return web.Fail(err)
	}
}

func (h *panelHandler) bindWebAccess(r *web.Request, route registeredRoute) (*web.Request, error) {
	ctx := r.Context()
	principal, err := verifiedPrincipal(ctx)
	if err != nil {
		return r, err
	}
	if !h.isAccessRoute(route) {
		bound, err := h.panel.bindAccess(ctx, principal)
		if err == nil && h.registry.modules[rolePreviewID] && route.Path == rolePreviewPath && route.Method == http.MethodGet {
			bound = context.WithValue(bound, verifiedWebAccess{}, accessIdentity{h.panel, principal})
		}
		return r.WithContext(bound), err
	}

	cfg := h.config.Access
	customAdmission := h.panel.hasCustomAdmission()
	var admission admissionEvidence
	if customAdmission {
		admission, err = h.panel.authorizeAdmission(ctx, h.panel.snapshotView(principal), nil)
		if err != nil {
			return r, err
		}
	}
	// Management checks membership and access.manage on the authoritative source.
	ctx = context.WithValue(ctx, verifiedWebAccess{}, accessIdentity{h.panel, principal})
	if r.Method == http.MethodPost && route.Permission == "" {
		return r.WithContext(ctx), nil
	}
	observedAt := time.Now()
	snapshot, index, err := h.panel.readAccess(ctx)
	if err != nil {
		return r, err
	}
	ctx = context.WithValue(ctx, authorizedAccessRead{}, snapshot)
	observation := AccessObservation{Generation: index.Generation(), ObservedAt: observedAt}
	if cfg.MaxAge > 0 {
		observation.ValidUntil = observedAt.Add(cfg.MaxAge)
	}
	switch {
	case !customAdmission:
		admission = admissionEvidence{observation: observation, usedSnapshot: true}
	case admission.usedSnapshot:
		// Navigation may rely on both the admission snapshot and the
		// authoritative generation read for the management page.
		observation.ValidUntil = earlierTime(observation.ValidUntil, admission.observation.ValidUntil)
	}
	decision := accessDecision{
		panel: h.panel, principal: principal,
		view: SnapshotView{
			index: index, registered: h.operations.permissions, ownerPermissions: h.operations.ownerPermissions,
			principal: principal, available: true, observation: observation,
		},
		admission: admission.observation, admissionUsedSnapshot: admission.usedSnapshot,
		policies: cfg.Policies, delegated: cfg.Delegated,
	}
	return r.WithContext(accesscheck.Bind(ctx, decision)), nil
}

func (h *panelHandler) isAccessRoute(route registeredRoute) bool {
	if !h.registry.modules[accessModuleID] {
		return false
	}
	if route.Destination == accessModuleID && route.Path == accessPath {
		return true
	}
	return route.Destination == accessAdministratorsID &&
		route.Path == accessAdministratorsPath && route.Page == accessAdministratorsPage
}

func routeAccess(r *web.Request, route registeredRoute) error {
	if route.Permission != "" {
		decision := accesscheck.From(r.Context())
		if decision == nil {
			return ErrAccessUnavailable
		}
		if err := decision.Check(r.Context(), route.Permission); err != nil {
			return err
		}
	}
	if route.Authorize != nil {
		return route.Authorize(r)
	}
	return nil
}

func (h *panelHandler) signIn(r *web.Request) *web.Response {
	if h.config.IndependentAuth {
		if response := enhancedSignInRequired(r); response != nil {
			return response
		}
	}
	if r.Header.Get("X-Inertia") == "" && r.ExpectsJSON() {
		return panelweb.ResponseError(r, http.StatusUnauthorized, "Sign in to continue.")
	}

	loginURL := h.config.LoginURL
	if h.config.IndependentAuth && adminauth.ForegroundNavigation(r) && h.registry.routesByName[r.Route().Name].Page != "" {
		loginURL = h.loginReturningTo(r.URL.RequestURI())
	}
	return inertia.Location(loginURL)
}

func (h *panelHandler) loginReturningTo(raw string) string {
	login := h.config.LoginURL
	if target := h.returnTarget(raw); target != "" && target != h.url("/") {
		login += "?" + url.Values{"return_to": {target}}.Encode()
	}
	return login
}

func isPanelMutation(r *web.Request) bool {
	return r.Method != http.MethodGet && r.Method != http.MethodHead &&
		r.ExpectsJSON() && r.Header.Get("X-Inertia") == ""
}

func (h *panelHandler) inertiaMiddleware() inertia.Middleware {
	return inertia.Middleware{
		RootView:       "flint::app",
		ErrorPage:      errorPage,
		EncryptHistory: true,
		Version:        func(*web.Request) string { return h.version },
	}
}

func (h *panelHandler) render(r *web.Request, next web.Next, authorized bool) *web.Response {
	var failure *web.Response
	response := h.inertiaMiddleware().Handle(r, func(r *web.Request) *web.Response {
		response := h.renderPage(r, next, authorized)
		if response.Status >= http.StatusInternalServerError {
			// Keep the reported cause for Flint's response before Inertia turns
			// it into a page or passes it through in debug mode.
			failure = response
			return web.NoContent()
		}
		if response.Status == http.StatusForbidden || response.Status == http.StatusNotFound {
			inertia.Share(r, "breadcrumbs", []NavigationItem{})
			inertia.Share(r, "activeUrl", "")
		}

		return response
	})
	if failure != nil {
		if panelweb.ReadOnly(r.Context()) {
			return h.serverFailure(r, failure, false)
		}
		return failure
	}

	return response
}

func (h *panelHandler) renderPage(r *web.Request, next web.Next, authorized bool) *web.Response {
	inertia.WithoutSSR(r)
	if panelweb.IsInertiaForm(r) && r.Method != http.MethodGet && r.Method != http.MethodHead {
		// The redirect's GET builds the page and its shared state.
		return next(r)
	}
	state, err := h.state(r, authorized)
	if err != nil {
		// Report errors from building shared props through Laravel, just like
		// errors returned by the panel's route handler.
		return web.Handler(func(*web.Request) *web.Response { return web.Fail(err) }).Respond(r)
	}
	if authorized && !panelweb.ReadOnly(r.Context()) && r.Route().Name == rootRouteName {
		panelweb.DeliverFormFeedback(r, state.Props)
	}
	for key, value := range state.Props {
		inertia.Share(r, key, value)
	}
	for key, value := range state.ViewData {
		inertia.ViewData(r, key, value)
	}
	if state.HasModule(panelweb.SettingsID) {
		r = panelweb.WithSettings(r, panelweb.StateData(state).Settings)
	}
	if h.config.Notifications != nil && !h.config.Notifications.Headless && r.URL.Path == h.url(notificationPath) {
		r = notificationView(r, state)
	}
	r = panelweb.WithNoticeLocale(r, state.Locale)
	if authorized && !panelweb.ReadOnly(r.Context()) && h.config.IndependentAuth &&
		r.Method == http.MethodGet && r.Session().Exists(guestAuthNoticeKey) {
		panelweb.FlashNotice(r, panelweb.Notice(r, "warning", guestAuthNotice))
		r.Session().Forget(guestAuthNoticeKey)
	}
	return next(r)
}

func (h *panelHandler) state(r *web.Request, authorized bool) (*PanelState, error) {
	state := &PanelState{
		Locale: "en", LocaleRevision: "0",
		Props: inertia.Props{"homeUrl": h.config.HomeURL, "panelBasePath": h.config.BasePath}, ViewData: make(map[string]any),
		SlotProps: make(map[string]inertia.Props),
	}
	runtime := panelweb.StateData(state)
	runtime.Modules = h.registry.modules
	runtime.Appearance = panelweb.AppearanceView{
		Project: appearance.DefaultProject(), Preference: appearance.DefaultPreference(),
	}
	if authorized {
		if err := h.shareModules(r, state); err != nil {
			return nil, err
		}
	}
	state.Props["locale"] = state.Locale
	state.Props["localeRevision"] = state.LocaleRevision
	state.Props["feedbackMessages"] = panelweb.FeedbackMessagesProp(state.Locale, state.LocaleRevision)
	state.Props["nativeForms"] = !panelweb.ReadOnly(r.Context()) && panelweb.SupportsInertiaForms(r)
	state.Props["appearance"] = runtime.Appearance
	state.ViewData["locale"] = state.Locale
	state.ViewData["palette"] = runtime.Appearance.Project.Palette
	state.ViewData["mode"] = runtime.Appearance.Mode

	return state, nil
}

func (h *panelHandler) shareModules(r *web.Request, state *PanelState) error {
	runtime := panelweb.StateData(state)
	runtime.Settings = h.registry.visibleSettings(r)
	h.registry.resolveNavigation(r, state)
	readonly := panelweb.ReadOnly(r.Context())
	for _, module := range h.registry.ordered {
		if module.Share != nil && (!readonly || module.PreviewShare) {
			if err := module.Share(panelweb.WithNoticeLocale(r, state.Locale), state); err != nil {
				return err
			}
		}
	}
	state.Props["navigation"] = state.Navigation
	state.Props["activeUrl"] = state.ActiveURL
	state.Props["slots"] = h.registry.slots
	if readonly {
		h.shareReadOnlyLayout(r, state)
	}
	for id := range state.SlotProps {
		if h.registry.slotOwners[id] == "" && !hasSettingID(runtime.Settings, id) {
			delete(state.SlotProps, id)
		}
	}
	if len(state.SlotProps) != 0 {
		state.Props["slotProps"] = state.SlotProps
	}

	return nil
}

func (reg *registry) resolveNavigation(r *web.Request, state *PanelState) {
	runtime := panelweb.StateData(state)
	byID := make(map[string]NavigationItem, len(reg.navigation))
	showAppearance := !state.HasModule(panelweb.SettingsID) || panelweb.HasSettingGroup(runtime.Settings, SettingAppearance)
	for _, destination := range reg.navigation {
		if destination.ID == panelweb.AppearanceID && !showAppearance {
			continue
		}
		if destination.ID == panelweb.SettingsID && state.HasModule(panelweb.SettingsID) && len(runtime.Settings) == 0 {
			continue
		}
		if destinationAllowed(destination, r, reg.navRoutes[destination.Path]) {
			byID[destination.ID] = publicDestination(r, destination)
		}
	}

	groupsWithLinks := reg.navigationGroups(byID)

	state.Navigation = make([]NavigationItem, 0, len(byID))
	var headings []NavigationItem
	for _, destination := range reg.navigation {
		item, ok := byID[destination.ID]
		if !ok {
			continue
		}
		if destination.Group {
			if groupsWithLinks[destination.ID] {
				headings = append(headings, item)
			}
			continue
		}
		if parent, ok := byID[item.Parent]; !ok || reg.navByID[parent.ID].Hidden {
			item.Parent = ""
		}
		isProfile := state.HasModule(panelweb.ProfileID) &&
			destination.ID == panelweb.ProfileID && destination.Path == panelweb.ProfilePath
		if !destination.Hidden || isProfile {
			runtime.SearchItems = append(runtime.SearchItems, item)
		}
		if !destination.Hidden {
			state.Navigation = append(state.Navigation, item)
		}
	}

	if len(headings) > 0 {
		state.Props["navigationGroups"] = headings
	}
	name := r.Route().Name
	if name == rootRouteName {
		state.Destination = HomeDestination
		state.ActiveURL = PanelURL(r, "/")

		return
	}
	state.Destination = reg.routesByName[name].Destination
	state.Breadcrumbs, state.ActiveURL = reg.ancestry(state.Destination, byID)
}

func (reg *registry) navigationGroups(byID map[string]NavigationItem) map[string]bool {
	groupsWithLinks := make(map[string]bool)
	for id, item := range byID {
		destination := reg.navByID[id]
		if !destination.Hidden && !destination.Group && reg.navByID[item.Parent].Group {
			groupsWithLinks[item.Parent] = true
		}
	}
	return groupsWithLinks
}

func destinationAllowed(destination Navigation, r *web.Request, route registeredRoute) bool {
	if panelweb.ReadOnly(r.Context()) && !destination.Group && destination.ID != HomeDestination && !route.PreviewRead {
		return false
	}
	return (destination.Authorize == nil || destination.Authorize(r) == nil) &&
		routeAccess(r, route) == nil
}

func publicDestination(r *web.Request, destination Navigation) NavigationItem {
	return NavigationItem{
		ID: destination.ID, Title: destination.Title, Titles: destination.Titles,
		URL: destinationURL(r, destination.Path), Parent: destination.Parent, Group: destination.Group,
	}
}

func destinationURL(r *web.Request, path string) string {
	if path == "" {
		return ""
	}
	return PanelURL(r, path)
}

func (reg *registry) ancestry(current string, destinations map[string]NavigationItem) ([]NavigationItem, string) {
	var trail []NavigationItem
	var active string
	for id := current; id != ""; id = reg.navByID[id].Parent {
		item, ok := destinations[id]
		if !ok {
			continue
		}
		if active == "" && id != HomeDestination && !reg.navByID[id].Hidden {
			active = item.URL
		}
		item.Parent = ""
		if id == current {
			item.URL = ""
		}
		trail = append(trail, item)
	}
	for i, j := 0, len(trail)-1; i < j; i, j = i+1, j-1 {
		trail[i], trail[j] = trail[j], trail[i]
	}

	return trail, active
}
