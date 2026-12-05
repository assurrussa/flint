// Package breadcrumbs contributes the panel breadcrumbs.
package breadcrumbs

import (
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panelweb"
)

// New displays the authorized hierarchy of the current page.
func New() panelweb.Module {
	const id = "flint.breadcrumbs"

	return panelweb.Module{
		ID:            id,
		Slots:         []panelweb.Slot{{ID: id, Position: panelweb.SlotBreadcrumbs, Order: 10, ShowReadOnly: true}},
		ShareReadOnly: true,
		Share: func(_ *web.Request, state *panelweb.PanelState) error {
			if len(state.Breadcrumbs) != 0 {
				state.Props["breadcrumbs"] = state.Breadcrumbs
			}

			return nil
		},
	}
}
