package flint

import (
	"errors"
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/appearance"
	"github.com/assurrussa/flint/resource"
)

type panelHandler struct {
	config   Config
	version  string
	registry *registry
}

func (h *panelHandler) register(router *routing.Router, _ *config.Config) {
	panel := router.Prefix(panelPath).Without(inertia.Middleware{}).Middleware(web.MiddlewareFunc(h.access))
	panel.Inertia("/", h.registry.root).Name(rootRouteName)
	for _, route := range h.registry.routes {
		panel.Match([]string{route.Method}, route.Path, route.Handler).Name(route.name)
	}
	panel.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}

func (h *panelHandler) access(r *web.Request, next web.Next) *web.Response {
	authorized := false
	res := web.Handler(func(r *web.Request) *web.Response {
		return h.authorized(r, next, &authorized)
	}).Respond(r)
	if res.Status >= http.StatusInternalServerError {
		res = h.serverFailure(r, res, authorized)
	}
	if res.Status >= http.StatusBadRequest && res.Status < http.StatusInternalServerError &&
		r.Method != http.MethodGet && r.Method != http.MethodHead && isInertiaForm(r) {
		// A rejection from the write itself is conclusive. An error returned
		// later by the redirect's GET may follow a committed write.
		res.WithHeader("X-Flint-Form-Rejected", "1")
	}

	return res.WithHeader("Cache-Control", "private, no-store")
}

func (h *panelHandler) authorized(r *web.Request, next web.Next, authorized *bool) *web.Response {
	err := h.config.Authorize(r)
	panelAuthorized := err == nil
	if panelAuthorized {
		route := h.registry.routesByName[r.Route().Name]
		if route.Authorize != nil {
			err = route.Authorize(r)
		}
	}
	switch {
	case err == nil:
		*authorized = true
		if isPanelMutation(r) {
			return next(r)
		}

		return h.render(r, next, true)
	case errors.Is(err, auth.ErrUnauthenticated):
		if r.ExpectsJSON() {
			return responseError(r, http.StatusUnauthorized, "Sign in to continue.")
		}

		return inertia.Location(h.config.LoginURL)
	case errors.Is(err, resource.ErrForbidden):
		denied := func(r *web.Request) *web.Response { return panelRejection(r, http.StatusForbidden, "Access denied.") }
		if r.ExpectsJSON() {
			return denied(r)
		}

		return h.render(r, denied, panelAuthorized)
	default:
		return web.Fail(err)
	}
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
	if isInertiaForm(r) && r.Method != http.MethodGet && r.Method != http.MethodHead {
		// The redirect's GET builds the page and its shared state.
		return next(r)
	}
	state, err := h.state(r, authorized)
	if err != nil {
		// Report errors from building shared props through Laravel, just like
		// errors returned by the panel's route handler.
		return web.Handler(func(*web.Request) *web.Response { return web.Fail(err) }).Respond(r)
	}
	for key, value := range state.Props {
		inertia.Share(r, key, value)
	}
	for key, value := range state.ViewData {
		inertia.ViewData(r, key, value)
	}
	if state.HasModule(settingsID) {
		r = withSettings(r, state.settings)
	}

	return next(withNoticeLocale(r, state.Locale))
}

func (h *panelHandler) state(r *web.Request, authorized bool) (*PanelState, error) {
	state := &PanelState{
		Locale: "en", LocaleRevision: "0", modules: h.registry.modules,
		Props: inertia.Props{"homeUrl": h.config.HomeURL}, ViewData: make(map[string]any),
		SlotProps:  make(map[string]inertia.Props),
		appearance: appearanceView{Project: appearance.DefaultProject(), Preference: appearance.DefaultPreference()},
	}
	if authorized {
		if err := h.shareModules(r, state); err != nil {
			return nil, err
		}
	}
	state.Props["locale"] = state.Locale
	state.Props["localeRevision"] = state.LocaleRevision
	state.Props["feedbackMessages"] = feedbackMessagesProp(state.Locale, state.LocaleRevision)
	state.Props["nativeForms"] = supportsInertiaForms(r)
	state.Props["appearance"] = state.appearance
	state.ViewData["locale"] = state.Locale
	state.ViewData["palette"] = state.appearance.Project.Palette
	state.ViewData["mode"] = state.appearance.Mode

	return state, nil
}

func (h *panelHandler) shareModules(r *web.Request, state *PanelState) error {
	state.settings = h.registry.visibleSettings(r)
	h.registry.resolveNavigation(r, state)
	for _, module := range h.registry.ordered {
		if module.Share != nil {
			if err := module.Share(r, state); err != nil {
				return err
			}
		}
	}
	state.Props["navigation"] = state.Navigation
	state.Props["activeUrl"] = state.ActiveURL
	state.Props["slots"] = h.registry.slots
	for id := range state.SlotProps {
		if h.registry.slotOwners[id] == "" && !hasSettingID(state.settings, id) {
			delete(state.SlotProps, id)
		}
	}
	if len(state.SlotProps) != 0 {
		state.Props["slotProps"] = state.SlotProps
	}

	return nil
}

func (reg *registry) resolveNavigation(r *web.Request, state *PanelState) {
	byID := make(map[string]NavigationItem, len(reg.navigation))
	showAppearance := !state.HasModule(settingsID) || hasSettingGroup(state.settings, SettingAppearance)
	for _, destination := range reg.navigation {
		if destination.ID == appearanceID && !showAppearance {
			continue
		}
		if destination.ID == settingsID && state.HasModule(settingsID) && len(state.settings) == 0 {
			continue
		}
		if destination.allowed(r, reg.navRoutes[destination.Path]) {
			byID[destination.ID] = destination.public()
		}
	}

	state.Navigation = make([]NavigationItem, 0, len(byID))
	for _, destination := range reg.navigation {
		item, ok := byID[destination.ID]
		if !ok {
			continue
		}
		if parent, ok := byID[item.Parent]; !ok || reg.navByID[parent.ID].Hidden {
			item.Parent = ""
		}
		isProfile := state.HasModule(profileID) && destination.ID == profileID && destination.Path == profilePath
		if !destination.Hidden || isProfile {
			state.searchItems = append(state.searchItems, item)
		}
		if !destination.Hidden {
			state.Navigation = append(state.Navigation, item)
		}
	}

	name := r.Route().Name
	if name == rootRouteName {
		state.Destination = HomeDestination
		state.ActiveURL = panelPath

		return
	}
	state.Destination = reg.routesByName[name].Destination
	state.Breadcrumbs, state.ActiveURL = reg.ancestry(state.Destination, byID)
}

func (destination Navigation) allowed(r *web.Request, route registeredRoute) bool {
	return (destination.Authorize == nil || destination.Authorize(r) == nil) &&
		(route.Authorize == nil || route.Authorize(r) == nil)
}

func (destination Navigation) public() NavigationItem {
	return NavigationItem{
		ID: destination.ID, Title: destination.Title, Titles: destination.Titles,
		URL: panelURL(destination.Path), Parent: destination.Parent,
	}
}

func panelURL(path string) string {
	switch path {
	case "":
		return ""
	case "/":
		return panelPath
	default:
		return panelPath + path
	}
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
