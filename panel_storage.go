package flint

import (
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/view"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/modules/inbox"
	"github.com/assurrussa/flint/internal/modules/operations"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/workspace"
)

func (h *panelHandler) withTablePrefix(r *web.Request, next web.Next) *web.Response {
	registered := h.registry.routesByName[r.Route().Name]
	route := registered.Route
	ctx := panelstore.WithPrefix(r.Context(), h.config.TablePrefix)
	if registered.module == operations.ModuleID || registered.module == inbox.ModuleID || panelweb.IsUploadRoute(route) ||
		(panelweb.IsFileRoute(route) && route.Method == http.MethodPost) {
		// Avoid authorizing a file or background operation against a stale session or staff grant.
		// This must precede both principal resolution and panel admission.
		ctx = db.ReadFromWriter(ctx)
	}
	panelweb.LimitUpload(r, route)
	ctx = panelweb.WithBasePath(ctx, h.config.BasePath)
	if h.registry.modules[workspace.ModuleID] {
		ctx = workspace.Enable(ctx, h.workspaceGrid)
	}
	r = r.WithContext(adminauth.WithSessionCookie(ctx, h.operations.adminSessionCookie))
	return next(view.Share(r, "flintBasePath", h.config.BasePath))
}

func (h *panelHandler) workspaceGrid(r *web.Request, key string) bool {
	id := ResourceDestination(key)
	if _, registered := h.operations.resources[key]; !registered {
		if key != accessAdministratorsID || h.registry.navRoutes[accessAdministratorsPath].Page != accessAdministratorGridPage {
			return false
		}
		id = accessAdministratorsID
	}
	destination, ok := h.registry.navByID[id]
	return ok && destinationAllowed(destination, r, h.registry.navRoutes[destination.Path])
}
