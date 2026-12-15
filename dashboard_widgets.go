package flint

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/featuregate"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/workspace"
	"github.com/assurrussa/flint/resource"
)

// WidgetKind selects a built-in or custom widget renderer in both clients.
type WidgetKind = panelweb.WidgetKind

const (
	MetricWidget       = panelweb.MetricWidget
	ChartWidget        = panelweb.ChartWidget
	DistributionWidget = panelweb.DistributionWidget
	ListWidget         = panelweb.ListWidget
	ActivityWidget     = panelweb.ActivityWidget
	ActionsWidget      = panelweb.ActionsWidget
	MonitorWidget      = panelweb.MonitorWidget
	CustomWidget       = panelweb.CustomWidget
)

type (
	// DashboardWidget describes a home-page widget. Span is its width in a
	// twelve-column grid. Destination limits the widget to a visible menu item.
	// Load must scope its own data, including activity, to the current viewer.
	DashboardWidget = panelweb.DashboardWidget
	// WidgetEmptyState supplies plain text for a widget with no visible data.
	WidgetEmptyState = panelweb.WidgetEmptyState
	// WidgetData is display data, never executable content.
	WidgetData = panelweb.WidgetData
	// WidgetItem links to an authorized panel destination.
	WidgetItem = panelweb.WidgetItem
)

type loadedWidget struct {
	DashboardWidget
	Value      string            `json:"value,omitempty"`
	Items      []widgetLink      `json:"items,omitempty"`
	Data       any               `json:"data,omitempty"`
	Failed     bool              `json:"failed,omitempty"`
	EmptyState *WidgetEmptyState `json:"emptyState,omitempty"`
}

type widgetLink struct {
	WidgetItem
	URL string `json:"url,omitempty"`
}

// DashboardWidgets extends Dashboard without replacing the default resource list.
// Any module can also contribute widgets via [Module].Widgets; all widgets are
// aggregated in module order. Role previews do not call host-supplied providers.
func DashboardWidgets(widgets ...DashboardWidget) Module {
	items := slices.Clone(widgets)
	for i := range items {
		items[i].Titles = maps.Clone(items[i].Titles)
		if empty := items[i].EmptyState; empty != nil {
			items[i].EmptyState = &WidgetEmptyState{Text: empty.Text, Translations: maps.Clone(empty.Translations)}
		}
	}
	return Module{
		ID:       "flint.dashboard-widgets",
		Requires: []string{"flint.dashboard"},
		Widgets:  items,
		Validate: func() error { return validateWidgets(items) },
	}
}

func shareDashboardWidgets(r *web.Request, state *PanelState, items []DashboardWidget) {
	if state.Destination != panelweb.HomeDestination {
		return
	}
	links := make(map[string]string, len(state.Navigation))
	for _, link := range state.Navigation {
		if link.URL != "" {
			links[link.ID] = link.URL
		}
	}
	data := make([]loadedWidget, 0, len(items))
	for _, item := range items {
		if !featuregate.Active(r.Context(), item.Feature) {
			continue
		}
		if item.Destination != "" && links[item.Destination] == "" {
			continue
		}
		if checkAccess(r, item.Permission, item.Authorize) != nil {
			continue
		}
		if widget, ok := loadWidget(r, item, links); ok {
			data = append(data, widget)
		}
	}
	state.Props["dashboardWidgets"] = data
}

func loadWidget(r *web.Request, item DashboardWidget, links map[string]string) (loadedWidget, bool) {
	values, err := item.Load(r)
	if errors.Is(err, resource.ErrForbidden) {
		return loadedWidget{}, false
	}
	widget := loadedWidget{DashboardWidget: item, Failed: err != nil}
	if err != nil {
		return widget, true
	}
	widget.Value = values.Value
	widget.Data = values.Data
	for _, entry := range values.Items {
		if link, allow := widgetDestination(r, entry, links); allow {
			widget.Items = append(widget.Items, widgetLink{WidgetItem: entry, URL: link})
		}
	}
	if widget.Value == "" && len(widget.Items) == 0 && widget.Data == nil {
		widget.EmptyState = item.EmptyState
	}
	return widget, item.Kind != ActionsWidget || len(widget.Items) > 0
}

func validateWidgetKind(w DashboardWidget) error {
	switch w.Kind {
	case MetricWidget, ActionsWidget:
		if w.EmptyState != nil {
			return fmt.Errorf("flint: dashboard widget %q needs a row widget kind for an empty state", w.Key)
		}
	case ChartWidget, DistributionWidget, ListWidget, ActivityWidget, MonitorWidget:
		if w.EmptyState != nil && strings.TrimSpace(w.EmptyState.Text) == "" {
			return fmt.Errorf("flint: dashboard widget %q needs nonblank empty state text", w.Key)
		}
	case CustomWidget:
		if strings.TrimSpace(w.Component) == "" {
			return fmt.Errorf("flint: custom dashboard widget %q requires a component ID", w.Key)
		}
		if w.EmptyState != nil && strings.TrimSpace(w.EmptyState.Text) == "" {
			return fmt.Errorf("flint: dashboard widget %q needs nonblank empty state text", w.Key)
		}
	default:
		return errors.New("flint: unknown dashboard widget kind")
	}
	if w.Kind != CustomWidget && strings.TrimSpace(w.Component) != "" {
		return fmt.Errorf("flint: dashboard widget %q sets a component ID on non-custom kind %q", w.Key, w.Kind)
	}
	return nil
}

func validateWidgets(items []DashboardWidget) error {
	seen := map[string]bool{}
	if len(items) > 100 {
		return errors.New("flint: at most 100 dashboard widgets are supported")
	}
	for _, w := range items {
		if err := validateWidgetKind(w); err != nil {
			return err
		}
		if !workspace.ValidKey(w.Key) || seen[w.Key] {
			return fmt.Errorf("flint: invalid or duplicate dashboard widget key %q", w.Key)
		}
		if strings.TrimSpace(w.Title) == "" || w.Span < 1 || w.Span > 12 {
			return fmt.Errorf("flint: dashboard widget %q needs a title and span of 1 to 12", w.Key)
		}
		if w.Load == nil {
			return fmt.Errorf("flint: dashboard widget %q has an invalid declaration or missing data source", w.Key)
		}
		seen[w.Key] = true
	}
	return nil
}

func widgetDestination(r *web.Request, item WidgetItem, links map[string]string) (string, bool) {
	target := links[item.Destination]
	if !item.Create {
		return target, item.Destination == "" || target != ""
	}
	key, ok := strings.CutPrefix(item.Destination, panelweb.ResourceIDPrefix)
	if !ok || target == "" {
		return "", false
	}
	source := From(r).operations.Load().resources[key]
	if source == nil || source.Authorize(r, resource.Create) != nil {
		return "", false
	}
	action := panelweb.MutationURL(r, target+"/create")
	return action, action != ""
}
