package e2etest_test

import (
	"testing"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/dashboard"
	"github.com/assurrussa/flint/internal/clientbundle"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func TestFieldDisplayAndIndexComponentOptions(t *testing.T) {
	t.Parallel()

	field := fields.Text("status", "Status",
		fields.DisplayComponent("app.field.status-detail"),
		fields.IndexComponent("app.field.status-pill"),
	)
	if field.DisplayComponent != "app.field.status-detail" {
		t.Fatalf("DisplayComponent = %q, want app.field.status-detail", field.DisplayComponent)
	}
	if field.IndexComponent != "app.field.status-pill" {
		t.Fatalf("IndexComponent = %q, want app.field.status-pill", field.IndexComponent)
	}

	bundle := clientbundle.Bundle{
		Manifest: clientbundle.Manifest{
			Components: []string{"app.field.status-detail"},
		},
	}
	desc := resource.Descriptor{
		Key:    "orders",
		Fields: []resource.Field{field},
	}
	if err := bundle.CheckComponents(desc); err == nil {
		t.Fatal("expected CheckComponents to fail when indexComponent is missing from manifest")
	}

	bundle.Components = append(bundle.Components, "app.field.status-pill")
	if err := bundle.CheckComponents(desc); err != nil {
		t.Fatalf("expected CheckComponents to succeed when both display and index components exist: %v", err)
	}
}

func TestDashboardChartAndMetricDeltaBuilders(t *testing.T) {
	t.Parallel()

	metricWidget := dashboard.Metric("revenue", "Revenue").MetricValue(func(_ *web.Request) (string, *dashboard.WidgetDelta, error) {
		return "$48,200", &dashboard.WidgetDelta{Text: "+12.4%", Tone: "success"}, nil
	})
	if metricWidget.Kind != dashboard.MetricWidget {
		t.Fatalf("Kind = %q, want %q", metricWidget.Kind, dashboard.MetricWidget)
	}

	chartWidget := dashboard.Chart("orders_chart", "Orders").Series(func(_ *web.Request) (dashboard.WidgetChart, error) {
		return dashboard.WidgetChart{
			Type: "area",
			Series: []dashboard.ChartSeries{{
				Key:   "orders",
				Label: "Orders",
				Tone:  "accent",
				Points: []dashboard.ChartPoint{
					{Label: "Mon", Value: 10},
					{Label: "Tue", Value: 24},
				},
			}},
		}, nil
	})
	if chartWidget.Kind != dashboard.ChartWidget {
		t.Fatalf("Kind = %q, want %q", chartWidget.Kind, dashboard.ChartWidget)
	}
}
