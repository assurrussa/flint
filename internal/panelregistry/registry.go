// Package panelregistry compiles module declarations and resolves request-local navigation.
package panelregistry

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

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/clientbundle"
	"github.com/assurrussa/flint/internal/identifier"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/rbac"
)

const (
	corePageOwner = "core"
	RootRouteName = "flint.route.root"
	InfoPage      = "Flint/Info"
	FormPage      = "Flint/Form"
	GridPage      = "Flint/Grid"
)

// Contributions supplies the renderers for features declared by multiple modules.
type Contributions struct {
	ValidateWidgets func([]panelweb.DashboardWidget) error
	SearchPath      string
	SearchHandler   web.Handler
}

type RegisteredRoute struct {
	panelweb.Route
	Name     string
	Module   string
	Document bool
}

type Registry struct {
	basePath         string
	Root             string
	RootMiddleware   []web.Middleware
	Modules          map[string]bool
	Ordered          []panelweb.Module
	Pages            map[string]string
	Routes           []RegisteredRoute
	RoutesByName     map[string]RegisteredRoute
	Navigation       []panelweb.Navigation
	NavByID          map[string]panelweb.Navigation
	NavRoutes        map[string]RegisteredRoute
	pageOnly         map[string]panelweb.Route
	Slots            map[string][]panelweb.Slot
	SlotOwners       map[string]string
	settings         []panelweb.Setting
	SettingSlots     map[string]string
	Migrations       []db.Migration
	migrationIDs     map[string]bool
	Widgets          []panelweb.DashboardWidget
	HeaderLinks      []panelweb.HeaderLink
	WidgetComponents map[string]string
	BadgeProviders   []panelweb.NavigationBadgeProvider
	SearchProviders  []panelweb.SearchProvider
	Permissions      []string
}

var moduleID = identifier.Module

func Compile(modules []panelweb.Module, bundle clientbundle.Bundle, basePath string, hooks Contributions) (*Registry, error) {
	ordered, err := OrderModules(modules)
	if err != nil {
		return nil, err
	}

	reg := &Registry{
		basePath: basePath, Root: panelweb.RootPage, Modules: make(map[string]bool), Ordered: ordered,
		Pages:        map[string]string{panelweb.RootPage: corePageOwner, panelweb.ErrorPage: corePageOwner},
		RoutesByName: make(map[string]RegisteredRoute), NavByID: make(map[string]panelweb.Navigation),
		NavRoutes: make(map[string]RegisteredRoute), pageOnly: make(map[string]panelweb.Route), Slots: make(map[string][]panelweb.Slot),
		SlotOwners: make(map[string]string), migrationIDs: make(map[string]bool),
		WidgetComponents: make(map[string]string),
	}
	if err := reg.addNavigation([]panelweb.Navigation{{
		ID: panelweb.HomeDestination, Title: "Home", Titles: map[string]string{"ru": "Главная"}, Path: "/", Order: -1000,
	}}); err != nil {
		return nil, err
	}
	for _, module := range ordered {
		if err := reg.add(module); err != nil {
			return nil, fmt.Errorf("flint: module %q: %w", module.ID, err)
		}
	}
	if err := reg.compileContributions(hooks); err != nil {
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

func OrderModules(modules []panelweb.Module) ([]panelweb.Module, error) {
	byID := make(map[string]panelweb.Module, len(modules))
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
	ordered := make([]panelweb.Module, 0, len(modules))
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

func (reg *Registry) add(module panelweb.Module) error {
	reg.Modules[module.ID] = true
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
		reg.Migrations = append(reg.Migrations, migration)
	}

	return nil
}

func sharedPage(page string) bool {
	return page == InfoPage || page == FormPage || page == GridPage
}

func (reg *Registry) addPages(module panelweb.Module) error {
	for _, page := range module.Pages {
		if sharedPage(page) && reg.Pages[page] != "" {
			continue
		}
		if page == "" || reg.Pages[page] != "" {
			return fmt.Errorf("invalid or duplicate page %q", page)
		}
		reg.Pages[page] = module.ID
	}
	if module.RootPage == "" {
		return nil
	}
	if reg.Root != panelweb.RootPage {
		return errors.New("multiple providers for the panel root")
	}
	if reg.Pages[module.RootPage] != module.ID {
		return fmt.Errorf("root page %q must be declared by its module", module.RootPage)
	}
	reg.Root = module.RootPage
	reg.RootMiddleware = slices.Clone(module.Middleware)

	return nil
}

func validateMiddleware(list []web.Middleware) error {
	for _, mw := range list {
		if panelweb.NilMiddleware(mw) {
			return errors.New("middleware entry cannot be nil")
		}
	}
	return nil
}

func validateRoute(route panelweb.Route) error {
	if route.Method == "" || strings.ContainsAny(route.Method, " \t\r\n") || !panelRelativePath(route.Path) || route.Path == "/" {
		return fmt.Errorf("invalid or reserved route %q %q", route.Method, route.Path)
	}
	if problem := panelweb.RouteProblem(route); problem != "" {
		return fmt.Errorf("route %q: %s", route.Path, problem)
	}
	if panelweb.IsAPIRoute(route) && (route.Handler == nil || route.Page != "" ||
		route.Destination != "" || panelweb.RouteNavigation(route) != nil) {
		return fmt.Errorf("API route %q requires a handler without page or navigation", route.Path)
	}
	if (route.Page == GridPage || route.Page == FormPage) && (route.Handler == nil || route.Method != http.MethodGet) {
		return fmt.Errorf("route %q requires a GET handler for %s", route.Path, route.Page)
	}
	if route.Precognition != nil && route.Method != http.MethodPost &&
		route.Method != http.MethodPut && route.Method != http.MethodPatch {
		return fmt.Errorf("route %q: Precognition requires POST, PUT or PATCH", route.Path)
	}
	return nil
}

func (reg *Registry) addRoutes(module panelweb.Module) error {
	for i, route := range module.Routes {
		if err := validateRoute(route); err != nil {
			return err
		}
		if item := panelweb.RouteNavigation(route); item != nil {
			if err := reg.addPageNavigation(&route, *item); err != nil {
				return err
			}
		}
		if err := reg.registerPage(module.ID, route); err != nil {
			return err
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
		// Every mount of this route must use the same ordered host guards.
		route.Middleware = slices.Concat(module.Middleware, route.Middleware)
		name := panelweb.RouteName(route)
		if name == "" {
			name = "flint.route." + module.ID + "." + strconv.Itoa(i)
		}
		reg.registerRoute(RegisteredRoute{
			Route: route, Name: name, Module: module.ID,
		})
	}

	return nil
}

// A route declares its own client dependency, with or without a menu.
// Module.Pages is still useful for components selected dynamically.
func (reg *Registry) registerPage(owner string, route panelweb.Route) error {
	if route.Page == "" {
		return nil
	}
	if sharedPage(route.Page) {
		reg.Pages[route.Page] = corePageOwner
		return nil
	}
	if existing := reg.Pages[route.Page]; existing != "" && existing != owner {
		return fmt.Errorf("route %q uses page %q owned by module %q", route.Path, route.Page, existing)
	}
	reg.Pages[route.Page] = owner
	return nil
}

func (reg *Registry) addPageNavigation(route *panelweb.Route, item panelweb.Navigation) error {
	if !strings.EqualFold(route.Method, http.MethodGet) || route.Destination != "" ||
		item.Path != "" || item.Group || item.Authorize != nil {
		return fmt.Errorf("route %q: inline navigation requires a GET with no separate destination, path, group or policy", route.Path)
	}
	if item.Parent == "" {
		item.Parent = panelweb.HomeDestination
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
	if err := reg.addNavigation([]panelweb.Navigation{item}); err != nil {
		return err
	}
	route.Destination = item.ID
	return nil
}

func (reg *Registry) expandRoutes() error {
	var sources []panelweb.RouteSource
	for _, module := range reg.Ordered {
		extend := panelweb.ModuleRouteExtension(module)
		if extend == nil {
			continue
		}
		if sources == nil {
			sources = make([]panelweb.RouteSource, 0, len(reg.Routes)+1)
			sources = append(sources, panelweb.RouteSource{Name: RootRouteName, Document: true, Route: panelweb.Route{
				Method: http.MethodGet, Path: "/", Page: reg.Root, Destination: panelweb.HomeDestination,
				Middleware: reg.RootMiddleware,
			}})
			for _, route := range reg.Routes {
				sources = append(sources, panelweb.RouteSource{
					Route: route.Route, Name: route.Name, Navigation: reg.NavByID[route.Destination], Document: route.Document,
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
			reg.registerRoute(RegisteredRoute{Route: route.Route, Name: name, Document: route.Document})
		}
	}
	return nil
}

func (reg *Registry) registerRoute(route RegisteredRoute) {
	route.Document = route.Document || route.Page != ""
	reg.Routes = append(reg.Routes, route)
	reg.RoutesByName[route.Name] = route
	if strings.EqualFold(route.Method, http.MethodGet) {
		reg.NavRoutes[route.Path] = route
	}
}

func panelRelativePath(path string) bool {
	if !strings.HasPrefix(path, "/") || strings.Contains(path, "//") || strings.ContainsAny(path, "\\#% \t\r\n") {
		return false
	}
	for part := range strings.SplitSeq(path, "/") {
		// Laravel supports optional parameters such as {post?}, not a query string.
		if part == "." || part == ".." {
			return false
		}
		if strings.Contains(part, "?") && (!strings.HasPrefix(part, "{") ||
			!strings.HasSuffix(part, "?}") || len(part) < 4 || strings.Count(part, "?") != 1) {
			return false
		}
	}
	return true
}

func (reg *Registry) addNavigation(destinations []panelweb.Navigation) error {
	for _, destination := range destinations {
		if reg.NavByID[destination.ID].ID != "" || !moduleID.MatchString(destination.ID) || destination.Title == "" {
			return fmt.Errorf("invalid or duplicate destination %q", destination.ID)
		}
		reg.NavByID[destination.ID] = destination
		reg.Navigation = append(reg.Navigation, destination)
	}

	return nil
}

func (reg *Registry) addSlots(module panelweb.Module) error {
	for _, slot := range module.Slots {
		if slot.ID == "" || reg.SlotOwners[slot.ID] != "" {
			return fmt.Errorf("invalid or duplicate slot component %q", slot.ID)
		}
		if err := validateSlotPosition(slot); err != nil {
			return err
		}
		reg.Slots[slot.Position] = append(reg.Slots[slot.Position], slot)
		reg.SlotOwners[slot.ID] = module.ID
	}

	return nil
}

func validateSlotPosition(slot panelweb.Slot) error {
	switch slot.Position {
	case panelweb.SlotHeader, panelweb.SlotSidebar, panelweb.SlotBreadcrumbs, panelweb.SlotFooter:
		if slot.Target != "" && !moduleID.MatchString(slot.Target) {
			return fmt.Errorf("slot %q has invalid target %q", slot.ID, slot.Target)
		}
	case panelweb.SlotDashboardBefore, panelweb.SlotDashboardAfter:
		if slot.Target != "" {
			return fmt.Errorf("dashboard slot %q does not accept target %q", slot.ID, slot.Target)
		}
	case panelweb.SlotResourceHeaderActions, panelweb.SlotResourceIndexBefore, panelweb.SlotResourceIndexAfter,
		panelweb.SlotResourceDetail, panelweb.SlotResourceFormBefore, panelweb.SlotResourceFormAfter, panelweb.SlotResourceFormAside:
		if slot.Target != "" && !identifier.Resource.MatchString(slot.Target) {
			return fmt.Errorf("resource slot %q has invalid resource target %q", slot.ID, slot.Target)
		}
	default:
		return fmt.Errorf("unknown slot position %q", slot.Position)
	}
	return nil
}

func (reg *Registry) addContributions(module panelweb.Module) error {
	for _, key := range module.Permissions {
		if !rbac.ValidPermission(key) {
			return fmt.Errorf("invalid permission %q", key)
		}
		reg.Permissions = append(reg.Permissions, key)
	}
	for _, provider := range module.SearchProviders {
		if provider == nil {
			return errors.New("search provider cannot be nil")
		}
		reg.SearchProviders = append(reg.SearchProviders, provider)
	}
	if module.NavigationBadges != nil {
		reg.BadgeProviders = append(reg.BadgeProviders, module.NavigationBadges)
	}
	reg.HeaderLinks = append(reg.HeaderLinks, module.HeaderLinks...)
	for _, widget := range module.Widgets {
		reg.Widgets = append(reg.Widgets, widget)
		if widget.Kind == panelweb.CustomWidget && strings.TrimSpace(widget.Component) != "" {
			if _, exists := reg.WidgetComponents[widget.Component]; !exists {
				reg.WidgetComponents[widget.Component] = module.ID
			}
		}
	}
	return nil
}

func (reg *Registry) compileContributions(hooks Contributions) error {
	if len(reg.Widgets) > 0 {
		if !reg.Modules["flint.dashboard"] && reg.Root != "Flint/Dashboard" {
			return errors.New("flint: dashboard widgets require flint.dashboard (install flint.Dashboard())")
		}
		if err := hooks.ValidateWidgets(reg.Widgets); err != nil {
			return err
		}
	}
	if len(reg.SearchProviders) > 0 && reg.Modules["flint.search"] && !reg.Modules["flint.record-navigation"] {
		reg.registerRoute(RegisteredRoute{
			Route:  panelweb.Route{Method: http.MethodGet, Path: hooks.SearchPath, Handler: hooks.SearchHandler},
			Name:   "flint.route.search.items",
			Module: "flint.search",
		})
	}
	return nil
}

func (reg *Registry) finish(bundle clientbundle.Bundle) error {
	if err := reg.validateNavigation(); err != nil {
		return err
	}
	if err := reg.validateRoutes(); err != nil {
		return err
	}
	if err := bundle.Check(reg.Requirements()); err != nil {
		return err
	}
	for position, slots := range reg.Slots {
		slices.SortFunc(slots, func(a, b panelweb.Slot) int {
			if order := cmp.Compare(a.Order, b.Order); order != 0 {
				return order
			}

			return cmp.Compare(a.ID, b.ID)
		})
		reg.Slots[position] = slots
	}
	slices.SortFunc(reg.Navigation, func(a, b panelweb.Navigation) int {
		if order := cmp.Compare(a.Order, b.Order); order != 0 {
			return order
		}

		return cmp.Compare(a.ID, b.ID)
	})

	return nil
}

func (reg *Registry) validateNavigation() error {
	for _, route := range reg.Routes {
		if route.Destination != "" && reg.NavByID[route.Destination].ID == "" {
			return fmt.Errorf("route %q references unknown destination %q", route.Path, route.Destination)
		}
	}
	for _, destination := range reg.Navigation {
		if err := reg.validateDestination(destination); err != nil {
			return err
		}
	}

	return nil
}

func (reg *Registry) validateDestination(destination panelweb.Navigation) error {
	if destination.Path == "/" && destination.ID != panelweb.HomeDestination {
		return fmt.Errorf("destination %q cannot replace the panel root", destination.ID)
	}
	if destination.Group && (destination.Path != "" || destination.Hidden || reg.NavByID[destination.Parent].Group) {
		return fmt.Errorf("destination group %q must be visible, without a path and not nested in a group", destination.ID)
	}
	if !destination.Group && destination.Path != "/" && (!destination.Hidden || destination.Path != "") {
		route, ok := reg.NavRoutes[destination.Path]
		if !ok || strings.ContainsAny(destination.Path, "{}") || route.Destination != destination.ID {
			return fmt.Errorf("destination %q requires a matching static GET route", destination.ID)
		}
	}

	seen := map[string]bool{destination.ID: true}
	for parent := destination.Parent; parent != ""; parent = reg.NavByID[parent].Parent {
		if seen[parent] || reg.NavByID[parent].ID == "" {
			return fmt.Errorf("destination %q has an unknown or circular parent %q", destination.ID, parent)
		}
		seen[parent] = true
	}

	return nil
}

func (reg *Registry) validateRoutes() error {
	// Use Laravel's route table to detect equivalent parameterized paths and
	// ambiguous overlaps under the same rules that will serve the panel.
	router := routing.New().Prefix(reg.basePath)
	router.Inertia("/", reg.Root).Name(RootRouteName)
	for _, route := range reg.Routes {
		router.Match([]string{route.Method}, route.Path, route.Handler).Name(route.Name)
	}
	if _, err := router.Handler(); err != nil {
		return fmt.Errorf("invalid module routes: %w", err)
	}

	return nil
}

func (reg *Registry) Requirements() clientbundle.Requirements {
	return clientbundle.Requirements{
		Pages: reg.Pages, Slots: reg.SlotOwners, Settings: reg.SettingSlots, Widgets: reg.WidgetComponents,
	}
}

func (reg *Registry) RegisterPackages(registrar *laravel.Registrar) error {
	for _, module := range reg.Ordered {
		if module.Package == nil {
			continue
		}
		if err := module.Package.Register(registrar); err != nil {
			return fmt.Errorf("flint: module %s package: %w", module.ID, err)
		}
	}
	return nil
}
