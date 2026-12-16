package flint

import (
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panelregistry"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

// ResourceListLink is an immutable selection of rows from a registered resource.
type ResourceListLink = panelweb.ResourceListLink

// ResourceLink declares a list target by its public key. Resolve it with URL
// inside a panel request to use the current base path and destination policy.
func ResourceLink(key string) ResourceListLink {
	return panelweb.ResourceLink(key)
}

func (h *panelHandler) withResourceLinks(r *web.Request) *web.Request {
	ctx := panelweb.WithListLinks(r.Context(), func(key string) (string, laravelmodel.Compiled, error) {
		compiled := h.operations.resources[key]
		dest, ok := h.registry.NavByID[ResourceDestination(key)]
		if !ok || compiled == nil || dest.Path == "" {
			return "", nil, resource.ErrNotFound
		}
		route, ok := h.registry.NavRoutes[dest.Path]
		if !ok || route.Destination != dest.ID {
			return "", nil, resource.ErrNotFound
		}
		if err := panelregistry.DestinationAccess(dest, r, route); err != nil {
			if accesscheck.IsPolicyDenial(err) {
				return "", nil, resource.ErrForbidden
			}
			return "", nil, err
		}
		return PanelURL(r, dest.Path), compiled, nil
	})
	return r.WithContext(ctx)
}
