package flint

import (
	"errors"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panelweb"
)

type (
	// NavigationBadge decorates a sidebar entry. Icon names come from Flint's
	// icon set. A positive Count takes precedence over a localized Text label.
	// Tone may be neutral (default), primary, success, warning or danger.
	NavigationBadge = panelweb.NavigationBadge
	// NavigationBadgeProvider returns an optional decoration for a visible destination ID.
	NavigationBadgeProvider = panelweb.NavigationBadgeProvider
)

// ResourceDestination returns the navigation ID for a registered resource.
func ResourceDestination(key string) string { return panelweb.ResourceIDPrefix + key }

// NavigationBadges asks the host for decorations on authorized, visible
// destinations. Any module can also contribute badges via [Module].NavigationBadges.
// The host must scope counts to the current viewer, and should return an empty
// badge if none applies. Role preview skips badge providers.
func NavigationBadges(resolve func(*web.Request, string) NavigationBadge) Module {
	return Module{
		ID: "flint.navigation-badges",
		Validate: func() error {
			if resolve == nil {
				return errors.New("flint: navigation badges require a resolver")
			}
			return nil
		},
		NavigationBadges: func(r *web.Request, destinationID string) (NavigationBadge, bool) {
			if resolve == nil {
				return NavigationBadge{}, false
			}
			badge := resolve(r, destinationID)
			return badge, !emptyNavigationBadge(badge)
		},
	}
}

func emptyNavigationBadge(badge NavigationBadge) bool {
	return badge.Icon == "" && badge.Count <= 0 && badge.Text == "" && len(badge.Texts) == 0
}

func shareNavigationBadges(r *web.Request, state *PanelState, providers []NavigationBadgeProvider) {
	badges := make(map[string]NavigationBadge)
	for _, item := range state.Navigation {
		for _, provider := range providers {
			badge, ok := provider(r, item.ID)
			if ok && !emptyNavigationBadge(badge) {
				badges[item.ID] = badge
			}
		}
	}
	// An empty result must also replace badges on a partial reload.
	state.Props["navigationBadges"] = badges
}
