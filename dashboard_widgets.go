package flint

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/workspace"
	"github.com/assurrussa/flint/resource"
)

// WidgetKind selects a built-in, accessible renderer in both clients.
type WidgetKind string

const (
	MetricWidget       WidgetKind = "metric"
	ChartWidget        WidgetKind = "chart"
	DistributionWidget WidgetKind = "distribution"
	ListWidget         WidgetKind = "list"
	ActivityWidget     WidgetKind = "activity"
	ActionsWidget      WidgetKind = "actions"
	MonitorWidget      WidgetKind = "monitor"
)

// DashboardWidget describes a home-page widget. Span is its width in a
// twelve-column grid. Destination limits the widget to a visible menu item.
// Load must scope its own data, including activity, to the current viewer.
type DashboardWidget struct {
	Key         string                                 `json:"key"`
	Title       string                                 `json:"title"`
	Titles      map[string]string                      `json:"titles,omitempty"`
	Kind        WidgetKind                             `json:"kind"`
	Span        int                                    `json:"span"`
	Destination string                                 `json:"-"`
	Authorize   func(*web.Request) error               `json:"-"`
	Load        func(*web.Request) (WidgetData, error) `json:"-"`
	EmptyState  *WidgetEmptyState                      `json:"-"`
}

// WidgetEmptyState supplies plain text for a row widget with no visible data.
type WidgetEmptyState struct {
	Text         string            `json:"text"`
	Translations map[string]string `json:"translations,omitempty"`
}

// WidgetData is display data, never executable content.
type WidgetData struct {
	Value string       `json:"value,omitempty"`
	Items []WidgetItem `json:"items,omitempty"`
}

// WidgetItem links to an authorized panel destination. Create additionally
// checks permission to open a resource's ordinary create form.
type WidgetItem struct {
	Label       string            `json:"label"`
	Labels      map[string]string `json:"labels,omitempty"`
	Detail      string            `json:"detail,omitempty"`
	Value       int64             `json:"value"`
	Destination string            `json:"-"`
	Create      bool              `json:"-"`
}

type loadedWidget struct {
	DashboardWidget
	Value      string            `json:"value,omitempty"`
	Items      []widgetLink      `json:"items,omitempty"`
	Failed     bool              `json:"failed,omitempty"`
	EmptyState *WidgetEmptyState `json:"emptyState,omitempty"`
}

type widgetLink struct {
	WidgetItem
	URL string `json:"url,omitempty"`
}

// DashboardWidgets extends Dashboard without replacing the default resource list.
// Providers run only on the home page. A failing data source leaves the other
// widgets usable. Role previews do not call host-supplied providers.
func DashboardWidgets(widgets ...DashboardWidget) Module {
	items := slices.Clone(widgets)
	for i := range items {
		items[i].Titles = maps.Clone(items[i].Titles)
		if empty := items[i].EmptyState; empty != nil {
			items[i].EmptyState = &WidgetEmptyState{Text: empty.Text, Translations: maps.Clone(empty.Translations)}
		}
	}
	return Module{
		ID: "flint.dashboard-widgets", Requires: []string{"flint.dashboard"},
		Validate: func() error { return validateWidgets(items) },
		Share: func(r *web.Request, state *PanelState) error {
			if state.Destination != panelweb.HomeDestination {
				return nil
			}
			links := map[string]string{}
			for _, link := range state.Navigation {
				if link.URL != "" {
					links[link.ID] = link.URL
				}
			}
			data := make([]loadedWidget, 0, len(items))
			for _, item := range items {
				if item.Destination != "" && links[item.Destination] == "" {
					continue
				}
				if item.Authorize != nil && item.Authorize(r) != nil {
					continue
				}
				if widget, ok := loadWidget(r, item, links); ok {
					data = append(data, widget)
				}
			}
			state.Props["dashboardWidgets"] = data
			return nil
		},
	}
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
	for _, entry := range values.Items {
		if link, allow := widgetDestination(r, entry, links); allow {
			widget.Items = append(widget.Items, widgetLink{WidgetItem: entry, URL: link})
		}
	}
	if widget.Value == "" && len(widget.Items) == 0 {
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
	default:
		return errors.New("flint: unknown dashboard widget kind")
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
