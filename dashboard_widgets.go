package flint

import (
	"github.com/assurrussa/flint/internal/modules/dashboard"
	"github.com/assurrussa/flint/internal/panelweb"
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

// DashboardWidgets extends Dashboard without replacing the default resource list.
// Any module can also contribute widgets via [Module].Widgets; all widgets are
// aggregated in module order. Role previews do not call host-supplied providers.
func DashboardWidgets(widgets ...DashboardWidget) Module {
	return dashboard.Widgets(widgets...)
}
