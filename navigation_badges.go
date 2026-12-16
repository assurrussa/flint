package flint

import (
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/modules/sidebar"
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
	return sidebar.Badges(resolve)
}
