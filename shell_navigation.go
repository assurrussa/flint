package flint

import (
	"errors"
	"fmt"
	"maps"
	"strings"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/modules/dashboard"
	"github.com/assurrussa/flint/internal/modules/search"
	"github.com/assurrussa/flint/internal/modules/sidebar"
	"github.com/assurrussa/flint/internal/modules/workspace"
	"github.com/assurrussa/flint/internal/panelweb"
	store "github.com/assurrussa/flint/internal/workspace"
)

const (
	MetricWidget       = panelweb.MetricWidget
	ChartWidget        = panelweb.ChartWidget
	DistributionWidget = panelweb.DistributionWidget
	ListWidget         = panelweb.ListWidget
	ActivityWidget     = panelweb.ActivityWidget
	ActionsWidget      = panelweb.ActionsWidget
	MonitorWidget      = panelweb.MonitorWidget
	CustomWidget       = panelweb.CustomWidget

	SettingInterface  = panelweb.SettingInterface
	SettingAppearance = panelweb.SettingAppearance
	SettingSecurity   = panelweb.SettingSecurity
	SettingProject    = panelweb.SettingProject
)

type (
	// PageOptions declares an application screen and its optional API. ID names
	// both the module and the navigation destination. All paths are panel-relative.
	PageOptions = panelweb.PageOptions

	// WidgetKind selects a built-in or custom widget renderer in both clients.
	WidgetKind = panelweb.WidgetKind
	// DashboardWidget describes a home-page widget. Span is its width in a
	// twelve-column grid. Destination limits the widget to a visible menu item.
	// Load must scope its own data, including activity, to the current viewer.
	DashboardWidget = panelweb.DashboardWidget
	// WidgetEmptyState supplies plain text for a widget with no visible data.
	WidgetEmptyState = panelweb.WidgetEmptyState
	// WidgetData is display data, never executable content.
	WidgetData = panelweb.WidgetData
	// WidgetDelta carries an optional metric delta badge label and tone.
	WidgetDelta = panelweb.WidgetDelta
	// WidgetChart carries structured chart series data for the built-in SVG chart.
	WidgetChart = panelweb.WidgetChart
	// ChartSeries describes one named series inside a WidgetChart.
	ChartSeries = panelweb.ChartSeries
	// ChartPoint describes one labelled data point inside a ChartSeries.
	ChartPoint = panelweb.ChartPoint
	// WidgetItem links to an authorized panel destination.
	WidgetItem = panelweb.WidgetItem

	// NavigationBadge decorates a sidebar entry. Icon names come from Flint's
	// icon set. A positive Count takes precedence over a localized Text label.
	// Tone may be neutral (default), primary, success, warning or danger.
	NavigationBadge = panelweb.NavigationBadge
	// NavigationBadgeProvider returns an optional decoration for a visible destination ID.
	NavigationBadgeProvider = panelweb.NavigationBadgeProvider

	// RecordNavigationOptions selects the command palette resources and badge interval.
	RecordNavigationOptions = search.RecordNavigationOptions

	// SettingGroup identifies a section of the settings navigation.
	SettingGroup = panelweb.SettingGroup
	// Setting contributes a component or local host link to Settings.
	Setting = panelweb.Setting

	// WorkspaceOptions configures optional features of the personal workspace.
	WorkspaceOptions = workspace.Options
)

// Shell supplies a dashboard, sidebar, breadcrumbs and navigation search
// followed by the application's modules. It requires no CRUD registrations,
// database tables or second login.
func Shell(modules ...Module) []Module {
	return append([]Module{Dashboard(), Sidebar(), Breadcrumbs(), Search()}, modules...)
}

// StandardModules returns the baseline host-authenticated panel. Pass the
// result to New and append modules contributing application resources.
func StandardModules() []Module {
	return []Module{Dashboard(), CRUD(), Sidebar(), Breadcrumbs(), Search()}
}

// Load adapts a typed loader func(*web.Request) (T, error) to [PageOptions].Load.
func Load[T any](fn func(*web.Request) (T, error)) func(*web.Request) (any, error) {
	return panelweb.Load(fn)
}

// PageWith registers one Inertia screen with a strongly typed loader func(*web.Request) (T, error).
func PageWith[T any](options PageOptions, load func(*web.Request) (T, error)) Module {
	return panelweb.PageWith(options, load)
}

// Page registers one Inertia screen, with no CRUD or model dependencies.
// Use Module with Route.WithNavigation directly for custom response handling.
func Page(options PageOptions) Module {
	return panelweb.Page(options)
}

// DashboardWidgets extends Dashboard without replacing the default resource list.
// Any module can also contribute widgets via [Module].Widgets; all widgets are
// aggregated in module order. Role previews do not call host-supplied providers.
func DashboardWidgets(widgets ...DashboardWidget) Module {
	return dashboard.Widgets(widgets...)
}

// ResourceDestination returns the navigation ID for a registered resource.
func ResourceDestination(key string) string { return panelweb.ResourceIDPrefix + key }

// NavigationBadges asks the host for decorations on authorized, visible
// destinations. Any module can also contribute badges via [Module].NavigationBadges.
// The host must scope counts to the current viewer, and should return an empty
// badge if none applies. Role preview skips badge providers.
func NavigationBadges(resolve func(*web.Request, string) NavigationBadge) Module {
	return sidebar.Badges(resolve)
}

// RecordNavigation adds server-side search and direct record previews. Only
// explicitly selected resources participate. Role preview keeps page search.
func RecordNavigation(options RecordNavigationOptions) Module {
	return search.RecordNavigation(options, func(r *web.Request) search.Sources {
		ops := From(r).operations.Load()
		return search.Sources{Resources: ops.resources, Providers: ops.searchProviders}
	})
}

// Workspace installs per-account grid views, navigation, dashboard and display preferences.
func Workspace(options ...WorkspaceOptions) Module {
	var cfg WorkspaceOptions
	if len(options) > 0 {
		cfg = options[0]
	}
	cfg.Grids = maps.Clone(cfg.Grids)
	module := workspace.New(cfg)
	if len(cfg.Grids) != 0 {
		panelweb.SetCompileHooks(&module, nil, func(raw any) error {
			ctx, ok := raw.(*compileContext)
			if !ok {
				return errors.New("flint: invalid workspace compile context")
			}
			for key, id := range cfg.Grids {
				_, reserved := ctx.operations.resources[key]
				dest, exists := ctx.registry.NavByID[id]
				_, collision := ctx.registry.NavByID[key]
				if !store.ValidKey(key) || len(key) > 255 || strings.TrimSpace(key) != key || reserved || key == accessAdministratorsID ||
					(collision && id != key) || !exists || dest.Path == "" || dest.Hidden || id == panelweb.HomeDestination ||
					strings.HasPrefix(id, panelweb.ResourceIDPrefix) || id == accessAdministratorsID {
					return fmt.Errorf("flint: invalid workspace grid %q for destination %q", key, id)
				}
			}
			ctx.operations.workspaceGrids = cfg.Grids
			return nil
		})
	}
	if len(options) > 1 {
		validate := module.Validate
		module.Validate = func() error {
			if validate != nil {
				if err := validate(); err != nil {
					return err
				}
			}
			return errors.New("flint: expected at most one WorkspaceOptions")
		}
	}
	return module
}
