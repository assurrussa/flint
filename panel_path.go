package flint

import (
	"context"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panelweb"
)

// URL returns the configured URL of a panel-relative route, for example
// panel.URL("/settings/profile"). An empty path or "/" returns the panel home.
func (p *Panel) URL(path string) string {
	return panelweb.URL(p.config.BasePath, path)
}

func (h *panelHandler) url(path string) string {
	return h.panel.URL(path)
}

// PanelURL returns the URL of a panel-relative route within a module handler
// or share hook. Host-owned routes should use Panel.URL instead.
func PanelURL(r *web.Request, path string) string {
	return PanelURLFromContext(r.Context(), path)
}

// PanelURLFromContext returns a panel-relative URL for a request-bound
// callback, including the narrowed panel base during role preview.
func PanelURLFromContext(ctx context.Context, path string) string {
	return panelweb.URL(panelweb.BasePath(ctx), path)
}

// PanelMutationURL returns a panel-relative action URL when the request has
// mutation capabilities, or an empty string for a read-only request. Check
// permission for the action before sharing the URL and when handling it.
func PanelMutationURL(r *web.Request, path string) string {
	return panelweb.MutationURL(r.Context(), PanelURL(r, path))
}

// PanelBack returns the nearest accessible ancestor with a link, or the zero
// item when the current request has no ancestor. It is resolved once per
// authorized page from the same hierarchy used for breadcrumbs.
func PanelBack(r *web.Request) NavigationItem {
	return panelweb.NavigationBack(r)
}
