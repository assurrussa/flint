package e2etest_test

import (
	"context"
	"errors"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/dashboard"
	"github.com/assurrussa/flint/resource"
)

func TestDashboardWidgetProviders(t *testing.T) {
	t.Parallel()
	calls := 0
	metric := dashboard.Widget{
		Key: "count", Title: "Count", Kind: dashboard.MetricWidget, Span: 3,
		Load: func(*web.Request) (dashboard.WidgetData, error) {
			calls++
			return dashboard.WidgetData{Value: "23"}, nil
		},
	}
	unexpected := func(*web.Request) (string, error) {
		t.Error("loaded a restricted widget")
		return "", nil
	}
	widgets := flint.DashboardWidgets(
		metric,
		dashboard.Metric("hidden", "Hidden").Span(3).
			Authorize(func(*web.Request) error { return resource.ErrForbidden }).Value(unexpected),
		dashboard.Metric("removed", "Removed").Span(3).ForResource("uninstalled").Value(unexpected),
		dashboard.Metric("forbidden", "Forbidden").Span(3).
			Value(func(*web.Request) (string, error) { return "private", resource.ErrForbidden }),
		dashboard.Metric("disconnected", "Disconnected").Span(3).
			Value(func(*web.Request) (string, error) { return "incomplete", errors.New("failed provider") }),
		dashboard.Actions("links", "Links").Span(6).Items(
			dashboard.Link("host.private", "Private"),
			dashboard.Link("host.report", "Report"),
			dashboard.Link("host.report.details", "Hidden details"),
		),
	)
	denied, reports := protectedNavigation()
	panel := flint.New(panelConfig(), flint.Dashboard(), denied, reports, widgets)
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{panel}})
	client.Get("/admin/report/details").AssertOK().AssertPropMissing("dashboardWidgets")
	if calls != 0 {
		t.Fatal("dashboard widget loaded outside the home page")
	}
	client.Get("/admin").AssertOK().AssertInertia("Flint/Dashboard").
		AssertProp("dashboardWidgets.0.value", "23").
		AssertProp("dashboardWidgets.1.key", "disconnected").
		AssertProp("dashboardWidgets.1.failed", true).
		AssertPropMissing("dashboardWidgets.1.value").
		AssertProp("dashboardWidgets.2.items.0.url", "/admin/report").
		AssertPropMissing("dashboardWidgets.2.items.1").
		AssertPropMissing("dashboardWidgets.3").
		AssertDontSee("failed provider")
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

func TestDashboardWidgetEmptyStates(t *testing.T) {
	t.Parallel()
	empty := func(*web.Request) ([]dashboard.WidgetItem, error) { return nil, nil }
	unexpected := func(*web.Request) ([]dashboard.WidgetItem, error) {
		t.Error("loaded a restricted row widget")
		return nil, nil
	}
	feed := dashboard.Activity("feed", "Feed").Span(6).
		EmptyState("No changes", map[string]string{"ru": "Нет изменений"}).Rows(empty)
	widgets := flint.DashboardWidgets(
		feed,
		dashboard.List("filtered", "Filtered").Span(6).EmptyState("Nothing to show", nil).
			Rows(func(*web.Request) ([]dashboard.WidgetItem, error) {
				return []dashboard.WidgetItem{dashboard.Link("host.private", "Secret link")}, nil
			}),
		dashboard.Chart("chart", "Chart").Span(6).EmptyState("No points", nil).
			Rows(func(*web.Request) ([]dashboard.WidgetItem, error) {
				return []dashboard.WidgetItem{{Label: "June", Value: 0}}, nil
			}),
		dashboard.Monitor("status", "Status").Span(6).EmptyState("No readings", nil).
			Rows(func(*web.Request) ([]dashboard.WidgetItem, error) {
				return []dashboard.WidgetItem{{Label: "Partial"}}, errors.New("private failure")
			}),
		dashboard.Distribution("default", "Default").Span(3).Rows(empty),
		dashboard.Widget{
			Key: "reading", Title: "Reading", Kind: dashboard.MonitorWidget, Span: 3,
			EmptyState: &dashboard.WidgetEmptyState{Text: "No value"},
			Load: func(*web.Request) (dashboard.WidgetData, error) {
				return dashboard.WidgetData{Value: "0"}, nil
			},
		},
		dashboard.List("forbidden", "Forbidden").Span(6).EmptyState("Restricted text", nil).
			Rows(func(*web.Request) ([]dashboard.WidgetItem, error) { return nil, resource.ErrForbidden }),
		dashboard.List("denied", "Denied").Span(6).EmptyState("Restricted text", nil).
			Authorize(func(*web.Request) error { return resource.ErrForbidden }).Rows(unexpected),
		dashboard.List("absent", "Absent").Span(6).EmptyState("Restricted text", nil).
			ForResource("uninstalled").Rows(unexpected),
	)
	feed.EmptyState.Text = "changed"
	feed.EmptyState.Translations["ru"] = "changed"
	panel := flint.New(panelConfig(), flint.Dashboard(), widgets)
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{panel}})
	client.Get("/admin").AssertOK().AssertInertia("Flint/Dashboard").
		AssertProp("dashboardWidgets.0.emptyState.text", "No changes").
		AssertProp("dashboardWidgets.0.emptyState.translations.ru", "Нет изменений").
		AssertProp("dashboardWidgets.1.emptyState.text", "Nothing to show").
		AssertPropMissing("dashboardWidgets.1.emptyState.translations").
		AssertPropMissing("dashboardWidgets.1.items").
		AssertProp("dashboardWidgets.2.items.0.value", 0).
		AssertPropMissing("dashboardWidgets.2.emptyState").
		AssertProp("dashboardWidgets.3.failed", true).
		AssertPropMissing("dashboardWidgets.3.items").
		AssertPropMissing("dashboardWidgets.3.emptyState").
		AssertProp("dashboardWidgets.4.key", "default").
		AssertPropMissing("dashboardWidgets.4.emptyState").
		AssertProp("dashboardWidgets.5.value", "0").
		AssertPropMissing("dashboardWidgets.5.emptyState").
		AssertPropMissing("dashboardWidgets.6").
		AssertDontSee("Restricted text").AssertDontSee("Secret link").AssertDontSee("private failure")
}

func TestDashboardWidgetKeysSurviveJSONAndWorkspace(t *testing.T) {
	t.Parallel()
	legacy := dashboard.Widget{
		Kind: dashboard.MetricWidget, Title: "Previous", Span: 3,
		Load: func(*web.Request) (dashboard.WidgetData, error) { return dashboard.WidgetData{Value: "1"}, nil },
	}
	// Invalid UTF-8 becomes the replacement character in JSON. A literal
	// replacement character is valid and must keep its own slot in the layout.
	current := dashboard.Metric("orders\uFFFD", "Current").Span(3).ForResource("orders").Count()
	for _, key := range []string{"orders\xff", "orders\n", current.Key} {
		legacy.Key = key
		if err := flint.DashboardWidgets(legacy, current).Validate(); err == nil {
			t.Errorf("accepted ambiguous or unsavable key %q", key)
		}
	}
	legacy.Key = "orders"
	if err := flint.DashboardWidgets(legacy, current).Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestDashboardHidesCountWhenListPolicyDenies(t *testing.T) {
	t.Parallel()
	// A denied list policy hides the count metric and resource shortcut without failing the dashboard.
	opts := reviewResourceOptions()
	opts.Authorize = func(context.Context, resource.Operation, *scopeReviewRow) error {
		return resource.ErrForbidden
	}
	tasks := flint.Model(withOptions(reviewResourceDefinition("tasks"), opts))
	widgets := flint.DashboardWidgets(
		dashboard.Metric("total", "Total").Span(3).ForResource("tasks").Count(),
		dashboard.Actions("browse", "Browse").Span(6).Items(
			dashboard.Link(flint.ResourceDestination("tasks"), "All tasks"),
			dashboard.Link(flint.HomeDestination, "Home"),
		),
	)
	panel := flint.New(panelConfig(), flint.Dashboard(), flint.CRUD(tasks), widgets)
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{panel}})
	client.Get("/admin").AssertOK().AssertInertia("Flint/Dashboard").
		AssertProp("dashboardWidgets.0.key", "browse").
		AssertProp("dashboardWidgets.0.items.0.url", "/admin").
		AssertPropMissing("dashboardWidgets.0.items.1").
		AssertPropMissing("dashboardWidgets.1")
}

func TestDashboardUsesViewerScopeAndCreatePolicy(t *testing.T) {
	t.Parallel()
	cfg := flint.Config{
		BasePath: "/office",
		ResolvePrincipal: func(r *web.Request) (flint.Principal, bool, error) {
			return flint.Principal{Namespace: "staff", Subject: r.Header.Get("X-Team")}, true, nil
		},
		Authorize: func(context.Context, flint.Principal) error { return nil },
	}
	options := modelOptions[scopeReviewRow]{
		Scope: func(ctx context.Context, q *model.Builder[scopeReviewRow]) *model.Builder[scopeReviewRow] {
			actor, _ := flint.PrincipalFrom(ctx)
			return q.WhereEq("target_team", actor.Subject)
		},
		Authorize: func(ctx context.Context, op resource.Operation, _ *scopeReviewRow) error {
			actor, _ := flint.PrincipalFrom(ctx)
			if op == resource.List && actor.Subject != "C" || op == resource.Create && actor.Subject != "B" {
				return nil
			}
			return resource.ErrForbidden
		},
	}
	widgets := flint.DashboardWidgets(
		dashboard.Metric("total", "Total").Span(3).ForResource("tasks").Count(),
		dashboard.Actions("browse", "Browse").Span(6).Items(
			dashboard.Create("tasks", "New task"),
			dashboard.Link(flint.ResourceDestination("tasks"), "All tasks"),
		),
		dashboard.Actions("create", "Create").Span(6).Items(
			dashboard.Create("uninstalled", "Unavailable"),
			dashboard.Create("tasks", "New task"),
		),
	)
	tasks := flint.Model(withOptions(reviewResourceDefinition("tasks"), options))
	panel := flint.New(cfg, flint.Dashboard(), flint.CRUD(tasks), widgets)
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "widgets_"))
	for _, query := range []string{
		"CREATE TABLE scope_review_records (id INTEGER PRIMARY KEY, target_team TEXT, name TEXT)",
		"INSERT INTO scope_review_records VALUES (1, 'A', 'one'), (2, 'B', 'two'), (3, 'A', 'three')",
	} {
		if _, err := db.Exec(client.Context(), query); err != nil {
			t.Fatal(err)
		}
	}
	client.WithHeader("X-Team", "A").Get("/office").AssertOK().
		AssertProp("dashboardWidgets.0.value", "2").
		AssertProp("dashboardWidgets.0.metricUrl", "/office/tasks").
		AssertProp("dashboardWidgets.1.items.0.url", "/office/tasks/create").
		AssertProp("dashboardWidgets.1.items.1.url", "/office/tasks").
		AssertProp("dashboardWidgets.2.items.0.url", "/office/tasks/create").
		AssertPropMissing("dashboardWidgets.2.items.1")
	client.WithHeader("X-Team", "B").Get("/office").AssertOK().
		AssertProp("dashboardWidgets.0.value", "1").
		AssertProp("dashboardWidgets.1.items.0.url", "/office/tasks").
		AssertPropMissing("dashboardWidgets.1.items.1").
		AssertPropMissing("dashboardWidgets.2")
	// A create grant alone cannot expose a resource absent from navigation.
	client.WithHeader("X-Team", "C").Get("/office").AssertOK().AssertPropMissing("dashboardWidgets.0")
}
