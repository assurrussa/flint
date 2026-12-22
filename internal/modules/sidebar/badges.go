package sidebar

import (
	"errors"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panelweb"
)

// Badges asks the host for decorations on authorized, visible
// destinations. Any module can also contribute badges via [panelweb.Module].NavigationBadges.
// The host must scope counts to the current viewer, and should return an empty
// badge if none applies. Role preview skips badge providers.
func Badges(resolve func(*web.Request, string) panelweb.NavigationBadge) panelweb.Module {
	return panelweb.Module{
		ID: "flint.navigation-badges",
		Validate: func() error {
			if resolve == nil {
				return errors.New("flint: navigation badges require a resolver")
			}
			return nil
		},
		NavigationBadges: func(r *web.Request, destinationID string) (panelweb.NavigationBadge, bool) {
			if resolve == nil {
				return panelweb.NavigationBadge{}, false
			}
			badge := resolve(r, destinationID)
			return badge, !emptyNavigationBadge(badge)
		},
	}
}

func emptyNavigationBadge(badge panelweb.NavigationBadge) bool {
	return badge.Tooltip == "" && badge.Icon == "" && badge.Count <= 0 && badge.Text == "" && len(badge.Texts) == 0
}

func ShareBadges(r *web.Request, state *panelweb.PanelState, providers []panelweb.NavigationBadgeProvider) {
	badges := make(map[string]panelweb.NavigationBadge)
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
