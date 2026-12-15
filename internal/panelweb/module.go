// Package panelweb defines the Laravel Go contracts used by Flint's built-in modules.
package panelweb

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/appearance"
	"github.com/assurrussa/flint/internal/appearance/project"
)

const (
	PanelPath        = "/admin"
	AdminLoginPath   = "/login"
	AdminLogoutPath  = "/logout"
	AdminAccountPath = "/auth/account"
	ResourceIDPrefix = "flint.resource."
	AppearanceID     = "flint.appearance"
	AppearancePath   = "/settings/appearance"
	AppearancePage   = "Flint/Settings/Appearance"
	ProfileID        = "flint.profile"
	ProfilePath      = "/settings/profile"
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
	Pages           []string
	Routes          []Route
	// Middleware wraps every route owned by this module after panel admission and RBAC.
	Middleware      []web.Middleware
	Navigation      []Navigation
	Slots           []Slot
	Settings        []Setting
	Migrations      []db.Migration
	// Resources adds model registrations to the panel's installed CRUD module.
	Resources []Registration
	// ResourcePatches extends already-registered resources before compilation.
	ResourcePatches []ResourcePatch
	// Package registers this optional module's Laravel services and external routes.
	Package  laravel.Package
	Validate func() error
	Share    func(*web.Request, *PanelState) error
	// ServerRuntime starts this module's HTTP services, calls serve once when
	// ready, and joins its workers before returning. The context ends when
	// the host starts shutting down. Dependencies start first and stop last.
	ServerRuntime func(ctx context.Context, serve func(context.Context) error) error
	// ShareReadOnly opts an existing Share callback into read-only role requests.
	// It must use the bound access decision and must not expose personal actions.
	ShareReadOnly bool
	providesCRUD  bool
	extendRoutes  RouteExtension

	projectAppearance *project.Service
	feature           any
	beforeCompile     func(any) error
	afterCompile      func(any) error
}

// SetModuleFeature attaches internal configuration to a built-in module.
func SetModuleFeature(module *Module, feature any) { module.feature = feature }

// ModuleFeature returns the internal configuration attached to a built-in module.
func ModuleFeature(module Module) any { return module.feature }

// SetCompileHooks attaches internal pre- and post-registry compile hooks to a built-in module.
func SetCompileHooks(module *Module, before, after func(any) error) {
	module.beforeCompile = before
	module.afterCompile = after
}

// ModuleBeforeCompile returns the pre-registry compile hook, if any.
func ModuleBeforeCompile(module Module) func(any) error { return module.beforeCompile }

// ModuleAfterCompile returns the post-registry compile hook, if any.
func ModuleAfterCompile(module Module) func(any) error { return module.afterCompile }

// Route declares a method and path relative to the panel base. A Page without a Handler
// renders the declared Inertia component. A Handler may supply dynamic props.
// Destination is the navigation ID used for the active link and breadcrumbs.
// Authorize protects direct access. Return resource.ErrForbidden for denial.
type Route struct {
	Method      string
	Path        string
	Page        string
	Destination string
	// Permission requires a global RBAC grant for this route.
	Permission string
	Authorize  func(*web.Request) error
	// Middleware wraps this route after panel admission, RBAC and module middleware.
	Middleware []web.Middleware
	Handler    web.Handler
	// ReadOnlyView exposes this GET handler on the read-only panel namespace.
	// The handler and its callbacks must not write or redirect to a live action.
	ReadOnlyView bool
	api          bool
	binary       bool
	uploadLimit  int64
	navigation   *Navigation
	prepare      func(*web.Request, func(string) string) (*web.Request, *web.Response)
}

// WithNavigation describes a GET page and its navigation in one declaration.
// The route supplies the path and access policy; leave Path, Group and Authorize
// unset here. Parent defaults to HomeDestination. Hidden pages still have
// breadcrumbs; parameterized routes must be hidden.
func (r Route) WithNavigation(item Navigation) Route {
	r.navigation = &item
	return r
}

// RouteNavigation exposes an inline declaration to the panel registry.
func RouteNavigation(r Route) *Navigation { return r.navigation }

// Navigation declares an authorized destination or a breadcrumb. Hidden
// destinations participate in breadcrumbs. Use an empty Path for a dynamic
// breadcrumb without a corresponding list URL.
type Navigation struct {
	ID     string
	Title  string
	Titles map[string]string
	Path   string
	Parent string
	Order  int
	Hidden bool
	// Group makes this destination a non-link heading for its visible children.
	Group     bool
	Authorize func(*web.Request) error
}

// NavigationItem is the permitted public projection of a destination.
type NavigationItem struct {
	ID     string            `json:"id"`
	Title  string            `json:"title"`
	Titles map[string]string `json:"titles,omitempty"`
	URL    string            `json:"url,omitempty"`
	Parent string            `json:"parent,omitempty"`
	Group  bool              `json:"group,omitempty"`
}

// Slot installs a client component in header, sidebar, breadcrumbs or footer.
// ID is its renderer identifier. Order then ID determine position.
type Slot struct {
	ID           string `json:"id"`
	Position     string `json:"-"`
	Order        int    `json:"-"`
	ShowReadOnly bool   `json:"-"`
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
	runtime        RuntimeState
}

// HasModule reports whether the panel includes the indicated module.
func (s *PanelState) HasModule(id string) bool { return s.runtime.Modules[id] }

const (
	SettingsID    = "flint.settings"
	SettingsPage  = "Flint/Settings/Index"
	SettingsPath  = "/settings"
	InterfaceID   = "flint.settings.interface"
	InterfacePath = SettingsPath + "/interface"
)

// SettingGroup identifies a section of the settings navigation.
type SettingGroup string

const (
	// SettingInterface groups personal controls on the Interface page.
	SettingInterface SettingGroup = "interface"
	// SettingAppearance groups project controls on the Appearance page.
	SettingAppearance SettingGroup = "appearance"
	// SettingSecurity groups links to account security managed by the host.
	SettingSecurity SettingGroup = "security"
	// SettingProject groups links to module settings shared across the project.
	SettingProject SettingGroup = "project"
)

// Setting contributes a component or a local host link to Settings.
// Component is a renderer ID registered in the SDK slots map. The renderer
// receives the shell props and data from PanelState.SlotProps[ID].
// The setting ID cannot also identify a registered shell slot.
// URL is an absolute path on the host. Authorize limits visibility only. The
// host is also responsible for enforcing access to its pages and mutations.
type Setting struct {
	ID        string
	Group     SettingGroup
	Title     string
	Titles    map[string]string
	Order     int
	Component string
	URL       string
	// SettingsPage keeps the appearance draft across visits to this Inertia
	// settings screen. Leave false for a link to a resource or host page.
	SettingsPage bool
	Authorize    func(*web.Request) error
	ShowReadOnly bool
}

type SettingItem struct {
	ID           string            `json:"id"`
	Group        SettingGroup      `json:"group"`
	Title        string            `json:"title"`
	Titles       map[string]string `json:"titles,omitempty"`
	Component    string            `json:"component,omitempty"`
	URL          string            `json:"url,omitempty"`
	Inertia      bool              `json:"inertia,omitzero"`
	Project      bool              `json:"project,omitzero"`
	SettingsPage bool              `json:"settingsPage,omitzero"`
}

// RuntimeState is the authorized data shared by the registry and built-in modules.
type RuntimeState struct {
	Modules     map[string]bool
	Appearance  AppearanceView
	Settings    []SettingItem
	Back        NavigationItem
	SearchItems []NavigationItem
}

// StateData gives the registry and built-in modules access to internal page data.
func StateData(state *PanelState) *RuntimeState { return &state.runtime }

type AppearanceView struct {
	appearance.Preference
	Project        appearance.Project `json:"project"`
	CanEditProject bool               `json:"canEditProject"`
}
