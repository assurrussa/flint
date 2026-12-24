package flint

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/inspector"
	"github.com/assurrussa/flint/internal/accesscheck"
	intadminauth "github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/appearance"
	"github.com/assurrussa/flint/internal/featuregate"
	"github.com/assurrussa/flint/internal/locale"
	accessmodule "github.com/assurrussa/flint/internal/modules/access"
	modadminauth "github.com/assurrussa/flint/internal/modules/adminauth"
	"github.com/assurrussa/flint/internal/modules/dashboard"
	"github.com/assurrussa/flint/internal/modules/search"
	"github.com/assurrussa/flint/internal/modules/sidebar"
	"github.com/assurrussa/flint/internal/panelregistry"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

type panelHandler struct {
	admin      *modadminauth.Handler
	panel      *Panel
	config     panelConfig
	version    string
	registry   *registry
	operations *panelOperations
	invitation *invitationPanel
}

func (h *panelHandler) register(router *routing.Router, _ *config.Config) {
	h.admin = h.adminHandler()
	group := router.Prefix(h.config.BasePath).Without(inertia.Middleware{}).Middleware(web.MiddlewareFunc(h.withTablePrefix))
	panel := group.Middleware(web.MiddlewareFunc(h.requireAccessInitialization))
	if h.config.independentAuth {
		panel = h.admin.RegisterRoutes(group, h.requireAccessInitialization, h.panelSessions)
	}
	panel = panel.Middleware(web.MiddlewareFunc(h.access))
	if observe := h.config.Inspector; observe != nil {
		root := observe.Document(func(*web.Request) *web.Response { return inertia.Render(h.registry.Root) })
		panel.Get("/", root).Name(rootRouteName)
	} else {
		panel.Inertia("/", h.registry.Root).Name(rootRouteName)
	}
	for _, route := range h.registry.Routes {
		handler := route.Handler
		if observe := h.config.Inspector; observe != nil && route.Method == http.MethodGet && route.Page != "" {
			handler = observe.Document(handler)
		}
		endpoint := panel.Match([]string{route.Method}, route.Path, handler).Name(route.Name)
		if route.Precognition != nil {
			endpoint.Precognitive()
		}
	}
	if h.config.BasePath != "/" {
		panel.Fallback(func(*web.Request) *web.Response { return web.Abort(http.StatusNotFound) })
	}
}

func (h *panelHandler) panelSessions(r *web.Request, next web.Next) *web.Response {
	if r.Method == http.MethodGet {
		name := r.Route().Name
		if name != rootRouteName && !h.registry.RoutesByName[name].Document {
			return intadminauth.BackgroundSessions(r, next)
		}
	}
	return intadminauth.Sessions(r, next)
}

func (h *panelHandler) requireAccessInitialization(r *web.Request, next web.Next) *web.Response {
	if h.operations.serverUnavailable.Load() {
		return web.Abort(http.StatusServiceUnavailable).WithHeader("Cache-Control", "private, no-store").WithHeader("Retry-After", "1")
	}
	if h.operations.needsServerRuntime && !h.operations.serverRuntimeStarted.Load() &&
		!h.panel.allowsAutonomousColdStart() && h.operations.runtimeMissingLogged.CompareAndSwap(false, true) {
		slog.ErrorContext(r.Context(),
			"flint: Access, IndependentAuth or module background runtime was not started; "+
				"start HTTP servers with panel.Run(options) or panel.RunServerRuntime instead of bare laravel.Run",
			"base_path", h.config.BasePath,
		)
	}
	if h.config.access == nil || h.panel.accessRuntime().Initialized() || h.panel.allowsAutonomousColdStart() {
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
	ssoUnavailable := false
	res := web.Handler(func(request *web.Request) *web.Response {
		principal, admitted, err := h.resolvePrincipal(request)
		if err != nil {
			if h.config.independentAuth && errors.Is(err, adminauth.ErrSSOUnavailable) {
				ssoUnavailable = true
				return web.Abort(http.StatusServiceUnavailable)
			}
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
	if ssoUnavailable {
		res = h.ssoFailure(r)
	} else if res.Status >= http.StatusInternalServerError {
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
	route := h.registry.RoutesByName[r.Route().Name]
	// Select the middleware of the actual mount before a route extension
	// sets the name of the source page for links and breadcrumbs.
	if r.Route().Name == rootRouteName {
		route.Middleware = h.registry.RootMiddleware
	}
	if err == nil && h.config.access != nil {
		r, err = h.bindWebAccess(r, route)
	}
	if prepare := panelweb.RoutePreparation(route.Route); err == nil && prepare != nil {
		var failure *web.Response
		r, failure = prepare(r, h.admin.Target)
		if failure != nil {
			return failure
		}
	}
	state.request = r
	panelAuthorized := err == nil
	if accesscheck.AllowsMutation(r.Context()) && h.admin.FirstReturn(r) && panelAuthorized {
		defer func() {
			if result.Status == http.StatusForbidden || result.Status == http.StatusNotFound {
				result = modadminauth.Redirect(h.url("/"))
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
	case errors.Is(err, access.ErrUnavailable):
		return web.Abort(http.StatusServiceUnavailable)
	case errors.Is(err, auth.ErrUnauthenticated):
		return h.signIn(r)
	case errors.Is(err, resource.ErrNotFound):
		return web.Abort(http.StatusNotFound)
	case errors.Is(err, resource.ErrForbidden), errors.Is(err, access.ErrDenied):
		denied := func(r *web.Request) *web.Response {
			return panelweb.PanelRejection(r, http.StatusForbidden, "Access denied.")
		}
		if r.ExpectsJSON() || panelweb.IsAPIRoute(route.Route) {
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
	return panelweb.CheckRouteAccess(r, route.Route)
}

func (ops *panelOperations) withPartition(ctx context.Context, principal Principal) context.Context {
	if cfg := ops.background; cfg != nil && cfg.Scope() != nil && accesscheck.AllowsMutation(ctx) {
		partition, scopeErr := cfg.Scope().Current(panelstore.OperationWriter(ctx), principal)
		if scopeErr != nil {
			partition = ""
		}
		// Preserve an unresolved host partition so scoped writes can fail closed.
		ctx = panelstore.WithPartition(ctx, partition)
	}
	return ctx
}

func (h *panelHandler) runAuthorizedRoute(r *web.Request, route registeredRoute, next web.Next) *web.Response {
	principal, _ := PrincipalFrom(r)
	ctx := h.panel.withJournal(r.Context(), principal, true)
	ctx = h.operations.withPartition(ctx, principal)
	r = r.WithContext(context.WithValue(ctx, verifiedPanelRequest{}, accessIdentity{h.panel, principal}))
	final := func(req *web.Request) *web.Response {
		req = h.withResourceLinks(req)
		if req.IsAttemptingPrecognition() {
			if !req.IsPrecognitive() || route.Precognition == nil {
				return web.Abort(http.StatusMethodNotAllowed)
			}
			return route.Precognition(req)
		}
		if panelweb.IsFileRoute(route.Route) || panelweb.IsAPIRoute(route.Route) || isPanelMutation(req) ||
			(h.isAccessRoute(route) && req.Method == http.MethodPost) {
			return next(req)
		}

		return h.render(req, next, true)
	}
	return applyRouteMiddleware(r, route.Middleware, final)
}

func (h *panelHandler) bindWebAccess(r *web.Request, route registeredRoute) (*web.Request, error) {
	return h.panel.accessService().BindWebAccess(r, h.isAccessRoute(route), route.Permission)
}

func (h *panelHandler) isAccessRoute(route registeredRoute) bool {
	return accessmodule.IsRoute(h.registry.Modules[accessModuleID], route.Route)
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
		if response := modadminauth.EnhancedSignInRequired(r); response != nil {
			return response
		}
	}
	if r.Header.Get("X-Inertia") == "" && r.ExpectsJSON() {
		return panelweb.ResponseError(r, http.StatusUnauthorized, "Sign in to continue.")
	}

	loginURL := h.config.LoginURL
	if h.config.independentAuth && intadminauth.ForegroundNavigation(r) && h.registry.RoutesByName[r.Route().Name].Page != "" {
		loginURL = h.admin.LoginReturningTo(r.URL.RequestURI())
	}
	return inertia.Location(loginURL)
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
	if observe := h.config.Inspector; observe != nil && authorized && r.Method == http.MethodGet {
		name := r.Route().Name
		route := h.registry.RoutesByName[name]
		scope := inspector.Scope{Page: route.Path}
		if name == rootRouteName {
			scope.Page = "/"
		}
		if route.Module == "flint.crud" {
			scope.Resource, _, _ = strings.Cut(strings.TrimPrefix(route.Path, "/"), "/")
		}
		if (name == rootRouteName || route.Page != "") && !h.panel.accessService().Superseded(r.Context()) {
			r = observe.Begin(r, scope)
		}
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
	if state.Props[panelweb.OperationCenterProp] != nil {
		r = panelweb.WithOperations(r)
	}
	r = panelweb.WithPageNavigation(r, state)
	r = panelweb.WithNoticeLocale(r, state.Locale)
	r = panelweb.WithSupportedLocales(r, panelLocaleCodes(state))
	r = panelweb.WithNoticeMessages(r, panelweb.StateData(state).LocaleMessages)
	if authorized && accesscheck.AllowsMutation(r.Context()) && h.config.independentAuth &&
		r.Method == http.MethodGet && r.Session().Exists(modadminauth.GuestAuthNoticeKey) {
		panelweb.FlashNotice(r, panelweb.Notice(r, "warning", modadminauth.GuestAuthNotice))
		r.Session().Forget(modadminauth.GuestAuthNoticeKey)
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
	runtime.Modules = h.registry.Modules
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
	if len(h.config.Icons) > 0 {
		state.Props["icons"] = h.config.Icons
	}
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
	h.registry.ResolveNavigation(r, state)
	presentation := panelweb.CurrentPresentation(r.Context())
	for _, module := range h.registry.Ordered {
		if module.Share != nil && (presentation.Module == nil || presentation.Module(module)) {
			if err := module.Share(panelweb.WithNoticeLocale(r, state.Locale), state); err != nil {
				return err
			}
		}
	}
	localizedReq := panelweb.WithSupportedLocales(panelweb.WithNoticeLocale(r, state.Locale), panelLocaleCodes(state))
	if presentation.Module == nil {
		if err := sidebar.ShareHeaderLinks(localizedReq, state, h.registry.HeaderLinks); err != nil {
			return err
		}
		dashboard.ShareWidgets(localizedReq, state, h.registry.Widgets, h.operations.resources)
		if len(h.registry.BadgeProviders) > 0 {
			sidebar.ShareBadges(localizedReq, state, h.registry.BadgeProviders)
		}
		if len(h.registry.SearchProviders) > 0 && h.registry.Modules["flint.search"] && !h.registry.Modules["flint.record-navigation"] {
			state.Props["recordNavigation"] = map[string]any{
				search.URLKey:  panelweb.URL(panelweb.BasePath(r), search.ProvidersPath),
				"resources":    []string{},
				"badgeSeconds": 0,
			}
		}
	}
	state.Navigation = panelweb.LocalizeNavigation(localizedReq.Context(), state.Navigation)
	state.Props["navigation"] = state.Navigation
	state.Props["activeUrl"] = state.ActiveURL
	slots, allowedSlots := panelregistry.FilterRequestSlots(r, h.registry.Slots, presentation.Slot, state.Destination)
	state.Props["slots"] = slots
	if presentation.Props != nil {
		presentation.Props(state.Locale, state.Props)
	}
	for id := range state.SlotProps {
		if !allowedSlots[id] && !panelregistry.HasSettingID(runtime.Settings, id) {
			delete(state.SlotProps, id)
		}
	}
	if len(state.SlotProps) != 0 {
		state.Props["slotProps"] = state.SlotProps
	}

	return nil
}

func panelLocaleCodes(state *PanelState) []string {
	raw, ok := state.Props["locales"]
	if !ok {
		return nil
	}
	options, ok := raw.([]locale.Spec)
	if !ok || len(options) == 0 {
		return nil
	}
	codes := make([]string, 0, len(options))
	for _, option := range options {
		if option.Code != "" {
			codes = append(codes, option.Code)
		}
	}
	return codes
}
