package flint_test

import (
	"errors"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

func TestDashboardWidgetProviders(t *testing.T) {
	calls := 0
	metric := flint.DashboardWidget{
		Key: "count", Title: "Count", Kind: flint.MetricWidget, Span: 3,
		Load: func(*web.Request) (flint.WidgetData, error) { calls++; return flint.WidgetData{Value: "23"}, nil },
	}
	forbidden := metric
	forbidden.Key = "hidden"
	forbidden.Authorize = func(*web.Request) error { return resource.ErrForbidden }
	inaccessible := metric
	inaccessible.Key = "removed"
	inaccessible.Destination = "uninstalled"
	failing := metric
	failing.Key = "disconnected"
	failing.Load = func(*web.Request) (flint.WidgetData, error) {
		return flint.WidgetData{Value: "incomplete"}, errors.New("failed provider")
	}
	widgets := flint.DashboardWidgets(metric, forbidden, inaccessible, failing)
	denied, reports := protectedNavigation()
	panel := flint.NewWithModules(panelConfig(), flint.Dashboard(), denied, reports, widgets)
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{panel}})
	client.Get("/admin/report/details").AssertOK().AssertPropMissing("dashboardWidgets")
	if calls != 0 {
		t.Fatal("dashboard widget loaded outside the home page")
	}
	client.Get("/admin").AssertOK().AssertInertia("Flint/Dashboard").
		AssertProp("dashboardWidgets.0.value", "23").
		AssertProp("dashboardWidgets.1.failed", true).
		AssertPropMissing("dashboardWidgets.1.value").
		AssertPropMissing("dashboardWidgets.2")
	if calls != 1 {
		t.Fatalf("got %d metric loads, want one authorized widget", calls)
	}
	if flint.DashboardWidgets(metric, metric).Validate() == nil {
		t.Fatal("duplicate widget keys accepted")
	}
	if flint.RecordNavigation(flint.RecordNavigationOptions{BadgeInterval: time.Second}).Validate() == nil {
		t.Fatal("accepted over-frequent automatic refresh")
	}
}
