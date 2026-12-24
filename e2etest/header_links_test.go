package e2etest_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/dashboard"
	"github.com/assurrussa/flint/resource"
)

func TestHeaderLinksOnlyCountVisibleDestinations(t *testing.T) {
	t.Parallel()
	denied, reports := protectedNavigation()
	labels := map[string]string{"ru": "Отчёты"}
	calls := 0
	unexpected := func(*web.Request) (int, error) {
		t.Error("called a hidden counter")
		return 99, nil
	}
	module := flint.Module{ID: "host.shortcuts", HeaderLinks: []flint.HeaderLink{
		{ID: "private", Label: "Private shortcut", Destination: "host.private", Count: unexpected},
		{
			ID: "restricted", Label: "Restricted shortcut", Destination: "host.report", Count: unexpected,
			Authorize: func(*web.Request) error { return resource.ErrForbidden },
		},
		{
			ID: "secret", Label: "Secret shortcut", Destination: "host.report",
			Count: func(*web.Request) (int, error) { return 9999, resource.ErrNotFound },
		},
		{
			ID: "reports", Label: "Reports", Labels: labels, Icon: "document", Destination: "host.report",
			Authorize: func(r *web.Request) error {
				if r.Header.Get("X-Hide") != "" {
					return resource.ErrForbidden
				}
				return nil
			},
			Count: func(*web.Request) (int, error) { calls++; return 7, nil },
		},
	}}
	cfg := panelConfig()
	cfg.BasePath = "/office"
	panel := flint.New(cfg, module, denied, reports)
	labels["ru"] = "changed"
	module.HeaderLinks[3].Label = "changed"
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{panel}})
	client.Get("/office/report").AssertOK().
		AssertProp("headerLinks.0.id", "reports").
		AssertProp("headerLinks.0.url", "/office/report").
		AssertProp("headerLinks.0.label", "Reports").
		AssertProp("headerLinks.0.labels.ru", "Отчёты").
		AssertProp("headerLinks.0.icon", "document").
		AssertProp("headerLinks.0.count", 7).
		AssertPropMissing("headerLinks.1").
		AssertDontSee("Private shortcut").AssertDontSee("Secret shortcut").AssertDontSee("Restricted shortcut")
	version := client.WithHeader("X-Inertia", "true").Get("/office").
		AssertStatus(http.StatusConflict).Header.Get("X-Inertia-Version")
	before := calls
	client.WithHeader("X-Hide", "1").WithHeader("X-Inertia", "true").WithHeader("X-Inertia-Version", version).
		WithHeader("X-Inertia-Partial-Component", "Host/Report").WithHeader("X-Inertia-Partial-Data", "navigationBadges").
		Get("/office/report").AssertOK().AssertProp("headerLinks", []any{})
	if calls != before {
		t.Fatal("called the counter after permission was withdrawn")
	}
}

func TestFilteredHeaderAndDashboardLinks(t *testing.T) {
	t.Parallel()
	const team crud.Key[string] = "team"
	selection := flint.ResourceLink("tasks").Filters(team.Set("A & B"))
	const target = "/office/tasks?filter.team=A+%26+B"
	canList := true
	calls := 0
	options := reviewResourceOptions()
	options.Filters = []crud.Option[scopeReviewRow]{crud.WithFilters(crud.Exact[scopeReviewRow]("team"))}
	options.Authorize = func(_ context.Context, op resource.Operation, _ *scopeReviewRow) error {
		if op == resource.List && !canList {
			return resource.ErrForbidden
		}
		return nil
	}
	actions := dashboard.Actions("teams", "Teams").Span(4).Items(dashboard.Filtered(selection, "Team tasks"))
	shortcuts := flint.Module{
		ID: "host.shortcuts", Widgets: []dashboard.Widget{actions},
		HeaderLinks: []flint.HeaderLink{{
			ID: "tasks", Label: "Team tasks", Link: selection,
			Count: func(*web.Request) (int, error) { calls++; return 0, nil },
		}},
	}
	cfg := panelConfig()
	cfg.BasePath = "/office"
	tasks := flint.Model(withOptions(reviewResourceDefinition("tasks"), options))
	panel := flint.New(cfg, shortcuts, flint.Dashboard(), flint.CRUD(tasks))
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{panel}})
	client.Get("/office").AssertOK().
		AssertProp("headerLinks.0.url", target).
		AssertPropMissing("headerLinks.0.count").
		AssertProp("dashboardWidgets.0.items.0.url", target).
		AssertProp("dashboardWidgets.0.items.0.label", "Team tasks")
	canList = false
	client.Get("/office").AssertOK().AssertPropMissing("headerLinks.0").
		AssertPropMissing("dashboardWidgets.0").AssertDontSee("Team tasks").AssertDontSee("filter.team")
	if calls != 1 {
		t.Fatalf("counter ran %d times, want one authorized call", calls)
	}
}

func TestHeaderLinkValidation(t *testing.T) {
	t.Parallel()
	const missing crud.Key[string] = "missing"
	tasks := flint.CRUD(flint.Model(withOptions(reviewResourceDefinition("tasks"), reviewResourceOptions())))
	home := flint.HeaderLink{ID: "home", Label: "Home", Destination: flint.HomeDestination}
	for _, item := range []flint.HeaderLink{
		home,
		{ID: "not an id", Label: "Home", Destination: flint.HomeDestination},
		{ID: "blank", Label: " ", Destination: flint.HomeDestination},
		{ID: "missing", Label: "No target"},
		{ID: "unregistered", Label: "Missing", Destination: "host.unknown"},
		{ID: "two", Label: "Both", Destination: flint.HomeDestination, Link: flint.ResourceLink("tasks")},
		{ID: "empty", Label: "Both", Destination: flint.HomeDestination, Link: flint.ResourceLink("")},
		{ID: "unknown", Label: "Orders", Link: flint.ResourceLink("orders")},
		{ID: "invalid", Label: "Tasks", Link: flint.ResourceLink("tasks").Filters(missing.Set("x"))},
	} {
		module := flint.Module{ID: "host.shortcuts", HeaderLinks: []flint.HeaderLink{home, item}}
		assertStartupError(t, flint.New(panelConfig(), tasks, module), "header link")
	}
}

func TestHeaderLinkReportsCounterFailure(t *testing.T) {
	t.Parallel()
	module := flint.Module{ID: "host.shortcuts", HeaderLinks: []flint.HeaderLink{{
		ID: "jobs", Label: "Jobs", Destination: flint.HomeDestination,
		Count: func(*web.Request) (int, error) { return 42, errors.New("counter failed") },
	}}}
	panel := flint.New(panelConfig(), module)
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{panel}})
	client.Get("/admin").AssertStatus(http.StatusInternalServerError).AssertDontSee("counter failed")
}

func TestFilteredDashboardValidation(t *testing.T) {
	t.Parallel()
	tasks := flint.CRUD(flint.Model(withOptions(reviewResourceDefinition("tasks"), reviewResourceOptions())))
	broken := flint.ResourceLink("tasks").Filters(crud.Key[string]("missing").Set("private"))
	for _, link := range []flint.ResourceListLink{broken, flint.ResourceLink("unknown")} {
		widget := dashboard.Actions("group", "Team").Span(4).Items(dashboard.Filtered(link, "Tasks"))
		module := flint.Module{ID: "host.shortcuts", Widgets: []dashboard.Widget{widget}}
		assertStartupError(t, flint.New(panelConfig(), flint.Dashboard(), tasks, module), "dashboard widget")
	}
	module := flint.Module{ID: "host.shortcuts", Widgets: []dashboard.Widget{{
		Key: "dynamic", Title: "Team", Kind: dashboard.ActionsWidget, Span: 4,
		Load: func(*web.Request) (dashboard.WidgetData, error) {
			return dashboard.WidgetData{Items: []dashboard.WidgetItem{dashboard.Filtered(broken, "Private tasks")}}, nil
		},
	}}}
	panel := flint.New(panelConfig(), flint.Dashboard(), tasks, module)
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{panel}})
	client.Get("/admin").AssertOK().AssertProp("dashboardWidgets.0.failed", true).AssertDontSee("Private tasks")
}
