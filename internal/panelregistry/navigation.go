package panelregistry

import (
	"strings"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/featuregate"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

func FilterRequestSlots(
	r *web.Request,
	registered map[string][]panelweb.Slot,
	allowPresentation func(panelweb.Slot) bool,
	destination string,
) (map[string][]panelweb.Slot, map[string]bool) {
	resourceKey := destinationResourceKey(destination)
	slots := make(map[string][]panelweb.Slot, len(registered))
	allowed := make(map[string]bool)
	for position, available := range registered {
		for _, slot := range available {
			if allowPresentation != nil && !allowPresentation(slot) {
				continue
			}
			if !slotMatchesDestination(slot, destination, resourceKey) {
				continue
			}
			if panelweb.CheckAccess(r, slot.Permission, slot.Authorize) != nil {
				continue
			}
			slots[position] = append(slots[position], slot)
			allowed[slot.ID] = true
		}
	}
	return slots, allowed
}

func destinationResourceKey(destination string) string {
	rest, ok := strings.CutPrefix(destination, panelweb.ResourceIDPrefix)
	if !ok || rest == "" {
		return ""
	}
	if key, found := strings.CutSuffix(rest, ".create"); found {
		return key
	}
	if key, found := strings.CutSuffix(rest, ".edit"); found {
		return key
	}
	return rest
}

func slotMatchesDestination(slot panelweb.Slot, destination, resourceKey string) bool {
	switch slot.Position {
	case panelweb.SlotDashboardBefore, panelweb.SlotDashboardAfter:
		return destination == panelweb.HomeDestination
	case panelweb.SlotResourceHeaderActions, panelweb.SlotResourceIndexBefore, panelweb.SlotResourceIndexAfter,
		panelweb.SlotResourceDetail, panelweb.SlotResourceFormBefore, panelweb.SlotResourceFormAfter, panelweb.SlotResourceFormAside:
		if resourceKey == "" {
			return false
		}
		return slot.Target == "" || slot.Target == resourceKey
	default:
		return slot.Target == "" || slot.Target == destination
	}
}

func (reg *Registry) AvailableDestinations(r *web.Request) map[string]panelweb.NavigationItem {
	byID := make(map[string]panelweb.NavigationItem, len(reg.Navigation))
	for _, destination := range reg.Navigation {
		route := reg.NavRoutes[destination.Path]
		if dynamic, ok := reg.pageOnly[destination.ID]; ok {
			if !reg.pageOnlyInTrail(r, destination.ID, dynamic) {
				continue
			}
			route = RegisteredRoute{Route: dynamic}
		}
		if DestinationAllowed(destination, r, route) {
			byID[destination.ID] = publicDestination(r, destination)
		}
	}
	return byID
}

// Dynamic ancestors have labels but no static URLs. Evaluate their policies
// only if this request carries every route parameter the ancestor expects.
func (reg *Registry) pageOnlyInTrail(r *web.Request, id string, route panelweb.Route) bool {
	current := reg.RoutesByName[r.Route().Name].Destination
	if current == id {
		return true
	}
	for ancestor := reg.NavByID[current].Parent; ancestor != ""; ancestor = reg.NavByID[ancestor].Parent {
		if ancestor != id {
			continue
		}
		for segment := range strings.SplitSeq(route.Path, "/") {
			if !strings.HasPrefix(segment, "{") || !strings.HasSuffix(segment, "}") {
				continue
			}
			name, column, _ := strings.Cut(segment[1:len(segment)-1], ":")
			if r.PathValue(name) == "" || r.RouteField(name) != column {
				return false
			}
		}
		return true
	}
	return false
}

func (reg *Registry) resolveSettings(r *web.Request, state *panelweb.PanelState, byID map[string]panelweb.NavigationItem) {
	if !state.HasModule(panelweb.SettingsID) {
		return
	}
	settings := reg.visibleSettings(r, byID)
	panelweb.StateData(state).Settings = settings
	if len(settings) == 0 {
		delete(byID, panelweb.SettingsID)
	}
	if !panelweb.HasSettingGroup(settings, panelweb.SettingAppearance) {
		delete(byID, panelweb.AppearanceID)
	}
}

func (reg *Registry) ResolveNavigation(r *web.Request, state *panelweb.PanelState) {
	runtime := panelweb.StateData(state)
	byID := reg.AvailableDestinations(r)
	reg.resolveSettings(r, state, byID)
	groupsWithLinks := reg.navigationGroups(byID)

	state.Navigation = make([]panelweb.NavigationItem, 0, len(byID))
	var headings []panelweb.NavigationItem
	for _, destination := range reg.Navigation {
		item, ok := byID[destination.ID]
		if !ok {
			continue
		}
		if destination.Group {
			if groupsWithLinks[destination.ID] {
				headings = append(headings, item)
			}
			continue
		}
		if parent, ok := byID[item.Parent]; !ok || reg.NavByID[parent.ID].Hidden {
			item.Parent = ""
		}
		isProfile := state.HasModule(panelweb.ProfileID) &&
			destination.ID == panelweb.ProfileID && destination.Path == panelweb.ProfilePath
		if !destination.Hidden || isProfile {
			runtime.SearchItems = append(runtime.SearchItems, item)
		}
		if !destination.Hidden {
			state.Navigation = append(state.Navigation, item)
		}
	}

	if len(headings) > 0 {
		state.Props["navigationGroups"] = headings
	}
	name := r.Route().Name
	if name == RootRouteName {
		state.Destination = panelweb.HomeDestination
		state.ActiveURL = panelweb.URL(panelweb.BasePath(r.Context()), "/")
		destination := reg.NavRoutes[panelweb.AppearancePath].Destination
		appearanceURL := panelweb.URL(panelweb.BasePath(r.Context()), panelweb.AppearancePath)
		if appearance, ok := byID[destination]; ok && appearance.URL == appearanceURL {
			state.Props["appearanceSettingsUrl"] = appearance.URL
		}

		return
	}
	// Native account routes remain outside the module router and its middleware.
	if name == "flint.admin.auth.account" || name == "flint.admin.auth.account.submit" {
		state.Breadcrumbs, state.ActiveURL = reg.accountAncestry(r, byID)
		return
	}
	state.Destination = reg.RoutesByName[name].Destination
	state.Breadcrumbs, state.ActiveURL = reg.ancestry(state.Destination, byID)
	runtime.Back = reg.backLink(r, state)
}

// Only a direct, authorized parent may receive its list selection. If it
// is hidden, a more distant ancestor keeps its own URL.
func (reg *Registry) backLink(r *web.Request, state *panelweb.PanelState) panelweb.NavigationItem {
	current := r.URL.EscapedPath()
	landing := panelweb.SettingsLandingURL(panelweb.BasePath(r.Context()), panelweb.StateData(state).Settings)
	for i := len(state.Breadcrumbs) - 1; i >= 0; i-- {
		item := state.Breadcrumbs[i]
		if item.URL == "" || item.URL == current || item.ID == panelweb.SettingsID && landing == current {
			continue
		}
		if item.ID == reg.NavByID[state.Destination].Parent {
			parent := reg.NavRoutes[reg.NavByID[item.ID].Path]
			item.URL = panelweb.CarryQuery(r, parent.Route, item.URL)
			state.Breadcrumbs[i] = item
		}
		return item
	}
	return panelweb.NavigationItem{}
}

func (reg *Registry) accountAncestry(
	r *web.Request, byID map[string]panelweb.NavigationItem,
) ([]panelweb.NavigationItem, string) {
	trail, active := reg.ancestry(panelweb.SettingsID, byID)
	if len(trail) > 0 {
		last := &trail[len(trail)-1]
		if destination, ok := byID[last.ID]; ok {
			last.URL = destination.URL
		}
	}
	section := panelweb.NavigationItem{
		ID: "flint.settings.security", Title: "Security", Titles: map[string]string{"ru": "Безопасность"},
	}
	if r.URL.Query().Get("section") == "account" {
		section = panelweb.NavigationItem{
			ID: "flint.settings.account", Title: "Account", Titles: map[string]string{"ru": "Учётная запись"},
		}
	}
	return append(trail, section), active
}

func (reg *Registry) navigationGroups(byID map[string]panelweb.NavigationItem) map[string]bool {
	groupsWithLinks := make(map[string]bool)
	for id, item := range byID {
		destination := reg.NavByID[id]
		if !destination.Hidden && !destination.Group && reg.NavByID[item.Parent].Group {
			groupsWithLinks[item.Parent] = true
		}
	}
	return groupsWithLinks
}

func DestinationAllowed(destination panelweb.Navigation, r *web.Request, route RegisteredRoute) bool {
	return DestinationAccess(destination, r, route) == nil
}

func DestinationAccess(destination panelweb.Navigation, r *web.Request, route RegisteredRoute) error {
	if !featuregate.Active(r.Context(), destination.Feature) || !featuregate.Active(r.Context(), route.Feature) {
		return resource.ErrNotFound
	}
	presentation := panelweb.CurrentPresentation(r.Context())
	if presentation.Document != nil && destination.Path != "" && !presentation.Document(destination.Path) {
		return resource.ErrForbidden
	}
	if destination.Authorize != nil {
		if err := destination.Authorize(r); err != nil {
			return err
		}
	}
	return panelweb.CheckRouteAccess(r, route.Route)
}

func publicDestination(r *web.Request, destination panelweb.Navigation) panelweb.NavigationItem {
	return panelweb.NavigationItem{
		ID: destination.ID, Title: destination.Title, Titles: destination.Titles, Tooltip: destination.Tooltip,
		URL: destinationURL(r, destination.Path), Parent: destination.Parent, Group: destination.Group, Icon: destination.Icon,
	}
}

func destinationURL(r *web.Request, path string) string {
	if path == "" {
		return ""
	}
	return panelweb.URL(panelweb.BasePath(r.Context()), path)
}

func (reg *Registry) ancestry(
	current string, destinations map[string]panelweb.NavigationItem,
) ([]panelweb.NavigationItem, string) {
	var trail []panelweb.NavigationItem
	var active string
	for id := current; id != ""; id = reg.NavByID[id].Parent {
		item, ok := destinations[id]
		if !ok {
			continue
		}
		if active == "" && id != panelweb.HomeDestination && !reg.NavByID[id].Hidden {
			active = item.URL
		}
		item.Parent = ""
		if id == current {
			item.URL = ""
		}
		trail = append(trail, item)
	}
	for i, j := 0, len(trail)-1; i < j; i, j = i+1, j-1 {
		trail[i], trail[j] = trail[j], trail[i]
	}

	return trail, active
}
