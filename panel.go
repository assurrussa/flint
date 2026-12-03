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

const (
	settingsKey    = "settings"
	appearancePath = "/settings/appearance"
)

type panelHandler struct {
	config    Config
	version   string
	resources []resource.Compiled
}

func (h *panelHandler) register(router *routing.Router, _ *config.Config) {
	panel := router.Prefix(panelPath).Without(inertia.Middleware{}).Middleware(web.MiddlewareFunc(h.access))
	panel.Inertia("/", "Flint/Dashboard")
	panel.Inertia(appearancePath, "Flint/Settings/Appearance")
	panel.Patch(appearancePath, h.saveAppearance)
	panel.Post(appearancePath+"/mode", h.saveMode)

	for _, compiled := range h.resources {
		resourceRoutes(panel, compiled)
	}

	panel.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}

func (h *panelHandler) access(r *web.Request, next web.Next) *web.Response {
	res := h.authorized(r, next)

	return res.WithHeader("Cache-Control", "private, no-store")
}

func (h *panelHandler) authorized(r *web.Request, next web.Next) *web.Response {
	err := h.config.Authorize(r)
	switch {
	case err == nil:
		if isPanelMutation(r) {
			return next(r)
		}

		return h.render(r, next, true)
	case errors.Is(err, auth.ErrUnauthenticated):
		if r.ExpectsJSON() {
			return responseError(http.StatusUnauthorized, "Sign in to continue.")
		}

		return inertia.Location(h.config.LoginURL)
	case errors.Is(err, resource.ErrForbidden):
		denied := func(*web.Request) *web.Response { return web.Abort(http.StatusForbidden) }
		if r.ExpectsJSON() {
			return denied(r)
		}

		return h.render(r, denied, false)
	default:
		return web.Fail(err)
	}
}

func isPanelMutation(r *web.Request) bool {
	return r.Method != http.MethodGet && r.Method != http.MethodHead &&
		r.ExpectsJSON() && r.Header.Get("X-Inertia") == ""
}

type navigationItem struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

type appearanceView struct {
	appearance.Preference
	Project        appearance.Project `json:"project"`
	CanEditProject bool               `json:"canEditProject"`
}

func (h *panelHandler) render(r *web.Request, next web.Next, authorized bool) *web.Response {
	middleware := inertia.Middleware{
		RootView:       "flint::app",
		ErrorPage:      "Flint/Error",
		EncryptHistory: true,
		Version:        func(*web.Request) string { return h.version },
	}

	return middleware.Handle(r, func(r *web.Request) *web.Response {
		inertia.WithoutSSR(r)
		inertia.Share(r, "homeUrl", h.config.HomeURL)
		if err := h.shareAppearance(r, authorized); err != nil {
			return web.Fail(err)
		}

		return next(r)
	})
}

func (h *panelHandler) shareAppearance(r *web.Request, authorized bool) error {
	view := appearanceView{Project: appearance.DefaultProject(), Preference: appearance.DefaultPreference()}
	if authorized {
		project, preference, err := appearance.Read(r, auth.ID(r))
		if err != nil {
			return err
		}

		canEdit := h.authorizeAppearance(r) == nil
		view = appearanceView{Project: project, Preference: preference, CanEditProject: canEdit}
		inertia.Share(r, "appearance", view)
		h.shareNavigation(r)
	}

	inertia.ViewData(r, "palette", view.Project.Palette)
	inertia.ViewData(r, "mode", view.Mode)

	return nil
}

func (h *panelHandler) shareNavigation(r *web.Request) {
	resources := h.resourceLinks(r)
	navigation := make([]navigationItem, 0, len(resources)+2)
	navigation = append(navigation, navigationItem{Title: "Home", URL: panelPath})
	navigation = append(navigation, resources...)
	navigation = append(navigation, navigationItem{Title: "Appearance", URL: panelPath + appearancePath})
	inertia.Share(r, "navigation", navigation)
	if r.URL.Path == panelPath || r.URL.Path == panelPath+"/" {
		inertia.Share(r, "resources", resources)
	}
}

func (h *panelHandler) resourceLinks(r *web.Request) []navigationItem {
	items := make([]navigationItem, 0, len(h.resources))
	for _, compiled := range h.resources {
		if err := compiled.Authorize(r, resource.List); err != nil {
			continue
		}

		definition := compiled.Definition()
		items = append(items, navigationItem{Title: definition.Title, URL: panelPath + "/" + definition.Key})
	}

	return items
}
