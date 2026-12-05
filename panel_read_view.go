package flint

import (
	"errors"
	"net/http"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const readViewRoutePrefix = "flint.read-view."

// registerReadView publishes only declared read handlers under a separate
// namespace. Normal routes and authentication cookies are not replaced.
func (h *panelHandler) registerReadView(router *routing.Router, view *panelweb.ReadView) {
	router.Get(view.Pattern, func(*web.Request) *web.Response {
		root := h.registry.root
		if root != "Flint/Dashboard" {
			root = rootPage
		}
		return inertia.Render(root)
	}).Name(readViewRoutePrefix + rootRouteName)
	for _, route := range h.registry.routes {
		switch route.Method {
		case http.MethodGet:
			if route.ReadOnlyView {
				router.Get(view.Pattern+route.Path, route.Handler).Name(readViewRoutePrefix + route.name)
			}
		case http.MethodPost, http.MethodPatch, http.MethodPut, http.MethodDelete:
			router.Match([]string{route.Method}, view.Pattern+route.Path, denyReadViewWrite)
		}
	}
	router.Match([]string{http.MethodPost, http.MethodPatch, http.MethodPut, http.MethodDelete},
		view.Pattern, denyReadViewWrite)
	// Do not fall through to a broader host catch-all for an unregistered
	// document or action inside this namespace.
	router.Match([]string{
		http.MethodGet, http.MethodOptions, http.MethodPost,
		http.MethodPatch, http.MethodPut, http.MethodDelete, http.MethodConnect, http.MethodTrace,
	},
		view.Namespace+"/{readViewRemainder...}", func(r *web.Request) *web.Response {
			if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
				return web.Abort(http.StatusNotFound)
			}
			return denyReadViewWrite(r)
		})
}

func denyReadViewWrite(*web.Request) *web.Response { return web.Abort(http.StatusForbidden) }

func (h *panelHandler) authorizeReadView(r *web.Request, next web.Next, authorized *bool) *web.Response {
	if err := h.panelAdmission(r); err != nil {
		return web.Abort(http.StatusForbidden)
	}
	principal, err := verifiedPrincipal(r.Context())
	if err != nil {
		return readViewFailure(err)
	}
	ctx, err := h.panel.bindAccess(r.Context(), principal)
	if err != nil {
		return readViewFailure(err)
	}
	view := h.registry.readView
	r, err = view.Bind(r.WithContext(ctx), h.returnTarget)
	if err != nil {
		return readViewFailure(err)
	}
	r = r.WithContext(panelweb.WithReadOnly(r.Context()))
	route := r.Route()
	route.Name = strings.TrimPrefix(route.Name, readViewRoutePrefix)
	r.SetRoute(route)
	declared := h.registry.routesByName[route.Name]
	*authorized = true
	if err := destinationAccess(h.registry.navByID[declared.Destination], r, declared); err != nil {
		if !isPolicyDenial(err) {
			return readViewFailure(err)
		}
		return h.render(r, denyReadViewWrite, true)
	}
	return h.render(r, next, true)
}

func readViewFailure(err error) *web.Response {
	if errors.Is(err, resource.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	if isPolicyDenial(err) {
		return web.Abort(http.StatusForbidden)
	}
	return web.Abort(http.StatusServiceUnavailable)
}

func (h *panelHandler) shareReadOnlyLayout(r *web.Request, state *PanelState) {
	if notice, ok := panelweb.NoticeForLayout(r.Context(), state.Locale); ok {
		state.Props["layoutNotice"] = notice
	}
	state.Props["readOnly"] = true
	state.Props["dashboardUrl"] = PanelURL(r, "/")
	state.Props["homeUrl"] = ""
	// The shell renders the same built-in slots in the same positions. Keep
	// only slots whose built-in implementation has no live write controls.
	slots := make(map[string][]Slot)
	for _, position := range []string{panelweb.SlotSidebar, panelweb.SlotBreadcrumbs, panelweb.SlotHeader, panelweb.SlotFooter} {
		for _, slot := range h.registry.slots[position] {
			if slot.ShowReadOnly {
				slots[position] = append(slots[position], slot)
			}
		}
	}
	state.Props["slots"] = slots
}
