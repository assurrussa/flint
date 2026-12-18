package panelweb

import (
	"context"

	"go.laravel.com/web"
)

type pageNavigationKey struct{}

type pageNavigation struct {
	current NavigationItem
	back    NavigationItem
}

func WithPageNavigation(r *web.Request, state *PanelState) *web.Request {
	page := pageNavigation{back: StateData(state).Back}
	// Use the authorized destination even if the host omits the breadcrumb
	// renderer. A parent alone cannot supply the current page's title.
	if trail := state.Breadcrumbs; len(trail) > 0 && trail[len(trail)-1].ID == state.Destination {
		page.current = trail[len(trail)-1]
	}
	return r.WithContext(context.WithValue(r.Context(), pageNavigationKey{}, page))
}

func NavigationBack(r *web.Request) NavigationItem {
	page, _ := r.Context().Value(pageNavigationKey{}).(pageNavigation)
	return page.back
}

func PageTitle(r *web.Request, title string) (string, map[string]string) {
	if title != "" {
		return title, nil
	}
	page, _ := r.Context().Value(pageNavigationKey{}).(pageNavigation)
	return page.current.Title, page.current.Titles
}
