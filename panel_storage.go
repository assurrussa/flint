package flint

import (
	"context"
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/view"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/modules/inbox"
	"github.com/assurrussa/flint/internal/modules/operations"
	"github.com/assurrussa/flint/internal/panelregistry"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/workspace"
)

func (h *panelHandler) withTablePrefix(r *web.Request, next web.Next) *web.Response {
	registered := h.registry.RoutesByName[r.Route().Name]
	route := registered.Route
	ctx := panelstore.WithPrefix(r.Context(), h.config.TablePrefix)
	if registered.Module == operations.ModuleID || registered.Module == inbox.ModuleID || panelweb.IsUploadRoute(route) ||
		(panelweb.IsFileRoute(route) && route.Method == http.MethodPost) {
		// Avoid authorizing a file or background operation against a stale session or staff grant.
		// This must precede both principal resolution and panel admission.
		ctx = db.ReadFromWriter(ctx)
	}
	panelweb.LimitUpload(r, route)
	ctx = panelweb.WithBasePath(ctx, h.config.BasePath)
	ctx = context.WithValue(ctx, panelRoutesKey{}, h)
	if h.registry.Modules[workspace.ModuleID] {
		ctx = workspace.Enable(ctx, h.workspaceGridDestination, h.workspaceDestinationAllowed)
	}
	r = r.WithContext(adminauth.WithSessionCookie(ctx, h.operations.adminSessionCookie))
	return next(view.Share(r, "flintBasePath", h.config.BasePath))
}

func (h *panelHandler) workspaceGridDestination(key string) string {
	if custom, ok := h.operations.workspaceGrids[key]; ok {
		return custom
	}
	if _, registered := h.operations.resources[key]; registered {
		return ResourceDestination(key)
	}
	if key == accessAdministratorsID && h.registry.NavRoutes[accessAdministratorsPath].Page == accessAdministratorGridPage {
		return accessAdministratorsID
	}
	return ""
}

func (h *panelHandler) workspaceDestinationAllowed(r *web.Request, id string) bool {
	destination, ok := h.registry.NavByID[id]
	return ok && panelregistry.DestinationAllowed(destination, r, h.registry.NavRoutes[destination.Path])
}
