// Package search contributes navigation search to the panel.
package search

import (
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panelweb"
)

// New adds keyboard-accessible navigation search for authorized pages.
func New() panelweb.Module {
	const id = "flint.search"

	return panelweb.Module{
		ID:            id,
		Slots:         []panelweb.Slot{{ID: id, Position: panelweb.SlotHeader, Order: 10, ShowReadOnly: true}},
		ShareReadOnly: true,
		Share: func(_ *web.Request, state *panelweb.PanelState) error {
			state.Props["searchItems"] = panelweb.StateData(state).SearchItems

			return nil
		},
	}
}
