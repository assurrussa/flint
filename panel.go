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
	"github.com/assurrussa/flint/internal/exporting"
	"github.com/assurrussa/flint/internal/featuregate"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

type panelHandler struct {
	panel      *Panel
	config     panelConfig
	version    string
	registry   *registry
	operations *panelOperations
	invitation *invitationPanel
}

func (h *panelHandler) register(router *routing.Router, _ *config.Config) {
	group := router.Prefix(h.config.BasePath).Without(inertia.Middleware{}).Middleware(web.MiddlewareFunc(h.withTablePrefix))
	panel := group.Middleware(web.MiddlewareFunc(h.requireAccessInitialization))
	if h.config.independentAuth {
		group = group.Middleware(web.MiddlewareFunc(privateAdminResponse), web.MiddlewareFunc(h.presentAdminAuth))
		sessions := web.MiddlewareFunc(adminauth.Sessions)
		csrf := web.MiddlewareFunc(adminauth.CSRF)
		guestCSRF := web.MiddlewareFunc(h.guestAuthCSRF)
		authGroup := group.Middleware(sessions, guestCSRF)
		h.registerAdminSignIn(group.Middleware(web.MiddlewareFunc(h.requireAccessInitialization), sessions, guestCSRF))
		h.registerAdminSecurity(authGroup)
		h.registerAdminSSO(authGroup)
		h.registerAdminSetup(authGroup)
		if h.invitation != nil {
			h.invitation.registerGuest(authGroup)
		}
		panel = group.Middleware(web.MiddlewareFunc(h.requireAccessInitialization), web.MiddlewareFunc(h.panelSessions),
			web.MiddlewareFunc(panelFormCSRF))
		group.Middleware(sessions, csrf).Post(panelweb.AdminLogoutPath, h.signOutAdmin).Name("flint.admin.logout")
	}
	panel = panel.Middleware(web.MiddlewareFunc(h.access))
	panel.Inertia("/", h.registry.root).Name(rootRouteName)
	for _, route := range h.registry.routes {
		panel.Match([]string{route.Method}, route.Path, route.Handler).Name(route.name)
	}
	if h.config.BasePath != "/" {
		panel.Fallback(func(*web.Request) *web.Response { return web.Abort(http.StatusNotFound) })
	}
}

func (h *panelHandler) panelSessions(r *web.Request, next web.Next) *web.Response {
	if r.Method == http.MethodGet {
		name := r.Route().Name
		if name != rootRouteName && !h.registry.routesByName[name].document {
			return adminauth.BackgroundSessions(r, next)
		}
	}
	return adminauth.Sessions(r, next)
}

func (h *panelHandler) requireAccessInitialization(r *web.Request, next web.Next) *web.Response {
	if h.operations.serverUnavailable.Load() {
		return web.Abort(http.StatusServiceUnavailable).WithHeader("Cache-Control", "private, no-store").WithHeader("Retry-After", "1")
	}
	if h.config.access == nil || h.panel.accessRuntime().initialized() || h.panel.allowsAutonomousColdStart() {
		return next(r)
	}
	res := h.serverFailure(r, web.Abort(http.StatusServiceUnavailable), false)
	return res.WithHeader("Cache-Control", "private, no-store")
}

type panelAccessState struct {
	request    *web.Request
	authorized bool
}

func (h *panelHandler) access(r *web.Request, next web.Next) *web.Response {
	state := panelAccessState{request: r}
	res := web.Handler(func(request *web.Request) *web.Response {
		principal, admitted, err := h.resolvePrincipal(request)
		if err != nil {
			state.request = h.identityFailureRequest(request)
			return principalFailure(request, err)
		}
		if !admitted {
			return h.signIn(request)
		}

		state.request = withAccessPanel(request.WithContext(WithPrincipal(request.Context(), principal)), h.panel)
		return h.authorized(&state, next)
	}).Respond(r)
	r = state.request
	if res.Status >= http.StatusInternalServerError {
		res = h.serverFailure(r, res, state.authorized)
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
	if policy := h.config.Authorize; policy != nil {
		ctx := r.Context()
		principal, err := verifiedPrincipal(ctx)
		if err != nil {
			return err
		}
		return policy(ctx, principal)
	}

	return nil
}

func (h *panelHandler) authorized(state *panelAccessState, next web.Next) (result *web.Response) {
	r := h.withFeatureScope(state.request)
	state.request = r
	err := h.panelAdmission(r)
	route := h.registry.routesByName[r.Route().Name]
	if err == nil && h.config.access != nil {
		r, err = h.bindWebAccess(r, route)
	}
	if prepare := panelweb.RoutePreparation(route.Route); err == nil && prepare != nil {
		var failure *web.Response
		r, failure = prepare(r, h.returnTarget)
		if failure != nil {
			return failure
		}
	}
	state.request = r
	panelAuthorized := err == nil
	if accesscheck.AllowsMutation(r.Context()) && h.firstReturn(r) && panelAuthorized {
		defer func() {
			if result.Status == http.StatusForbidden || result.Status == http.StatusNotFound {
				result = authRedirect(h.url("/"))
			}
		}()
	}
	if panelAuthorized {
		err = checkRouteFeatureAndAccess(r, route)
	}
	switch {
	case err == nil:
		state.authorized = true
		return h.runAuthorizedRoute(r, route, next)
	case errors.Is(err, ErrAccessUnavailable):
		return web.Abort(http.StatusServiceUnavailable)
	case errors.Is(err, auth.ErrUnauthenticated):
		return h.signIn(r)
	case errors.Is(err, resource.ErrNotFound):
		return web.Abort(http.StatusNotFound)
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

func (h *panelHandler) withFeatureScope(r *web.Request) *web.Request {
	if h.config.FeatureScope == nil {
		return r
	}
	return r.WithContext(featuregate.WithScope(r.Context(), h.config.FeatureScope))
}

func checkRouteFeatureAndAccess(r *web.Request, route registeredRoute) error {
	if !featuregate.Active(r.Context(), route.Feature) {
		return resource.ErrNotFound
	}
	return routeAccess(r, route)
}

func (h *panelHandler) runAuthorizedRoute(r *web.Request, route registeredRoute, next web.Next) *web.Response {
	principal, _ := PrincipalFrom(r)
	ctx := h.panel.withJournal(r.Context(), principal, true)
	if cfg := h.operations.background; cfg != nil && cfg.Scope != nil && accesscheck.AllowsMutation(ctx) {
		partition, scopeErr := cfg.Scope.Current(operationWriter(ctx), principal)
		if scopeErr != nil {
			partition = ""
		}
		// Preserve an unresolved host partition so scoped writes can fail closed.
		ctx = exporting.WithPartition(ctx, partition)
	}
	r = r.WithContext(context.WithValue(ctx, verifiedPanelRequest{}, accessIdentity{h.panel, principal}))
	final := func(req *web.Request) *web.Response {
		if panelweb.IsFileRoute(route.Route) || panelweb.IsAPIRoute(route.Route) || isPanelMutation(req) ||
			(h.isAccessRoute(route) && req.Method == http.MethodPost) {
			return next(req)
		}

		return h.render(req, next, true)
	}
	mw := route.middleware
	if r.Route().Name == rootRouteName {
		mw = h.registry.rootMiddleware
	}
	return applyRouteMiddleware(r, mw, final)
}

func (h *panelHandler) bindWebAccess(r *web.Request, route registeredRoute) (*web.Request, error) {
	ctx := r.Context()
	principal, err := verifiedPrincipal(ctx)
	if err != nil {
		return r, err
	}
	if !h.isAccessRoute(route) {
		bound, err := h.panel.bindAccess(ctx, principal)
		return r.WithContext(bound), err
	}

	cfg := h.config.access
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
		route.Path == accessAdministratorsPath &&
		(route.Page == accessAdministratorsPage || route.Page == accessAdministratorGridPage)
}

func routeAccess(r *web.Request, route registeredRoute) error {
	return checkAccess(r, route.Permission, route.Authorize)
}

func checkAccess(r *web.Request, permission string, authorize func(*web.Request) error) error {
	if permission != "" {
		decision := accesscheck.From(r.Context())
		if decision == nil {
			return ErrAccessUnavailable
		}
		if err := decision.Check(r.Context(), permission); err != nil {
			return err
		}
	}
	if authorize != nil {
		return authorize(r)
	}
	return nil
}

func applyRouteMiddleware(r *web.Request, list []web.Middleware, final web.Next) *web.Response {
	if len(list) == 0 {
		return final(r)
	}
	next := final
	for i := len(list) - 1; i >= 0; i-- {
		mw := list[i]
		inner := next
		next = func(req *web.Request) *web.Response {
			return mw.Handle(req, inner)
		}
	}
	return next(r)
}

func (h *panelHandler) signIn(r *web.Request) *web.Response {
	if h.config.independentAuth {
		if response := enhancedSignInRequired(r); response != nil {
			return response
		}
	}
	if r.Header.Get("X-Inertia") == "" && r.ExpectsJSON() {
		return panelweb.ResponseError(r, http.StatusUnauthorized, "Sign in to continue.")
	}

	loginURL := h.config.LoginURL
	if h.config.independentAuth && adminauth.ForegroundNavigation(r) && h.registry.routesByName[r.Route().Name].Page != "" {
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
	if authorized && r.Route().Name == rootRouteName {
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
	if state.Props[operationCenterProp] != nil {
		r = panelweb.WithOperations(r)
	}
	r = panelweb.WithNavigationBack(r, panelweb.StateData(state).Back)
	r = panelweb.WithNoticeLocale(r, state.Locale)
	r = panelweb.WithNoticeMessages(r, panelweb.StateData(state).LocaleMessages)
	if authorized && accesscheck.AllowsMutation(r.Context()) && h.config.independentAuth &&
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
		SlotProps: make(map[string]any),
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
	state.Props["feedbackMessages"] = panelweb.FeedbackMessagesPropWith(
		state.Locale, state.LocaleRevision, runtime.LocaleMessages,
	)
	state.Props["nativeForms"] = accesscheck.AllowsMutation(r.Context()) && panelweb.SupportsInertiaForms(r)
	state.Props["appearance"] = runtime.Appearance
	viteTags, err := h.viteDevTags(r.Context())
	if err != nil {
		return nil, err
	}
	if viteTags != "" {
		state.ViewData["viteTags"] = viteTags
	}
	state.ViewData["locale"] = state.Locale
	state.ViewData["palette"] = runtime.Appearance.Project.Palette
	state.ViewData["mode"] = runtime.Appearance.Mode

	return state, nil
}

func (h *panelHandler) shareModules(r *web.Request, state *PanelState) error {
	runtime := panelweb.StateData(state)
	h.registry.resolveNavigation(r, state)
	presentation := panelweb.CurrentPresentation(r.Context())
	for _, module := range h.registry.ordered {
		if module.Share != nil && (presentation.Module == nil || presentation.Module(module)) {
			if err := module.Share(panelweb.WithNoticeLocale(r, state.Locale), state); err != nil {
				return err
			}
		}
	}
	if presentation.Module == nil {
		if len(h.registry.widgets) > 0 {
			shareDashboardWidgets(r, state, h.registry.widgets)
		}
		if len(h.registry.badgeProviders) > 0 {
			shareNavigationBadges(r, state, h.registry.badgeProviders)
		}
		if len(h.registry.searchProviders) > 0 && h.registry.modules["flint.search"] && !h.registry.modules["flint.record-navigation"] {
			state.Props["recordNavigation"] = map[string]any{
				opURL:          panelweb.URL(panelweb.BasePath(r), searchProvidersPath),
				"resources":    []string{},
				"badgeSeconds": 0,
			}
		}
	}
	state.Props["navigation"] = state.Navigation
	state.Props["activeUrl"] = state.ActiveURL
	slots, allowedSlots := filterRequestSlots(r, h.registry.slots, presentation.Slot, state.Destination)
	state.Props["slots"] = slots
	if presentation.Props != nil {
		presentation.Props(state.Locale, state.Props)
	}
	for id := range state.SlotProps {
		if !allowedSlots[id] && !hasSettingID(runtime.Settings, id) {
			delete(state.SlotProps, id)
		}
	}
	if len(state.SlotProps) != 0 {
		state.Props["slotProps"] = state.SlotProps
	}

	return nil
}

func filterRequestSlots(
	r *web.Request,
	registered map[string][]Slot,
	allowPresentation func(Slot) bool,
	destination string,
) (map[string][]Slot, map[string]bool) {
	resourceKey := destinationResourceKey(destination)
	slots := make(map[string][]Slot, len(registered))
	allowed := make(map[string]bool)
	for position, available := range registered {
		for _, slot := range available {
			if allowPresentation != nil && !allowPresentation(slot) {
				continue
			}
			if !slotMatchesDestination(slot, destination, resourceKey) {
				continue
			}
			if checkAccess(r, slot.Permission, slot.Authorize) != nil {
				continue
			}
			slots[position] = append(slots[position], slot)
			allowed[slot.ID] = true
		}
	}
	return slots, allowed
}

func destinationResourceKey(destination string) string {
	rest, ok := strings.CutPrefix(destination, panelweb.ResourceIDPrefix)
	if !ok || rest == "" {
		return ""
	}
	if key, found := strings.CutSuffix(rest, ".create"); found {
		return key
	}
	if key, found := strings.CutSuffix(rest, ".edit"); found {
		return key
	}
	return rest
}

func slotMatchesDestination(slot Slot, destination, resourceKey string) bool {
	switch slot.Position {
	case SlotDashboardBefore, SlotDashboardAfter:
		return destination == HomeDestination
	case SlotResourceHeaderActions, SlotResourceIndexBefore, SlotResourceIndexAfter,
		SlotResourceDetail, SlotResourceFormBefore, SlotResourceFormAfter, SlotResourceFormAside:
		if resourceKey == "" {
			return false
		}
		return slot.Target == "" || slot.Target == resourceKey
	default:
		return slot.Target == "" || slot.Target == destination
	}
}

func (reg *registry) availableDestinations(r *web.Request) map[string]NavigationItem {
	byID := make(map[string]NavigationItem, len(reg.navigation))
	for _, destination := range reg.navigation {
		route := reg.navRoutes[destination.Path]
		if dynamic, ok := reg.pageOnly[destination.ID]; ok {
			if !reg.pageOnlyInTrail(r, destination.ID, dynamic) {
				continue
			}
			route = registeredRoute{Route: dynamic}
		}
		if destinationAllowed(destination, r, route) {
			byID[destination.ID] = publicDestination(r, destination)
		}
	}
	return byID
}

// Dynamic ancestors have labels but no static URLs. Evaluate their policies
// only if this request carries every route parameter the ancestor expects.
func (reg *registry) pageOnlyInTrail(r *web.Request, id string, route Route) bool {
	current := reg.routesByName[r.Route().Name].Destination
	if current == id {
		return true
	}
	for ancestor := reg.navByID[current].Parent; ancestor != ""; ancestor = reg.navByID[ancestor].Parent {
		if ancestor != id {
			continue
		}
		for segment := range strings.SplitSeq(route.Path, "/") {
			if !strings.HasPrefix(segment, "{") || !strings.HasSuffix(segment, "}") {
				continue
			}
			name, column, _ := strings.Cut(segment[1:len(segment)-1], ":")
			if r.PathValue(name) == "" || r.RouteField(name) != column {
				return false
			}
		}
		return true
	}
	return false
}

func (reg *registry) resolveSettings(r *web.Request, state *PanelState, byID map[string]NavigationItem) {
	if !state.HasModule(panelweb.SettingsID) {
		return
	}
	settings := reg.visibleSettings(r, byID)
	panelweb.StateData(state).Settings = settings
	if len(settings) == 0 {
		delete(byID, panelweb.SettingsID)
	}
	if !panelweb.HasSettingGroup(settings, SettingAppearance) {
		delete(byID, panelweb.AppearanceID)
	}
}

func (reg *registry) resolveNavigation(r *web.Request, state *PanelState) {
	runtime := panelweb.StateData(state)
	byID := reg.availableDestinations(r)
	reg.resolveSettings(r, state, byID)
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
		destination := reg.navRoutes[panelweb.AppearancePath].Destination
		if appearance, ok := byID[destination]; ok && appearance.URL == PanelURL(r, panelweb.AppearancePath) {
			state.Props["appearanceSettingsUrl"] = appearance.URL
		}

		return
	}
	// Native account routes remain outside the module router and its middleware.
	if name == "flint.admin.auth.account" || name == "flint.admin.auth.account.submit" {
		state.Breadcrumbs, state.ActiveURL = reg.accountAncestry(r, byID)
		return
	}
	state.Destination = reg.routesByName[name].Destination
	state.Breadcrumbs, state.ActiveURL = reg.ancestry(state.Destination, byID)
	current := r.URL.EscapedPath()
	landing := panelweb.SettingsLandingURL(panelweb.BasePath(r.Context()), runtime.Settings)
	for i := len(state.Breadcrumbs) - 1; i >= 0; i-- {
		item := state.Breadcrumbs[i]
		if item.URL == "" || item.URL == current || item.ID == panelweb.SettingsID && landing == current {
			continue
		}
		runtime.Back = item
		break
	}
}

func (reg *registry) accountAncestry(r *web.Request, byID map[string]NavigationItem) ([]NavigationItem, string) {
	trail, active := reg.ancestry(panelweb.SettingsID, byID)
	if len(trail) > 0 {
		last := &trail[len(trail)-1]
		if destination, ok := byID[last.ID]; ok {
			last.URL = destination.URL
		}
	}
	section := NavigationItem{ID: "flint.settings.security", Title: "Security", Titles: map[string]string{"ru": "Безопасность"}}
	if r.URL.Query().Get("section") == accountSectionName {
		section = NavigationItem{ID: "flint.settings.account", Title: "Account", Titles: map[string]string{"ru": "Учётная запись"}}
	}
	return append(trail, section), active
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
	return destinationAccess(destination, r, route) == nil
}

func destinationAccess(destination Navigation, r *web.Request, route registeredRoute) error {
	if !featuregate.Active(r.Context(), destination.Feature) || !featuregate.Active(r.Context(), route.Feature) {
		return resource.ErrNotFound
	}
	presentation := panelweb.CurrentPresentation(r.Context())
	if presentation.Document != nil && destination.Path != "" && !presentation.Document(destination.Path) {
		return resource.ErrForbidden
	}
	if destination.Authorize != nil {
		if err := destination.Authorize(r); err != nil {
			return err
		}
	}
	return routeAccess(r, route)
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
