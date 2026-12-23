// Package dashboard declares widgets for flint.DashboardWidgets.
// Declarations are reusable values. Data loaders run on the authorized
// dashboard request and must restrict their own data to the viewer.
package dashboard

import (
	"errors"
	"maps"
	"strconv"

	"go.laravel.com/auth"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/identifier"
	"github.com/assurrussa/flint/internal/panelbridge"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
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
)

type (
	// WidgetKind selects a built-in or custom widget renderer in both clients.
	WidgetKind = panelweb.WidgetKind
	// Widget describes a home-page widget. Span is its width in a twelve-column grid.
	Widget = panelweb.DashboardWidget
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
)

// MetricSpec declares a single display value.
type MetricSpec struct{ declaration }

// ActionsSpec declares a group of links to authorized panel pages.
type ActionsSpec struct{ declaration }

// RowsSpec declares a widget populated with labeled rows.
type RowsSpec struct{ declaration }

// CustomSpec declares a custom client-rendered dashboard widget with typed data T.
type CustomSpec[T any] struct{ declaration }

type declaration struct {
	widget   Widget
	resource string
	invalid  bool
}

func declare(key, title string, kind WidgetKind, span int) declaration {
	return declaration{widget: Widget{Key: key, Title: title, Kind: kind, Span: span}}
}

// Metric starts a display value or a resource count.
func Metric(key, title string) MetricSpec {
	return MetricSpec{declare(key, title, MetricWidget, 3)}
}

// Actions starts a group of shortcuts.
func Actions(key, title string) ActionsSpec {
	return ActionsSpec{declare(key, title, ActionsWidget, 6)}
}

// Chart displays numeric points in their supplied order.
func Chart(key, title string) RowsSpec {
	return RowsSpec{declare(key, title, ChartWidget, 6)}
}

// Distribution compares labeled numeric values.
func Distribution(key, title string) RowsSpec {
	return RowsSpec{declare(key, title, DistributionWidget, 6)}
}

// List displays labeled rows with optional links and details.
func List(key, title string) RowsSpec {
	return RowsSpec{declare(key, title, ListWidget, 12)}
}

// Activity displays events in their supplied order.
func Activity(key, title string) RowsSpec {
	return RowsSpec{declare(key, title, ActivityWidget, 12)}
}

// Monitor displays status details or numeric readings.
func Monitor(key, title string) RowsSpec {
	return RowsSpec{declare(key, title, MonitorWidget, 6)}
}

// Custom starts a custom widget rendered by componentID from the client slot registry.
func Custom[T any](key, title, componentID string) CustomSpec[T] {
	d := declare(key, title, CustomWidget, 6)
	d.widget.Component = componentID
	if componentID == "" {
		d.invalid = true
	}
	return CustomSpec[T]{declaration: d}
}

func (d *declaration) permission(key string) {
	d.invalid = d.invalid || d.widget.Permission != "" || key == ""
	d.widget.Permission = key
}

func (d *declaration) feature(name string) {
	d.invalid = d.invalid || d.widget.Feature != "" || name == ""
	d.widget.Feature = name
}

func (d *declaration) forResource(key string) {
	d.invalid = d.invalid || d.resource != "" || !identifier.Resource.MatchString(key)
	d.resource = key
	d.widget.Destination = panelweb.ResourceIDPrefix + key
}

func (d *declaration) authorize(check func(*web.Request) error) {
	d.invalid = d.invalid || d.widget.Authorize != nil || check == nil
	d.widget.Authorize = check
}

func (d declaration) build(load func(*web.Request) (WidgetData, error)) Widget {
	d.widget.Titles = maps.Clone(d.widget.Titles)
	if empty := d.widget.EmptyState; empty != nil {
		d.widget.EmptyState = &WidgetEmptyState{Text: empty.Text, Translations: maps.Clone(empty.Translations)}
	}
	// Leave Load unset on invalid input so the usual module validation rejects
	// the declaration at startup, before any request or host callback.
	if !d.invalid {
		d.widget.Load = load
	}
	return d.widget
}

// Span overrides the default width in a twelve-column grid.
func (s MetricSpec) Span(n int) MetricSpec {
	s.widget.Span = n
	return s
}

// Tooltip sets plain text help for this widget's heading.
func (s MetricSpec) Tooltip(text string) MetricSpec {
	s.widget.Tooltip = text
	return s
}

// Titles supplies translations of the default title.
func (s MetricSpec) Titles(titles map[string]string) MetricSpec {
	s.widget.Titles = maps.Clone(titles)
	return s
}

// ForResource requires a visible resource destination and selects the resource for Count.
func (s MetricSpec) ForResource(key string) MetricSpec {
	s.forResource(key)
	return s
}

// Permission restricts the metric using a registered RBAC grant on the request RCU decision.
func (s MetricSpec) Permission(key string) MetricSpec {
	s.permission(key)
	return s
}

// Feature hides the metric when the named go.laravel.com/feature flag is inactive.
func (s MetricSpec) Feature(name string) MetricSpec {
	s.feature(name)
	return s
}

// Authorize restricts the metric before its loader runs.
func (s MetricSpec) Authorize(check func(*web.Request) error) MetricSpec {
	s.authorize(check)
	return s
}

// Count counts the viewer's active records in the resource selected by ForResource.
func (s MetricSpec) Count() Widget {
	key := s.resource
	if key == "" {
		return s.build(nil)
	}
	return s.Value(func(r *web.Request) (string, error) {
		binding := panelbridge.Current()
		if binding == nil || binding.CountResource == nil {
			return "", resource.ErrForbidden
		}
		total, err := binding.CountResource(r, key)
		// Hide the count widget when direct counting is unauthenticated.
		if errors.Is(err, auth.ErrUnauthenticated) {
			return "", resource.ErrForbidden
		}
		if err != nil {
			return "", err
		}
		return strconv.Itoa(total), nil
	})
}

// Value loads host-formatted text. The host must scope the query to the viewer.
func (s MetricSpec) Value(load func(*web.Request) (string, error)) Widget {
	if load == nil {
		return s.build(nil)
	}
	return s.build(func(r *web.Request) (WidgetData, error) {
		value, err := load(r)
		return WidgetData{Value: value}, err
	})
}

// MetricValue loads a formatted value together with an optional trend delta badge.
func (s MetricSpec) MetricValue(load func(*web.Request) (string, *WidgetDelta, error)) Widget {
	if load == nil {
		return s.build(nil)
	}
	return s.build(func(r *web.Request) (WidgetData, error) {
		value, delta, err := load(r)
		return WidgetData{Value: value, Delta: delta}, err
	})
}

// Span overrides the default width in a twelve-column grid.
func (s RowsSpec) Span(n int) RowsSpec {
	s.widget.Span = n
	return s
}

// Tooltip sets plain text help for this widget's heading.
func (s RowsSpec) Tooltip(text string) RowsSpec {
	s.widget.Tooltip = text
	return s
}

// Titles supplies translations of the default title.
func (s RowsSpec) Titles(titles map[string]string) RowsSpec {
	s.widget.Titles = maps.Clone(titles)
	return s
}

// EmptyState supplies plain text for a successful load with no visible rows.
// Pass nil for translations to use the same text in every language.
func (s RowsSpec) EmptyState(text string, translations map[string]string) RowsSpec {
	s.widget.EmptyState = &WidgetEmptyState{Text: text, Translations: maps.Clone(translations)}
	return s
}

// ForResource requires the resource to be visible in navigation.
func (s RowsSpec) ForResource(key string) RowsSpec {
	s.forResource(key)
	return s
}

// Permission restricts the widget using a registered RBAC grant on the request RCU decision.
func (s RowsSpec) Permission(key string) RowsSpec {
	s.permission(key)
	return s
}

// Feature hides the widget when the named go.laravel.com/feature flag is inactive.
func (s RowsSpec) Feature(name string) RowsSpec {
	s.feature(name)
	return s
}

// Authorize restricts the widget before its loader runs.
func (s RowsSpec) Authorize(check func(*web.Request) error) RowsSpec {
	s.authorize(check)
	return s
}

// Rows loads items scoped by the host to the current viewer.
func (s RowsSpec) Rows(load func(*web.Request) ([]WidgetItem, error)) Widget {
	if load == nil {
		return s.build(nil)
	}
	return s.build(func(r *web.Request) (WidgetData, error) {
		items, err := load(r)
		return WidgetData{Items: cloneItems(items)}, err
	})
}

// Series loads multi-series chart datasets rendered by Flint's SVG Chart component.
func (s RowsSpec) Series(load func(*web.Request) (WidgetChart, error)) Widget {
	if load == nil {
		return s.build(nil)
	}
	return s.build(func(r *web.Request) (WidgetData, error) {
		chart, err := load(r)
		if err != nil {
			return WidgetData{}, err
		}
		return WidgetData{Chart: &chart}, nil
	})
}

// Span overrides the default width in a twelve-column grid.
func (s CustomSpec[T]) Span(n int) CustomSpec[T] {
	s.widget.Span = n
	return s
}

// Tooltip sets plain text help for this widget's heading.
func (s CustomSpec[T]) Tooltip(text string) CustomSpec[T] {
	s.widget.Tooltip = text
	return s
}

// Titles supplies translations of the default title.
func (s CustomSpec[T]) Titles(titles map[string]string) CustomSpec[T] {
	s.widget.Titles = maps.Clone(titles)
	return s
}

// EmptyState supplies plain text when the custom widget returns nil/empty state.
func (s CustomSpec[T]) EmptyState(text string, translations map[string]string) CustomSpec[T] {
	s.widget.EmptyState = &WidgetEmptyState{Text: text, Translations: maps.Clone(translations)}
	return s
}

// ForResource requires the resource to be visible in navigation.
func (s CustomSpec[T]) ForResource(key string) CustomSpec[T] {
	s.forResource(key)
	return s
}

// Permission restricts the custom widget using a registered RBAC grant on the request RCU decision.
func (s CustomSpec[T]) Permission(key string) CustomSpec[T] {
	s.permission(key)
	return s
}

// Feature hides the custom widget when the named go.laravel.com/feature flag is inactive.
func (s CustomSpec[T]) Feature(name string) CustomSpec[T] {
	s.feature(name)
	return s
}

// Authorize restricts the custom widget before its loader runs.
func (s CustomSpec[T]) Authorize(check func(*web.Request) error) CustomSpec[T] {
	s.authorize(check)
	return s
}

// Load attaches a typed data loader for this custom widget.
func (s CustomSpec[T]) Load(load func(*web.Request) (T, error)) Widget {
	if load == nil {
		return s.build(nil)
	}
	return s.build(func(r *web.Request) (WidgetData, error) {
		data, err := load(r)
		return WidgetData{Data: data}, err
	})
}
