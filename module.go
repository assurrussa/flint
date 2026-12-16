package flint

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/clientbundle"
	"github.com/assurrussa/flint/internal/identifier"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

const (
	corePageOwner = "core"
	rootPage      = panelweb.RootPage
	errorPage     = panelweb.ErrorPage
	rootRouteName = "flint.route.root"
)

// InfoPage is the built-in Inertia component for a text page. Multiple
// independent modules can use it without supplying a custom client.
const InfoPage = "Flint/Info"

// Info renders a plain text page with the authorized return link, if any.
func Info(r *web.Request, title, body string) *web.Response {
	return inertia.Render(InfoPage, inertia.Props{
		"info": inertia.Props{"title": title, "body": body, "back": PanelBack(r)},
	})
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
	// Slot installs a client component in a panel position.
	Slot = panelweb.Slot
	// PanelState contains authorized request-local context and page properties.
	PanelState = panelweb.PanelState
	// SearchItem represents one server-side result displayed in the command palette.
	SearchItem = panelweb.SearchItem
	// SearchProvider returns authorized command-palette results for a search term.
	SearchProvider = panelweb.SearchProvider
)

type registeredRoute struct {
	Route
	name       string
	module     string
	document   bool
	middleware []web.Middleware
}

type registry struct {
	basePath         string
	root             string
	rootMiddleware   []web.Middleware
	modules          map[string]bool
	ordered          []Module
	pages            map[string]string
	routes           []registeredRoute
	routesByName     map[string]registeredRoute
	navigation       []Navigation
	navByID          map[string]Navigation
	navRoutes        map[string]registeredRoute
	pageOnly         map[string]Route
	slots            map[string][]Slot
	slotOwners       map[string]string
	settings         []Setting
	settingSlots     map[string]string
	migrations       []db.Migration
	migrationIDs     map[string]bool
	widgets          []DashboardWidget
	widgetComponents map[string]string
	badgeProviders   []NavigationBadgeProvider
	searchProviders  []SearchProvider
	permissions      []string
}

var moduleID = identifier.Module

func compileRegistry(modules []Module, bundle clientBundle, basePath string) (*registry, error) {
	ordered, err := orderModules(modules)
	if err != nil {
		return nil, err
	}

	reg := &registry{
		basePath: basePath, root: rootPage, modules: make(map[string]bool), ordered: ordered,
		pages:        map[string]string{rootPage: corePageOwner, errorPage: corePageOwner},
		routesByName: make(map[string]registeredRoute), navByID: make(map[string]Navigation),
		navRoutes: make(map[string]registeredRoute), pageOnly: make(map[string]Route), slots: make(map[string][]Slot),
		slotOwners: make(map[string]string), migrationIDs: make(map[string]bool),
		widgetComponents: make(map[string]string),
	}
	if err := reg.addNavigation([]Navigation{{
		ID: HomeDestination, Title: "Home", Titles: map[string]string{"ru": "Главная"}, Path: "/", Order: -1000,
	}}); err != nil {
		return nil, err
	}
	for _, module := range ordered {
		if err := reg.add(module); err != nil {
			return nil, fmt.Errorf("flint: module %q: %w", module.ID, err)
		}
	}
	if err := reg.compileContributions(); err != nil {
		return nil, err
	}
	if err := reg.compileSettings(ordered); err != nil {
		return nil, fmt.Errorf("flint: %w", err)
	}
	if err := reg.expandRoutes(); err != nil {
		return nil, fmt.Errorf("flint: %w", err)
	}
	if err := reg.finish(bundle); err != nil {
		return nil, fmt.Errorf("flint: %w", err)
	}

	return reg, nil
}

func orderModules(modules []Module) ([]Module, error) {
	byID := make(map[string]Module, len(modules))
	for _, module := range modules {
		if _, duplicate := byID[module.ID]; duplicate {
			if panelweb.ProvidesCRUD(module) {
				return nil, fmt.Errorf("flint: duplicate CRUD provider %q: install flint.CRUD() once", module.ID)
			}
			return nil, fmt.Errorf("flint: invalid or duplicate module ID %q", module.ID)
		}
		if !moduleID.MatchString(module.ID) {
			return nil, fmt.Errorf("flint: invalid or duplicate module ID %q", module.ID)
		}
		byID[module.ID] = module
	}

	var visit func(string) error
	visiting := make(map[string]bool, len(modules))
	finished := make(map[string]bool, len(modules))
	ordered := make([]Module, 0, len(modules))
	visit = func(id string) error {
		if finished[id] {
			return nil
		}
		if visiting[id] {
			return fmt.Errorf("flint: circular module dependency involving %q", id)
		}
		module, ok := byID[id]
		if !ok {
			return fmt.Errorf("flint: required module %q is missing", id)
		}
		visiting[id] = true
		for _, required := range module.Requires {
			if err := visit(required); err != nil {
				return fmt.Errorf("module %q: %w", id, err)
			}
		}
		delete(visiting, id)
		finished[id] = true
		ordered = append(ordered, module)

		return nil
	}

	for _, id := range slices.Sorted(maps.Keys(byID)) {
		if err := visit(id); err != nil {
			return nil, err
		}
	}

	return ordered, nil
}

func (reg *registry) add(module Module) error {
	reg.modules[module.ID] = true
	if pkg := reflect.ValueOf(module.Package); (pkg.Kind() == reflect.Pointer || pkg.Kind() == reflect.Func) && pkg.IsNil() {
		return fmt.Errorf("flint: module %s has a nil Laravel package", module.ID)
	}
	if module.Validate != nil {
		if err := module.Validate(); err != nil {
			return err
		}
	}
	if err := validateMiddleware(module.Middleware); err != nil {
		return err
	}
	if err := reg.addPages(module); err != nil {
		return err
	}
	if err := reg.addRoutes(module); err != nil {
		return err
	}
	if err := reg.addNavigation(module.Navigation); err != nil {
		return err
	}
	if err := reg.addSlots(module); err != nil {
		return err
	}
	if err := reg.addContributions(module); err != nil {
		return err
	}
	for _, migration := range module.Migrations {
		if migration.Name == "" || migration.Run == nil || reg.migrationIDs[migration.Name] {
			return fmt.Errorf("invalid or duplicate migration %q", migration.Name)
		}
		reg.migrationIDs[migration.Name] = true
		reg.migrations = append(reg.migrations, migration)
	}

	return nil
}

func (reg *registry) addPages(module Module) error {
	for _, page := range module.Pages {
		if page == InfoPage && reg.pages[page] != "" {
			continue
		}
		if page == "" || reg.pages[page] != "" {
			return fmt.Errorf("invalid or duplicate page %q", page)
		}
		reg.pages[page] = module.ID
	}
	if module.RootPage == "" {
		return nil
	}
	if reg.root != rootPage {
		return errors.New("multiple providers for the panel root")
	}
	if reg.pages[module.RootPage] != module.ID {
		return fmt.Errorf("root page %q must be declared by its module", module.RootPage)
	}
	reg.root = module.RootPage
	reg.rootMiddleware = slices.Clone(module.Middleware)

	return nil
}

func validateMiddleware(list []web.Middleware) error {
	for _, mw := range list {
		if mw == nil {
			return errors.New("middleware entry cannot be nil")
		}
		if v := reflect.ValueOf(mw); (v.Kind() == reflect.Pointer || v.Kind() == reflect.Func) && v.IsNil() {
			return errors.New("middleware entry cannot be nil")
		}
	}
	return nil
}

func (reg *registry) addRoutes(module Module) error {
	for i, route := range module.Routes {
		if route.Method == "" || strings.ContainsAny(route.Method, " \t\r\n") || !panelRelativePath(route.Path) || route.Path == "/" {
			return fmt.Errorf("invalid or reserved route %q %q", route.Method, route.Path)
		}
		if item := panelweb.RouteNavigation(route); item != nil {
			if err := reg.addPageNavigation(module.ID, &route, *item); err != nil {
				return err
			}
		}
		if route.Page == InfoPage {
			reg.pages[InfoPage] = corePageOwner
		} else if route.Page != "" && reg.pages[route.Page] != module.ID {
			return fmt.Errorf("route %q must use a page declared by its module: %q", route.Path, route.Page)
		}
		if err := validateMiddleware(route.Middleware); err != nil {
			return fmt.Errorf("route %q: %w", route.Path, err)
		}
		if route.Handler == nil && route.Page == "" {
			return fmt.Errorf("route %q requires a page or handler", route.Path)
		}
		if route.Handler == nil {
			page := route.Page
			route.Handler = func(*web.Request) *web.Response { return inertia.Render(page) }
		}
		var combined []web.Middleware
		if len(module.Middleware) > 0 || len(route.Middleware) > 0 {
			combined = make([]web.Middleware, 0, len(module.Middleware)+len(route.Middleware))
			combined = append(combined, module.Middleware...)
			combined = append(combined, route.Middleware...)
		}
		name := "flint.route." + module.ID + "." + strconv.Itoa(i)
		reg.registerRoute(registeredRoute{
			Route: route, name: name, module: module.ID, middleware: combined,
		})
	}

	return nil
}

func (reg *registry) addPageNavigation(owner string, route *Route, item Navigation) error {
	if !strings.EqualFold(route.Method, http.MethodGet) || route.Destination != "" ||
		item.Path != "" || item.Group || item.Authorize != nil {
		return fmt.Errorf("route %q: inline navigation requires a GET with no separate destination, path, group or policy", route.Path)
	}
	if item.Parent == "" {
		item.Parent = HomeDestination
	}
	if item.Feature == "" {
		item.Feature = route.Feature
	}
	if strings.ContainsAny(route.Path, "{}") {
		if !item.Hidden {
			return fmt.Errorf("route %q: inline navigation for a parameterized page must be hidden", route.Path)
		}
		reg.pageOnly[item.ID] = *route
	} else {
		item.Path = route.Path
	}
	if err := reg.addNavigation([]Navigation{item}); err != nil {
		return err
	}
	route.Destination = item.ID
	if route.Page != "" && reg.pages[route.Page] == "" {
		reg.pages[route.Page] = owner
	}
	return nil
}

func (reg *registry) expandRoutes() error {
	var sources []panelweb.RouteSource
	for _, module := range reg.ordered {
		extend := panelweb.ModuleRouteExtension(module)
		if extend == nil {
			continue
		}
		if sources == nil {
			sources = make([]panelweb.RouteSource, 0, len(reg.routes)+1)
			sources = append(sources, panelweb.RouteSource{Name: rootRouteName, Document: true, Route: Route{
				Method: http.MethodGet, Path: "/", Page: reg.root, Destination: HomeDestination,
			}})
			for _, route := range reg.routes {
				sources = append(sources, panelweb.RouteSource{
					Route: route.Route, Name: route.name, Navigation: reg.navByID[route.Destination], Document: route.document,
				})
			}
		}
		routes, err := extend(slices.Clone(sources))
		if err != nil {
			return fmt.Errorf("module %q: %w", module.ID, err)
		}
		for i, route := range routes {
			if route.Method == "" || !panelRelativePath(route.Path) || route.Path == "/" || route.Handler == nil {
				return fmt.Errorf("module %q: invalid derived route %q", module.ID, route.Path)
			}
			name := "flint.extension." + module.ID + "." + strconv.Itoa(i)
			reg.registerRoute(registeredRoute{Route: route.Route, name: name, document: route.Document})
		}
	}
	return nil
}

func (reg *registry) registerRoute(route registeredRoute) {
	route.document = route.document || route.Page != ""
	reg.routes = append(reg.routes, route)
	reg.routesByName[route.name] = route
	if strings.EqualFold(route.Method, http.MethodGet) {
		reg.navRoutes[route.Path] = route
	}
}

func panelRelativePath(path string) bool {
	return strings.HasPrefix(path, "/") && !strings.Contains(path, "//") && !strings.ContainsAny(path, "\\#% \t\r\n")
}

func (reg *registry) addNavigation(destinations []Navigation) error {
	for _, destination := range destinations {
		if reg.navByID[destination.ID].ID != "" || !moduleID.MatchString(destination.ID) || destination.Title == "" {
			return fmt.Errorf("invalid or duplicate destination %q", destination.ID)
		}
		reg.navByID[destination.ID] = destination
		reg.navigation = append(reg.navigation, destination)
	}

	return nil
}

func (reg *registry) addSlots(module Module) error {
	for _, slot := range module.Slots {
		if slot.ID == "" || reg.slotOwners[slot.ID] != "" {
			return fmt.Errorf("invalid or duplicate slot component %q", slot.ID)
		}
		if err := validateSlotPosition(slot); err != nil {
			return err
		}
		reg.slots[slot.Position] = append(reg.slots[slot.Position], slot)
		reg.slotOwners[slot.ID] = module.ID
	}

	return nil
}

func validateSlotPosition(slot Slot) error {
	switch slot.Position {
	case SlotHeader, SlotSidebar, SlotBreadcrumbs, SlotFooter:
		if slot.Target != "" && !moduleID.MatchString(slot.Target) {
			return fmt.Errorf("slot %q has invalid target %q", slot.ID, slot.Target)
		}
	case SlotDashboardBefore, SlotDashboardAfter:
		if slot.Target != "" {
			return fmt.Errorf("dashboard slot %q does not accept target %q", slot.ID, slot.Target)
		}
	case SlotResourceHeaderActions, SlotResourceIndexBefore, SlotResourceIndexAfter,
		SlotResourceDetail, SlotResourceFormBefore, SlotResourceFormAfter, SlotResourceFormAside:
		if slot.Target != "" && !identifier.Resource.MatchString(slot.Target) {
			return fmt.Errorf("resource slot %q has invalid resource target %q", slot.ID, slot.Target)
		}
	default:
		return fmt.Errorf("unknown slot position %q", slot.Position)
	}
	return nil
}

func (reg *registry) addContributions(module Module) error {
	for _, key := range module.Permissions {
		if !rbac.ValidPermission(key) {
			return fmt.Errorf("invalid permission %q", key)
		}
		reg.permissions = append(reg.permissions, key)
	}
	for _, provider := range module.SearchProviders {
		if provider == nil {
			return errors.New("search provider cannot be nil")
		}
		reg.searchProviders = append(reg.searchProviders, provider)
	}
	if module.NavigationBadges != nil {
		reg.badgeProviders = append(reg.badgeProviders, module.NavigationBadges)
	}
	for _, widget := range module.Widgets {
		reg.widgets = append(reg.widgets, widget)
		if widget.Kind == CustomWidget && strings.TrimSpace(widget.Component) != "" {
			if _, exists := reg.widgetComponents[widget.Component]; !exists {
				reg.widgetComponents[widget.Component] = module.ID
			}
		}
	}
	return nil
}

func (reg *registry) compileContributions() error {
	if len(reg.widgets) > 0 {
		if !reg.modules["flint.dashboard"] && reg.root != "Flint/Dashboard" {
			return errors.New("flint: dashboard widgets require flint.dashboard (install flint.Dashboard())")
		}
		if err := validateWidgets(reg.widgets); err != nil {
			return err
		}
	}
	if len(reg.searchProviders) > 0 && reg.modules["flint.search"] && !reg.modules["flint.record-navigation"] {
		reg.registerRoute(registeredRoute{
			Route:  Route{Method: http.MethodGet, Path: searchProvidersPath, Handler: serveSearchProviders},
			name:   "flint.route.search.items",
			module: "flint.search",
		})
	}
	return nil
}

func (reg *registry) finish(bundle clientBundle) error {
	if err := reg.validateNavigation(); err != nil {
		return err
	}
	if err := reg.validateRoutes(); err != nil {
		return err
	}
	if err := bundle.Check(reg.Requirements()); err != nil {
		return err
	}
	for position, slots := range reg.slots {
		slices.SortFunc(slots, func(a, b Slot) int {
			if order := cmp.Compare(a.Order, b.Order); order != 0 {
				return order
			}

			return cmp.Compare(a.ID, b.ID)
		})
		reg.slots[position] = slots
	}
	slices.SortFunc(reg.navigation, func(a, b Navigation) int {
		if order := cmp.Compare(a.Order, b.Order); order != 0 {
			return order
		}

		return cmp.Compare(a.ID, b.ID)
	})

	return nil
}

func (reg *registry) validateNavigation() error {
	for _, route := range reg.routes {
		if route.Destination != "" && reg.navByID[route.Destination].ID == "" {
			return fmt.Errorf("route %q references unknown destination %q", route.Path, route.Destination)
		}
	}
	for _, destination := range reg.navigation {
		if err := reg.validateDestination(destination); err != nil {
			return err
		}
	}

	return nil
}

func (reg *registry) validateDestination(destination Navigation) error {
	if destination.Path == "/" && destination.ID != HomeDestination {
		return fmt.Errorf("destination %q cannot replace the panel root", destination.ID)
	}
	if destination.Group && (destination.Path != "" || destination.Hidden || reg.navByID[destination.Parent].Group) {
		return fmt.Errorf("destination group %q must be visible, without a path and not nested in a group", destination.ID)
	}
	if !destination.Group && destination.Path != "/" && (!destination.Hidden || destination.Path != "") {
		route, ok := reg.navRoutes[destination.Path]
		if !ok || strings.ContainsAny(destination.Path, "{}") || route.Destination != destination.ID {
			return fmt.Errorf("destination %q requires a matching static GET route", destination.ID)
		}
	}

	seen := map[string]bool{destination.ID: true}
	for parent := destination.Parent; parent != ""; parent = reg.navByID[parent].Parent {
		if seen[parent] || reg.navByID[parent].ID == "" {
			return fmt.Errorf("destination %q has an unknown or circular parent %q", destination.ID, parent)
		}
		seen[parent] = true
	}

	return nil
}

func (reg *registry) validateRoutes() error {
	// Use Laravel's route table to detect equivalent parameterized paths and
	// ambiguous overlaps under the same rules that will serve the panel.
	router := routing.New().Prefix(reg.basePath)
	router.Inertia("/", reg.root).Name(rootRouteName)
	for _, route := range reg.routes {
		router.Match([]string{route.Method}, route.Path, route.Handler).Name(route.name)
	}
	if _, err := router.Handler(); err != nil {
		return fmt.Errorf("invalid module routes: %w", err)
	}

	return nil
}

func (reg *registry) Requirements() clientbundle.Requirements {
	return clientbundle.Requirements{Pages: reg.pages, Slots: reg.slotOwners, Settings: reg.settingSlots, Widgets: reg.widgetComponents}
}
