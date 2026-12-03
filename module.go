package flint

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

const (
	rootPage      = "Flint/Root"
	errorPage     = "Flint/Error"
	rootRouteName = "flint.route.root"
)

const (
	// HomeDestination is the stable navigation ID for the panel root.
	HomeDestination = "flint.home"
	// SlotHeader places a control in the top bar.
	SlotHeader = "header"
	// SlotSidebar places a component in the sidebar.
	SlotSidebar = "sidebar"
	// SlotBreadcrumbs places a component above the page heading.
	SlotBreadcrumbs = "breadcrumbs"
	// SlotFooter places a component at the bottom of the panel.
	SlotFooter = "footer"
)

// Module contributes routes, navigation and client components to a panel.
// Install one implementation of a module ID per panel. Requires lists module
// IDs that must also be present and whose Share callbacks run first.
type Module struct {
	ID         string
	Requires   []string
	RootPage   string
	Pages      []string
	Routes     []Route
	Navigation []Navigation
	Slots      []Slot
	Settings   []Setting
	Migrations []db.Migration
	Validate   func() error
	Share      func(*web.Request, *PanelState) error
	resources  []Registration
}

// Route declares a method and path relative to /admin. A Page without a Handler
// renders the declared Inertia component. A Handler may supply dynamic props.
// Destination is the navigation ID used for the active link and breadcrumbs.
// Authorize protects direct access. Return resource.ErrForbidden for denial.
type Route struct {
	Method      string
	Path        string
	Page        string
	Destination string
	Authorize   func(*web.Request) error
	Handler     web.Handler
}

// Navigation declares an authorized destination or a breadcrumb. Hidden
// destinations participate in breadcrumbs. Use an empty Path for a dynamic
// breadcrumb without a corresponding list URL.
type Navigation struct {
	ID        string
	Title     string
	Titles    map[string]string
	Path      string
	Parent    string
	Order     int
	Hidden    bool
	Authorize func(*web.Request) error
}

// NavigationItem is the permitted public projection of a destination.
type NavigationItem struct {
	ID     string            `json:"id"`
	Title  string            `json:"title"`
	Titles map[string]string `json:"titles,omitempty"`
	URL    string            `json:"url,omitempty"`
	Parent string            `json:"parent,omitempty"`
}

// Slot installs a client component in header, sidebar, breadcrumbs or footer.
// ID is its renderer identifier. Order then ID determine position.
type Slot struct {
	ID       string `json:"id"`
	Position string `json:"-"`
	Order    int    `json:"-"`
}

// PanelState contains authorized request-local context. Share callbacks can
// contribute uniquely named page props, SlotProps keyed by client component ID,
// and root view data. Readers must not modify Navigation or Breadcrumbs.
type PanelState struct {
	Locale         string
	LocaleRevision string
	Navigation     []NavigationItem
	Breadcrumbs    []NavigationItem
	Destination    string
	ActiveURL      string
	Props          inertia.Props
	SlotProps      map[string]inertia.Props
	ViewData       map[string]any
	modules        map[string]bool
	appearance     appearanceView
	settings       []settingItem
	searchItems    []NavigationItem
}

// HasModule reports whether the panel includes the indicated module.
func (s *PanelState) HasModule(id string) bool { return s.modules[id] }

type registeredRoute struct {
	Route
	name string
}

type registry struct {
	root         string
	modules      map[string]bool
	ordered      []Module
	pages        map[string]string
	routes       []registeredRoute
	routesByName map[string]registeredRoute
	navigation   []Navigation
	navByID      map[string]Navigation
	navRoutes    map[string]registeredRoute
	slots        map[string][]Slot
	slotOwners   map[string]string
	settings     []Setting
	settingSlots map[string]string
	migrations   []db.Migration
	migrationIDs map[string]bool
}

var moduleID = regexp.MustCompile(`^[a-z][a-z0-9_.-]*$`)

func compileRegistry(modules []Module, bundle clientBundle) (*registry, error) {
	ordered, err := orderModules(modules)
	if err != nil {
		return nil, err
	}

	reg := &registry{
		root: rootPage, modules: make(map[string]bool), ordered: ordered,
		pages:        map[string]string{rootPage: "core", errorPage: "core"},
		routesByName: make(map[string]registeredRoute), navByID: make(map[string]Navigation),
		navRoutes: make(map[string]registeredRoute), slots: make(map[string][]Slot),
		slotOwners: make(map[string]string), migrationIDs: make(map[string]bool),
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
	if err := reg.compileSettings(ordered); err != nil {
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
		if _, duplicate := byID[module.ID]; duplicate || !moduleID.MatchString(module.ID) {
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
	if module.Validate != nil {
		if err := module.Validate(); err != nil {
			return err
		}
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

	return nil
}

func (reg *registry) addRoutes(module Module) error {
	for i, route := range module.Routes {
		if route.Method == "" || strings.ContainsAny(route.Method, " \t\r\n") || !panelRelativePath(route.Path) || route.Path == "/" {
			return fmt.Errorf("invalid or reserved route %q %q", route.Method, route.Path)
		}
		if route.Page != "" && reg.pages[route.Page] != module.ID {
			return fmt.Errorf("route %q must use a page declared by its module: %q", route.Path, route.Page)
		}
		if route.Handler == nil && route.Page == "" {
			return fmt.Errorf("route %q requires a page or handler", route.Path)
		}
		if route.Handler == nil {
			page := route.Page
			route.Handler = func(*web.Request) *web.Response { return inertia.Render(page) }
		}
		name := "flint.route." + module.ID + "." + strconv.Itoa(i)
		reg.registerRoute(registeredRoute{Route: route, name: name})
	}

	return nil
}

func (reg *registry) registerRoute(route registeredRoute) {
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
		switch slot.Position {
		case SlotHeader, SlotSidebar, SlotBreadcrumbs, SlotFooter:
		default:
			return fmt.Errorf("unknown slot position %q", slot.Position)
		}
		reg.slots[slot.Position] = append(reg.slots[slot.Position], slot)
		reg.slotOwners[slot.ID] = module.ID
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
	if err := bundle.checkRegistry(reg); err != nil {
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
	if destination.Path != "/" && (!destination.Hidden || destination.Path != "") {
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
	router := routing.New().Prefix(panelPath)
	router.Inertia("/", reg.root).Name(rootRouteName)
	for _, route := range reg.routes {
		router.Match([]string{route.Method}, route.Path, route.Handler).Name(route.name)
	}
	if _, err := router.Handler(); err != nil {
		return fmt.Errorf("invalid module routes: %w", err)
	}

	return nil
}
