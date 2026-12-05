package flint

import (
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
	return panelweb.URL(panelweb.BasePath(r.Context()), path)
}
