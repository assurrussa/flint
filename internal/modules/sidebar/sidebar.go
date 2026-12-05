// Package sidebar contributes the panel navigation slot.
package sidebar

import "github.com/assurrussa/flint/internal/panelweb"

// New adds the navigation drawer and desktop sidebar.
func New() panelweb.Module {
	const id = "flint.sidebar"

	return panelweb.Module{
		ID:    id,
		Slots: []panelweb.Slot{{ID: id, Position: panelweb.SlotSidebar, Order: 10, ShowReadOnly: true}},
	}
}
