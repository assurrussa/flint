package flint

import (
	"errors"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panelweb"
)

// NavigationBadge decorates a sidebar entry. Icon names come from Flint's
// icon set. A positive Count takes precedence over a localized Text label.
// Tone may be neutral (default), primary, success, warning or danger.
type NavigationBadge struct {
	Icon  string            `json:"icon,omitempty"`
	Count int               `json:"count,omitempty"`
	Text  string            `json:"text,omitempty"`
	Texts map[string]string `json:"texts,omitempty"`
	Tone  string            `json:"tone,omitempty"`
}

// ResourceDestination returns the navigation ID for a registered resource.
func ResourceDestination(key string) string { return panelweb.ResourceIDPrefix + key }

// NavigationBadges asks the host for decorations on authorized, visible
// destinations. The host must scope counts to the current viewer, and should
// return an empty badge if none applies. Role preview skips this callback.
func NavigationBadges(resolve func(*web.Request, string) NavigationBadge) Module {
	return Module{
		ID: "flint.navigation-badges",
		Validate: func() error {
			if resolve == nil {
				return errors.New("flint: navigation badges require a resolver")
			}
			return nil
		},
		Share: func(r *web.Request, state *PanelState) error {
			badges := make(map[string]NavigationBadge)
			for _, item := range state.Navigation {
				badge := resolve(r, item.ID)
				if badge.Icon != "" || badge.Count > 0 || badge.Text != "" || len(badge.Texts) > 0 {
					badges[item.ID] = badge
				}
			}
			// An empty result must also replace badges on a partial reload.
			state.Props["navigationBadges"] = badges

			return nil
		},
	}
}
