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
	// SlotResourceHeaderActions places controls alongside the resource list heading actions.
	SlotResourceHeaderActions = "resource.header.actions"
	// SlotResourceIndexBefore renders above the resource table panel.
	SlotResourceIndexBefore = "resource.index.before"
	// SlotResourceIndexAfter renders below the resource table panel.
	SlotResourceIndexAfter = "resource.index.after"
	// SlotResourceDetail renders inside the record detail dialog.
	SlotResourceDetail = "resource.detail"
	// SlotResourceFormBefore renders above a resource create/edit form.
	SlotResourceFormBefore = "resource.form.before"
	// SlotResourceFormAfter renders below a resource create/edit form.
	SlotResourceFormAfter = "resource.form.after"
	// SlotResourceFormAside renders in an aside column next to a resource form.
	SlotResourceFormAside = "resource.form.aside"
	// SlotDashboardBefore renders on the dashboard above widgets and resources.
	SlotDashboardBefore = "dashboard.before"
	// SlotDashboardAfter renders on the dashboard below widgets and resources.
	SlotDashboardAfter = "dashboard.after"
)

// IconSpec defines a custom SVG path icon that can be registered from Go and
// rendered anywhere <Icon name="..." /> or menu icons are displayed.
type IconSpec struct {
	ViewBox string   `json:"viewBox,omitempty"`
	Paths   []string `json:"paths"`
}

// Module contributes routes, navigation and client components to a panel.
// Install one implementation of a module ID per panel. Requires lists module
// IDs that must also be present and whose Share callbacks run first.
type Module struct {
	ID       string
	Requires []string
	RootPage string
	Pages    []string
	Routes   []Route
	// Middleware wraps every route owned by this module after panel admission and RBAC.
	Middleware []web.Middleware
	Navigation []Navigation
	Slots      []Slot
	Settings   []Setting
	Migrations []db.Migration
	// Resources adds model registrations to the panel's installed CRUD module.
	Resources []Registration
	// ResourcePatches extends already-registered resources before compilation.
	ResourcePatches []ResourcePatch
	// Widgets contributes home-page widgets aggregated across all installed modules.
	Widgets []DashboardWidget
	// HeaderLinks adds shortcuts to the shared header in module order.
	HeaderLinks []HeaderLink
	// NavigationBadges decorates visible authorized navigation destinations.
	NavigationBadges NavigationBadgeProvider
	// SearchProviders adds server-side search sources to the command palette.
	SearchProviders []SearchProvider
	// Permissions declares RBAC permission keys registered when Access is installed.
	Permissions []string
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
	ShareReadOnly      bool
	requiredTables     map[string][]string
	writesPanelJournal bool
	providesCRUD       bool
	extendRoutes       RouteExtension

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
	// Feature gates this route behind a registered go.laravel.com/feature flag (fail-closed, 404 when inactive).
	Feature   string
	Authorize func(*web.Request) error
	// Middleware wraps this route after panel admission, RBAC and module middleware.
	Middleware []web.Middleware
	Handler    web.Handler
	// Precognition handles live validation on a POST, PUT or PATCH route.
	// It runs instead of Handler after the usual panel and route policies.
	Precognition web.Handler
	// ReadOnlyView exposes this GET handler on the read-only panel namespace.
	// The handler and its callbacks must not write or redirect to a live action.
	ReadOnlyView       bool
	name               string
	problem            string
	requiresPermission bool
	additional         []string
	api                bool
	binary             bool
	uploadLimit        int64
	navigation         *Navigation
	keepQuery          []string
	prepare            func(*web.Request, func(string) string) (*web.Request, *web.Response)
}

// Navigation declares an authorized destination or a breadcrumb. Hidden
// destinations participate in breadcrumbs. Use an empty Path for a dynamic
// breadcrumb without a corresponding list URL.
type Navigation struct {
	Tooltip string `json:"tooltip,omitempty"`
	ID      string
	Title   string
	Titles  map[string]string
	Path    string
	Parent  string
	Order   int
	Hidden  bool
	// Icon names the sidebar icon. A dynamic badge can override it.
	Icon string
	// Group makes this destination a non-link heading for its visible children.
	Group bool
	// Feature hides this destination when the named go.laravel.com/feature flag is inactive.
	Feature   string
	Authorize func(*web.Request) error
}

// NavigationItem is the permitted public projection of a destination.
type NavigationItem struct {
	Tooltip string            `json:"tooltip,omitempty"`
	ID      string            `json:"id"`
	Title   string            `json:"title"`
	Titles  map[string]string `json:"titles,omitempty"`
	URL     string            `json:"url,omitempty"`
	Parent  string            `json:"parent,omitempty"`
	Group   bool              `json:"group,omitempty"`
	Icon    string            `json:"icon,omitempty"`
}

// HeaderLink contributes a shortcut to one visible navigation Destination or
// one resource Link. Authorize can further restrict the shortcut. Count runs
// only for an authorized link and must scope its data to the current viewer.
// Only positive counts are shown. Role previews skip these contributions.
type HeaderLink struct {
	Tooltip     string `json:"tooltip,omitempty"`
	ID          string
	Label       string
	Labels      map[string]string
	Icon        string
	Destination string
	Link        ResourceListLink
	Authorize   func(*web.Request) error
	Count       func(*web.Request) (int, error)
}

// Slot installs a client component in a shell, dashboard or resource position.
// ID is its renderer identifier. Order then ID determine placement.
// Target optionally scopes a resource slot to one resource key (or a shell slot to one destination).
type Slot struct {
	ID           string                   `json:"id"`
	Position     string                   `json:"-"`
	Target       string                   `json:"target,omitempty"`
	Order        int                      `json:"-"`
	Permission   string                   `json:"-"`
	Authorize    func(*web.Request) error `json:"-"`
	ShowReadOnly bool                     `json:"-"`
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
	SlotProps      map[string]any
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
	Modules        map[string]bool
	Appearance     AppearanceView
	Settings       []SettingItem
	Back           NavigationItem
	SearchItems    []NavigationItem
	LocaleMessages map[string]string
}

// StateData gives the registry and built-in modules access to internal page data.
func StateData(state *PanelState) *RuntimeState { return &state.runtime }

type AppearanceView struct {
	appearance.Preference
	Project        appearance.Project `json:"project"`
	CanEditProject bool               `json:"canEditProject"`
}

// WidgetKind selects a built-in or custom widget renderer in both clients.
type WidgetKind string

const (
	MetricWidget       WidgetKind = "metric"
	ChartWidget        WidgetKind = "chart"
	DistributionWidget WidgetKind = "distribution"
	ListWidget         WidgetKind = "list"
	ActivityWidget     WidgetKind = "activity"
	ActionsWidget      WidgetKind = "actions"
	MonitorWidget      WidgetKind = "monitor"
	CustomWidget       WidgetKind = "custom"
)

// DashboardWidget describes a home-page widget. Span is its width in a
// twelve-column grid. Destination limits the widget to a visible menu item.
// Permission checks a registered RBAC grant against the request-bound RCU decision.
// Load must scope its own data, including activity, to the current viewer.
type DashboardWidget struct {
	Tooltip     string `json:"tooltip,omitempty"`
	staticLinks []ResourceListLink
	Key         string                                 `json:"key"`
	Title       string                                 `json:"title"`
	Titles      map[string]string                      `json:"titles,omitempty"`
	Kind        WidgetKind                             `json:"kind"`
	Component   string                                 `json:"component,omitempty"`
	Span        int                                    `json:"span"`
	Destination string                                 `json:"-"`
	Permission  string                                 `json:"-"`
	Feature     string                                 `json:"-"`
	Authorize   func(*web.Request) error               `json:"-"`
	Load        func(*web.Request) (WidgetData, error) `json:"-"`
	EmptyState  *WidgetEmptyState                      `json:"-"`
}

// WidgetEmptyState supplies plain text for a widget with no visible data.
type WidgetEmptyState struct {
	Text         string            `json:"text"`
	Translations map[string]string `json:"translations,omitempty"`
}

// WidgetDelta describes an optional trend delta badge displayed on a metric widget.
type WidgetDelta struct {
	Text string `json:"text"`
	Tone string `json:"tone,omitempty"`
}

// ChartPoint is one labeled numeric sample within a chart series.
type ChartPoint struct {
	Label  string            `json:"label"`
	Labels map[string]string `json:"labels,omitempty"`
	Value  float64           `json:"value"`
	Detail string            `json:"detail,omitempty"`
}

// ChartSeries is one named data series in a multi-series dashboard chart.
type ChartSeries struct {
	Key    string            `json:"key"`
	Label  string            `json:"label"`
	Labels map[string]string `json:"labels,omitempty"`
	Tone   string            `json:"tone,omitempty"`
	Points []ChartPoint      `json:"points"`
}

// WidgetChart carries multi-series chart data rendered by Flint's SVG Chart component.
type WidgetChart struct {
	Type         string            `json:"type,omitempty"` // line | area | bar | donut
	Series       []ChartSeries     `json:"series"`
	Periods      []string          `json:"periods,omitempty"`
	ActivePeriod string            `json:"activePeriod,omitempty"`
	YLabel       string            `json:"yLabel,omitempty"`
	YLabels      map[string]string `json:"yLabels,omitempty"`
}

// WidgetData is display data, never executable content.
type WidgetData struct {
	Value string       `json:"value,omitempty"`
	Delta *WidgetDelta `json:"delta,omitempty"`
	Chart *WidgetChart `json:"chart,omitempty"`
	Items []WidgetItem `json:"items,omitempty"`
	Data  any          `json:"data,omitempty"`
}

// WidgetItem links to an authorized panel destination. Create additionally
// checks permission to open a resource's ordinary create form.
type WidgetItem struct {
	Tooltip     string            `json:"tooltip,omitempty"`
	Label       string            `json:"label"`
	Labels      map[string]string `json:"labels,omitempty"`
	Detail      string            `json:"detail,omitempty"`
	Details     map[string]string `json:"details,omitempty"`
	Value       int64             `json:"value"`
	Destination string            `json:"-"`
	Create      bool              `json:"-"`
	// Link opens a resource list instead of a navigation Destination.
	Link ResourceListLink `json:"-"`
}

// NavigationBadge decorates a sidebar entry. Icon names come from Flint's
// icon set. A positive Count takes precedence over a localized Text label.
// Tone may be neutral (default), primary, success, warning or danger.
type NavigationBadge struct {
	Tooltip string            `json:"tooltip,omitempty"`
	Icon    string            `json:"icon,omitempty"`
	Count   int               `json:"count,omitempty"`
	Text    string            `json:"text,omitempty"`
	Texts   map[string]string `json:"texts,omitempty"`
	Tone    string            `json:"tone,omitempty"`
}

// NavigationBadgeProvider returns an optional decoration for a visible destination ID.
type NavigationBadgeProvider func(r *web.Request, destinationID string) (NavigationBadge, bool)

// SearchItem represents one server-side result displayed in the command palette.
type SearchItem struct {
	ID     string            `json:"id"`
	Title  string            `json:"title"`
	Titles map[string]string `json:"titles,omitempty"`
	URL    string            `json:"url"`
	Group  string            `json:"group"`
	Groups map[string]string `json:"groups,omitempty"`
}

// SearchProvider returns authorized command-palette results for a non-empty search term.
type SearchProvider func(r *web.Request, query string) ([]SearchItem, error)

// SetRequiredTables binds immutable table suffixes and key columns to a built-in
// module. The panel applies its resolved prefix when inspecting the writer.
func SetRequiredTables(module *Module, tables map[string][]string) {
	module.requiredTables = tables
}

// RequiredTables returns the read-only schema declarations for this module.
func RequiredTables(module Module) map[string][]string { return module.requiredTables }

// MarkPanelJournalWriter declares a module that logs events on the panel
// connection when the host supplies a journal, independently of record history.
func MarkPanelJournalWriter(module *Module) { module.writesPanelJournal = true }

// WritesPanelJournal reports whether the module uses the application's journal.
func WritesPanelJournal(module Module) bool { return module.writesPanelJournal }
