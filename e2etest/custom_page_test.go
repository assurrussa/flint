package e2etest_test

import (
	"net/http"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	flintaccess "github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/resource"
)

func TestCustomPageWithoutCRUD(t *testing.T) {
	t.Parallel()
	cfg := panelConfig()
	cfg.BasePath = "/office"
	localize := flint.Module{ID: "host.locale", Share: func(_ *web.Request, state *flint.PanelState) error {
		state.Locale = "ru"
		return nil
	}}
	index := flint.Page(flint.PageOptions{
		ID: "reports", Path: "/reports", Component: "Host/Report", Title: "Reports", Titles: map[string]string{"ru": "Отчёты"},
	})
	detail := flint.Page(flint.PageOptions{
		ID: "reports.show", Path: "/reports/{id}", Component: "Host/Private", Title: "Report", Parent: index.ID, Hidden: true,
		Load: func(r *web.Request) (any, error) {
			switch r.PathValue("id") {
			case "42":
				return []string{flint.PanelURL(r, "/metrics"), "42"}, nil
			case "denied":
				return nil, resource.ErrForbidden
			default:
				return nil, resource.ErrNotFound
			}
		},
	})
	panel := flint.New(cfg, flint.Sidebar(), flint.Breadcrumbs(), localize, index, detail)
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{panel}})
	client.Get("/office/reports").AssertOK().AssertInertia("Host/Report").
		AssertProp("page.title", "Отчёты").AssertProp("page.back.url", "/office").AssertProp("data", nil).
		AssertProp("navigation.1.id", index.ID).AssertPropMissing("navigation.2").AssertPropMissing("resource")
	client.Get("/office/reports/42").AssertOK().AssertInertia("Host/Private").
		AssertProp("page.back.url", "/office/reports").AssertProp("page.title", "Report").
		AssertProp("data.0", "/office/metrics").AssertProp("data.1", "42").
		AssertProp("activeUrl", "/office/reports").AssertProp("breadcrumbs.2.id", detail.ID)
	client.Get("/office/reports/404").AssertStatus(http.StatusNotFound)
	client.Get("/office/reports/denied").AssertStatus(http.StatusForbidden)
	client.Get("/admin/reports").AssertStatus(http.StatusNotFound)
}

func TestCustomPageAPIAccess(t *testing.T) {
	t.Parallel()
	var allowed, canApprove bool
	var loads, calls int
	handler := func(r *web.Request) *web.Response {
		calls++
		return web.JSON(map[string]string{"id": r.PathValue("id")})
	}
	route := flint.Route{Method: http.MethodGet, Path: "/metrics", Handler: handler}
	options := flint.PageOptions{
		ID: "reviews", Path: "/reviews", Component: "Host/Report", Title: "Reviews",
		Authorize: func(*web.Request) error {
			if allowed {
				return nil
			}
			return resource.ErrForbidden
		},
		Load: func(*web.Request) (any, error) {
			loads++
			return map[string]string{"navigation": "page only"}, nil
		},
		API: []flint.Route{route, {
			Method: http.MethodPost, Path: "/reviews/{id}/approve", Handler: handler,
			Authorize: func(*web.Request) error {
				if canApprove {
					return nil
				}
				return resource.ErrForbidden
			},
		}},
	}
	cfg := panelConfig()
	cfg.BasePath = "/panel"
	panel := flint.New(cfg, flint.Page(options))
	options.API[0].Handler = nil
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{panel}})
	const approve = "/panel/reviews/47/approve"
	client.Get("/panel").AssertOK().AssertInertia("Flint/Root").AssertPropMissing("navigation.1")
	client.Get("/panel/reviews").AssertStatus(http.StatusForbidden)
	client.GetJSON("/panel/metrics").AssertStatus(http.StatusForbidden)
	client.PostJSON(approve, struct{}{}).AssertStatus(http.StatusForbidden)
	allowed = true
	client.Get("/panel/reviews").AssertOK().AssertInertia("Host/Report").
		AssertProp("data.navigation", "page only").AssertProp("navigation.1.id", options.ID)
	client.GetJSON("/panel/metrics").AssertOK()
	client.PostJSON(approve, struct{}{}).AssertStatus(http.StatusForbidden)
	canApprove = true
	client.PostJSON(approve, struct{}{}).AssertOK().AssertJSONPath("id", "47")
	allowed = false
	client.PostJSON(approve, struct{}{}).AssertStatus(http.StatusForbidden)
	if loads != 1 || calls != 2 {
		t.Fatalf("load called %d times, API called %d times", loads, calls)
	}
}

func TestCustomPageAPISkipsDocumentHooks(t *testing.T) {
	t.Parallel()
	const path = "/reviews/metrics"
	var shares int
	header := flint.Module{ID: "host.header", Share: func(_ *web.Request, _ *flint.PanelState) error {
		shares++
		return resource.ErrForbidden
	}}
	page := flint.Page(flint.PageOptions{
		ID: "reviews", Path: "/reviews", Title: "Reviews", Component: "Host/Report",
		API: []flint.Route{{Method: http.MethodGet, Path: path, Handler: func(r *web.Request) *web.Response {
			return web.JSON([]string{flint.PanelURL(r, path)})
		}}},
	})
	panel := flint.New(panelConfig(), header, page)
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{panel}})
	client.GetJSON("/admin"+path).AssertOK().AssertJSONPath("0", "/admin"+path)
	if shares != 0 {
		t.Fatalf("API requests must not prepare the document, got %d share calls", shares)
	}
}

func TestCustomPagePermissions(t *testing.T) {
	t.Parallel()
	const read = "reviews.read"
	const write = "reviews.write"
	reader := flint.Principal{Namespace: "staff", Subject: "reader"}
	writer := flint.Principal{Namespace: "staff", Subject: "writer"}
	editor := flint.Principal{Namespace: "staff", Subject: "editor"}
	cfg := panelConfig()
	cfg.ResolvePrincipal = func(r *web.Request) (flint.Principal, bool, error) {
		return flint.Principal{Namespace: "staff", Subject: r.Header.Get("X-Viewer")}, true, nil
	}
	access := flintaccess.Module(flintaccess.Config{Headless: true, Source: &accessFixtureSource{snapshot: flintaccess.Snapshot{
		Generation: 1, Members: []flint.Principal{reader, writer, editor},
		Roles: []flintaccess.Role{
			{ID: "reader", Name: "Reader", Permissions: []string{read}},
			{ID: "writer", Name: "Writer", Permissions: []string{write}},
		},
		Assignments: []flintaccess.Assignment{
			{Principal: reader, RoleID: "reader"},
			{Principal: writer, RoleID: "writer"},
			{Principal: editor, RoleID: "reader"},
			{Principal: editor, RoleID: "writer"},
		},
	}}})
	mod := flint.Page(flint.PageOptions{
		ID: "reviews", Title: "Reviews", Path: "/reviews", Component: "Host/Report", Permission: read,
		API: []flint.Route{{Method: http.MethodPost, Path: "/approve", Permission: write, Handler: testRoute}},
	})
	panel := flint.New(cfg, access, mod)
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "flint_"))
	if err := panel.Access().Start(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)
	for _, account := range []flint.Principal{reader, writer} {
		client.WithHeader("X-Viewer", account.Subject).PostJSON("/admin/approve", struct{}{}).AssertStatus(http.StatusForbidden)
	}
	client.WithHeader("X-Viewer", editor.Subject).PostJSON("/admin/approve", struct{}{}).AssertOK()
}

func TestCustomPageValidation(t *testing.T) {
	t.Parallel()
	options := flint.PageOptions{ID: "host.report", Path: "/report", Title: "Report"}
	for _, component := range []string{"", "Flint/Guest"} {
		options.Component = component
		assertStartupError(t, flint.New(panelConfig(), flint.Page(options)), "invalid or reserved custom component")
	}
	options.Component = "Host/Missing"
	assertStartupError(t, flint.New(panelConfig(), flint.Page(options)), "requires page")
	options.Component = "Host/Report"
	options.API = []flint.Route{{Method: http.MethodGet, Path: "/also", Page: "Host/Report", Handler: testRoute}}
	assertStartupError(t, flint.New(panelConfig(), flint.Page(options)), "page API route")
}
