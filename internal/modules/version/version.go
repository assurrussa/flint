// Package version displays the installed Flint version in the panel.
package version

import (
	"runtime/debug"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/buildversion"
	"github.com/assurrussa/flint/internal/panelweb"
)

// New displays the version of the installed Flint module.
func New() panelweb.Module {
	const id = "flint.version"

	info, _ := debug.ReadBuildInfo()
	current := buildversion.Flint(info)
	var development buildversion.Source
	if current == "" {
		development = buildversion.Development(info)
	}

	return panelweb.Module{
		ID:            id,
		Slots:         []panelweb.Slot{{ID: id, Position: panelweb.SlotFooter, Order: 10, ShowReadOnly: true}},
		ShareReadOnly: true,
		Share: func(_ *web.Request, state *panelweb.PanelState) error {
			state.Props["flintVersion"] = current
			if development.Revision != "" {
				state.Props["flintDevelopment"] = development
			}

			return nil
		},
	}
}
