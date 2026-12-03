package flint

import (
	"errors"
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/resource"
)

type panelHandler struct {
	config    Config
	version   string
	resources []resource.Compiled
}

// A distinct middleware type lets the group remove the host middleware without
// also removing this one.
type panelInertia struct {
	inertia.Middleware
}

func (m panelInertia) Handle(r *web.Request, next web.Next) *web.Response {
	return m.Middleware.Handle(r, func(r *web.Request) *web.Response {
		inertia.WithoutSSR(r)

		return next(r)
	})
}

func (h *panelHandler) register(router *routing.Router, _ *config.Config) {
	panel := router.Prefix(panelPath).Without(inertia.Middleware{}).Middleware(
		web.MiddlewareFunc(h.access),
		panelInertia{inertia.Middleware{
			RootView:       "flint::app",
			ErrorPage:      "Flint/Error",
			EncryptHistory: true,
			Version:        func(*web.Request) string { return h.version },
			Share:          h.share,
		}},
	)
	panel.Get("/", h.index)

	for _, compiled := range h.resources {
		resourceRoutes(panel, compiled)
	}
}

func (h *panelHandler) share(r *web.Request) (inertia.Props, error) {
	return inertia.Props{"navigation": h.navigation(r), "homeUrl": h.config.HomeURL}, nil
}

func (h *panelHandler) access(r *web.Request, next web.Next) *web.Response {
	res := h.authorized(r, next)

	return res.WithHeader("Cache-Control", "private, no-store")
}

func (h *panelHandler) authorized(r *web.Request, next web.Next) *web.Response {
	err := h.config.Authorize(r)
	switch {
	case err == nil:
		return next(r)
	case errors.Is(err, auth.ErrUnauthenticated):
		if r.ExpectsJSON() {
			return responseError(http.StatusUnauthorized, "Sign in to continue.")
		}

		return inertia.Location(h.config.LoginURL)
	case errors.Is(err, resource.ErrForbidden):
		return web.Abort(http.StatusForbidden)
	default:
		return web.Fail(err)
	}
}

type navigationItem struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

func (h *panelHandler) navigation(r *web.Request) []navigationItem {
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

func (h *panelHandler) index(r *web.Request) *web.Response {
	items := h.navigation(r)
	if len(items) == 0 {
		return web.Abort(http.StatusForbidden)
	}

	return web.Redirect(items[0].URL)
}
