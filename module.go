package flint

import (
	"errors"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panelregistry"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const (
	rootPage      = panelweb.RootPage
	errorPage     = panelweb.ErrorPage
	rootRouteName = panelregistry.RootRouteName
)

// InfoPage is the built-in Inertia component for a text page. Multiple
// independent modules can use it without supplying a custom client.
const InfoPage = panelregistry.InfoPage

// Info renders a plain text page with the authorized return link, if any.
// An empty title inherits the current menu or child title.
func Info(r *web.Request, title, body string) *web.Response {
	title, titles := panelweb.PageTitle(r, title)
	info := inertia.Props{"title": title, "body": body, "back": PanelBack(r)}
	if len(titles) > 0 {
		info["titles"] = titles
	}
	return inertia.Render(InfoPage, inertia.Props{"info": info})
}

// HomeDestination and slot positions are part of the panel module contract.
const (
	HomeDestination           = panelweb.HomeDestination
	SlotHeader                = panelweb.SlotHeader
	SlotSidebar               = panelweb.SlotSidebar
	SlotBreadcrumbs           = panelweb.SlotBreadcrumbs
	SlotFooter                = panelweb.SlotFooter
	SlotResourceHeaderActions = panelweb.SlotResourceHeaderActions
	SlotResourceIndexBefore   = panelweb.SlotResourceIndexBefore
	SlotResourceIndexAfter    = panelweb.SlotResourceIndexAfter
	SlotResourceDetail        = panelweb.SlotResourceDetail
	SlotResourceFormBefore    = panelweb.SlotResourceFormBefore
	SlotResourceFormAfter     = panelweb.SlotResourceFormAfter
	SlotResourceFormAside     = panelweb.SlotResourceFormAside
	SlotDashboardBefore       = panelweb.SlotDashboardBefore
	SlotDashboardAfter        = panelweb.SlotDashboardAfter
)

// ShareSlot builds a [Module].Share callback that loads typed data into state.SlotProps[slotID].
// If load returns [resource.ErrForbidden], the slot data is omitted without failing the request.
func ShareSlot[T any](slotID string, load func(*web.Request) (T, error)) func(*web.Request, *PanelState) error {
	return func(r *web.Request, state *PanelState) error {
		if slotID == "" || load == nil {
			return errors.New("flint: ShareSlot requires a slot ID and loader")
		}
		data, err := load(r)
		if errors.Is(err, resource.ErrForbidden) {
			return nil
		}
		if err != nil {
			return err
		}
		state.SlotProps[slotID] = data
		return nil
	}
}

type (
	// Module contributes resources, routes, navigation, settings, migrations and client components.
	Module = panelweb.Module
	// Route declares a method and path relative to the panel.
	Route = panelweb.Route
	// Navigation declares an authorized destination or breadcrumb.
	Navigation = panelweb.Navigation
	// NavigationItem is the public projection of an authorized destination.
	NavigationItem = panelweb.NavigationItem
	// HeaderLink opens one authorized destination or filtered resource list in the shared header.
	HeaderLink = panelweb.HeaderLink
	// Slot installs a client component in a panel position.
	Slot = panelweb.Slot
	// PanelState contains authorized request-local context and page properties.
	PanelState = panelweb.PanelState
	// SearchItem represents one server-side result displayed in the command palette.
	SearchItem = panelweb.SearchItem
	// SearchProvider returns authorized command-palette results for a search term.
	SearchProvider = panelweb.SearchProvider
)

type (
	registry        = panelregistry.Registry
	registeredRoute = panelregistry.RegisteredRoute
)
