// Package dashboard supplies the panel landing page.
package dashboard

import (
	"strings"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panelweb"
)

// New supplies the standard landing page and its resource links.
func New() panelweb.Module {
	const page = "Flint/Dashboard"

	return panelweb.Module{
		ID: "flint.dashboard", RootPage: page, Pages: []string{page},
		ShareReadOnly: true,
		Share: func(_ *web.Request, state *panelweb.PanelState) error {
			if state.Destination != panelweb.HomeDestination {
				return nil
			}
			links := make([]panelweb.NavigationItem, 0, len(state.Navigation))
			for _, item := range state.Navigation {
				if strings.HasPrefix(item.ID, panelweb.ResourceIDPrefix) {
					links = append(links, item)
				}
			}
			state.Props["resources"] = links

			return nil
		},
	}
}
