package flint_test

import (
	"net/http"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/inertia"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

func TestPageNavigationFromOneRoute(t *testing.T) {
	cfg := panelConfig()
	cfg.BasePath = "/panel"
	const component = "Host/Report"
	handler := func(r *web.Request) *web.Response {
		return inertia.Render(component, inertia.Props{"back": flint.PanelBack(r)})
	}
	reports := flint.Module{ID: "host.reports", Routes: []flint.Route{
		(flint.Route{Method: http.MethodGet, Path: "/reports", Page: component, Handler: handler}).
			WithNavigation(flint.Navigation{ID: "host.reports", Title: "Reports"}),
		(flint.Route{Method: http.MethodGet, Path: "/reports/private", Page: component, Authorize: denyReport}).
			WithNavigation(flint.Navigation{ID: "host.reports.private", Title: "Private", Parent: "host.reports"}),
		(flint.Route{Method: http.MethodGet, Path: "/reports/private/{report}", Page: component, Handler: handler}).
			WithNavigation(flint.Navigation{
				ID: "host.reports.record", Title: "Report details", Parent: "host.reports.private", Hidden: true,
			}),
		(flint.Route{Method: http.MethodGet, Path: "/help", Page: "Host/Private"}).
			WithNavigation(flint.Navigation{ID: "host.help", Title: "Help"}),
	}}
	panel := flint.NewWithModules(cfg, flint.Breadcrumbs(), reports)
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{panel}})

	client.Get("/panel/help").AssertOK().AssertInertia("Host/Private").
		AssertProp("activeUrl", "/panel/help").AssertProp("breadcrumbs.0.url", "/panel")
	client.Get("/panel/reports").AssertOK().AssertInertia(component).
		AssertProp("activeUrl", "/panel/reports").AssertProp("back.url", "/panel")
	client.Get("/panel/reports/private").AssertStatus(http.StatusForbidden)
	page := client.Get("/panel/reports/private/47").AssertOK().AssertInertia(component).
		AssertProp("activeUrl", "/panel/reports").AssertProp("back.url", "/panel/reports").
		AssertProp("breadcrumbs.1.url", "/panel/reports").AssertProp("breadcrumbs.2.title", "Report details")
	for _, item := range page.Prop[[]flint.NavigationItem]("navigation") {
		if item.ID == "host.reports.private" || item.ID == "host.reports.record" {
			t.Fatalf("unauthorized or hidden page in menu: %+v", item)
		}
	}
}

func denyReport(*web.Request) error { return resource.ErrForbidden }

func TestPageNavigationRejectsAmbiguity(t *testing.T) {
	const id = "host.report"
	for _, tc := range []struct {
		name  string
		route flint.Route
		item  flint.Navigation
		want  string
	}{
		{
			"mutation",
			flint.Route{Method: http.MethodPost, Path: "/reports", Handler: testRoute},
			flint.Navigation{ID: id, Title: "Reports"},
			"requires a GET",
		},
		{
			"second path",
			flint.Route{Method: http.MethodGet, Path: "/reports", Handler: testRoute},
			flint.Navigation{ID: id, Title: "Reports", Path: "/other"},
			"no separate destination, path",
		},
		{
			"visible dynamic",
			flint.Route{Method: http.MethodGet, Path: "/reports/{report}", Handler: testRoute},
			flint.Navigation{ID: id, Title: "Reports"},
			"must be hidden",
		},
		{
			"self parent",
			flint.Route{Method: http.MethodGet, Path: "/reports", Handler: testRoute},
			flint.Navigation{ID: id, Title: "Reports", Parent: id},
			"circular parent",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mod := flint.Module{ID: id, Routes: []flint.Route{tc.route.WithNavigation(tc.item)}}
			assertStartupError(t, flint.NewWithModules(panelConfig(), mod), tc.want)
		})
	}
}
