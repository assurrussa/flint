package flint_test

import (
	"context"
	"fmt"
	"io/fs"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/inertia"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/internal/flinttest"
	"github.com/assurrussa/flint/resource"
)

func TestMinimalPanelAndRootProvider(t *testing.T) {
	for _, root := range []string{"Flint/Root", "Host/Dashboard"} {
		t.Run(root, func(t *testing.T) {
			cfg := panelConfig()
			var modules []flint.Module
			if root != "Flint/Root" {
				modules = []flint.Module{{ID: "host.dashboard", RootPage: root, Pages: []string{root}}}
			}
			client := flinttest.New(t, flint.New(cfg, modules...))
			client.Get("/admin").AssertOK().AssertHeader("Cache-Control", "private, no-store").
				AssertInertia(root).AssertProp("appearance.mode", "system").AssertProp("appearance.project.palette", "flint")
			client.Get("/admin/settings/appearance").AssertStatus(http.StatusNotFound).AssertInertia("Flint/Error")
		})
	}
}

func TestModuleNavigationAndSlots(t *testing.T) {
	cfg := panelConfig()
	menu, report := protectedNavigation()
	first := flint.Module{
		ID: "host.first", Slots: []flint.Slot{{ID: "host.first", Position: flint.SlotHeader, Order: 10}},
		Share: func(_ *web.Request, state *flint.PanelState) error {
			state.SlotProps["host.first"] = inertia.Props{"label": "Host control"}
			state.SlotProps["host.disabled"] = inertia.Props{"label": "Disabled control"}
			return nil
		},
	}
	last := flint.Module{
		ID: "host.last", Requires: []string{"host.first"},
		Slots: []flint.Slot{{ID: "host.last", Position: flint.SlotHeader, Order: 10}},
	}
	modules := []flint.Module{last, report, first, menu, flint.Breadcrumbs(), flint.Search()}
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{flint.New(cfg, modules...)}})
	client.Get("/admin/private").AssertStatus(http.StatusForbidden).AssertInertia("Flint/Error").AssertProp("activeUrl", "")
	client.Get("/admin/report/details").AssertOK().AssertInertia("Host/Report").AssertProp("activeUrl", "/admin/report").
		AssertProp("breadcrumbs.1.url", "/admin/report").AssertProp("breadcrumbs.2.title", "Details")
	page := client.Get("/admin/report").AssertOK().AssertInertia("Host/Report")
	page.AssertProp("slots.header.0.id", "flint.search").AssertProp("slots.header.1.id", "host.first").
		AssertProp("slots.header.2.id", "host.last").AssertProp("activeUrl", "/admin/report")
	data := page.Prop[map[string]map[string]string]("slotProps")
	if len(data) != 1 || data["host.first"]["label"] != "Host control" {
		t.Fatalf("unexpected slot props: %+v", data)
	}
	crumbs := page.Prop[[]flint.NavigationItem]("breadcrumbs")
	if len(crumbs) != 2 || crumbs[0].Title != "Home" || crumbs[1].Title != "Report" || crumbs[1].URL != "" {
		t.Fatalf("unexpected breadcrumb trail: %+v", crumbs)
	}
	items := page.Prop[[]flint.NavigationItem]("searchItems")
	if len(items) != 2 || items[0].Title != "Home" || items[1].Title != "Report" || items[1].Parent != "" {
		t.Fatalf("unexpected visible search destinations: %+v", items)
	}
}

func protectedNavigation() (menu, report flint.Module) {
	denied := func(*web.Request) error { return resource.ErrForbidden }
	menu = flint.Module{
		ID: "host.private", Pages: []string{"Host/Private"},
		Routes: []flint.Route{{
			Method: http.MethodGet, Path: "/private", Page: "Host/Private",
			Destination: "host.private", Authorize: denied,
		}},
		Navigation: []flint.Navigation{{ID: "host.private", Path: "/private", Title: "Private", Parent: "flint.home"}},
	}
	report = flint.Module{
		ID: "host.report", Pages: []string{"Host/Report"},
		Routes: []flint.Route{
			{Method: http.MethodGet, Path: "/report", Page: "Host/Report", Destination: "host.report"},
			{Method: http.MethodGet, Path: "/report/details", Page: "Host/Report", Destination: "host.report.details"},
		},
		Navigation: []flint.Navigation{
			{ID: "host.report", Path: "/report", Title: "Report", Parent: "host.private"},
			{ID: "host.report.details", Title: "Details", Parent: "host.report", Hidden: true},
		},
	}

	return menu, report
}

func TestModuleValidation(t *testing.T) {
	tasks := flint.Model(flint.Resource[v1Category]{
		Key: "tasks", Title: "Tasks",
		Fields:    []flint.Field{{Key: "name", Label: "Name", Kind: resource.Text, Read: true}},
		Scope:     func(_ context.Context, builder *model.Builder[v1Category]) *model.Builder[v1Category] { return builder },
		Authorize: func(context.Context, resource.Operation, *v1Category) error { return nil },
	})
	firstTasks := flint.Module{ID: "host.first", Resources: []flint.Registration{tasks}}
	secondTasks := flint.Module{ID: "host.second", Resources: []flint.Registration{tasks}}
	cases := []struct {
		name    string
		modules []flint.Module
		want    string
	}{
		{name: "contributor without CRUD", modules: []flint.Module{firstTasks}, want: "flint.crud"},
		{name: "second CRUD provider", modules: []flint.Module{flint.CRUD(), flint.CRUD()}, want: "duplicate CRUD provider"},
		{
			name: "duplicate contributed key", modules: []flint.Module{firstTasks, flint.CRUD(), secondTasks},
			want: `duplicate resource "tasks"`,
		},
		{
			name: "duplicate direct key", modules: []flint.Module{flint.CRUD(tasks), firstTasks},
			want: `duplicate resource "tasks"`,
		},
		{name: "second root route", modules: []flint.Module{{ID: "host.root", Routes: []flint.Route{{
			Method: http.MethodGet, Path: "/", Handler: testRoute,
		}}}}, want: "reserved route"},
		{name: "optional path overlaps root", modules: []flint.Module{{ID: "host.root", Routes: []flint.Route{{
			Method: http.MethodGet, Path: "/{item?}", Handler: testRoute,
		}}}}, want: "invalid module routes"},
		{name: "second root provider", modules: []flint.Module{
			{ID: "host.first", RootPage: "Host/Private", Pages: []string{"Host/Private"}},
			{ID: "host.last", RootPage: "Host/Dashboard", Pages: []string{"Host/Dashboard"}},
		}, want: "multiple providers"},
		{
			name: "missing dependency", modules: []flint.Module{{ID: "host.nav", Requires: []string{"host.missing"}}},
			want: "required module",
		},
		{
			name: "missing component", modules: []flint.Module{{ID: "host.nav", Pages: []string{"Host/Missing"}}},
			want: "requires page",
		},
		{name: "parameter route conflict", modules: []flint.Module{{ID: "host.routes", Routes: []flint.Route{
			{Method: http.MethodGet, Path: "/items/{record}", Handler: testRoute},
			{Method: http.MethodGet, Path: "/items/{id}", Handler: testRoute},
		}}}, want: "invalid module routes"},
	}
	for _, scenario := range cases {
		t.Run(scenario.name, func(t *testing.T) {
			panel := flint.New(panelConfig(), scenario.modules...)
			assertStartupError(t, panel, scenario.want)
		})
	}
}

type v1Category struct {
	ID   int64
	Name string
}

func TestCleanV1PanelComposition(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	cfg := panelConfig()
	panel := flint.New(cfg,
		flint.Dashboard(),
		flint.CRUD(flint.Model(flint.Resource[v1Category]{
			Key: "v1-categories", Title: "Categories",
			Fields: []flint.Field{{Key: "name", Label: "Name", Kind: resource.Text, Read: true, Filter: true}},

			Scope: func(_ context.Context, builder *model.Builder[v1Category]) *model.Builder[v1Category] {
				return builder
			},
			Authorize: func(context.Context, resource.Operation, *v1Category) error { return nil },
		},
		)),
		flint.ProjectAppearance(func(context.Context, flint.Principal) error { return nil }),
		flint.PersonalTheme(),
		flint.Sidebar(),
	)
	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{panel}, Drivers: []db.Driver{sqlite.Driver},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "v1.sqlite")}))
	client.Command("migrate --force").AssertSuccessful()
	client.Get("/admin").AssertOK().AssertInertia("Flint/Dashboard").
		AssertProp("resources.0.url", "/admin/v1-categories").AssertProp("themeUrl", "/admin/settings/appearance/mode")
	client.Get("/admin/settings/appearance").AssertOK().AssertInertia("Flint/Settings/Appearance").
		AssertProp("appearance.canEditProject", true)
	client.PostJSON("/admin/settings/appearance/mode", map[string]string{"mode": "dark"}).AssertOK()
}

func TestDuplicateBuiltInFeatureModulesRejected(t *testing.T) {
	assertStartupError(t, flint.New(flint.Config{}, adminauth.Module(), adminauth.Module()), "duplicate IndependentAuth")
	assertStartupError(t, flint.New(flint.Config{}, access.Module(), access.Module()), "duplicate Access")
	assertStartupError(t, flint.New(flint.Config{}, access.Module(access.Config{Headless: true, Administrators: true})),
		"Headless and Administrators")
	assertStartupError(t, flint.New(panelConfig(), flint.Workspace(flint.WorkspaceOptions{}, flint.WorkspaceOptions{})),
		"at most one WorkspaceOptions")
}

func TestModuleCompatibilityConfiguration(t *testing.T) {
	cfg := panelConfig()
	cfg.ClientFS = testClient(3)
	assertStartupError(t, flint.New(cfg), `expected react client contract 9, got "react" contract 3`)
}

func testRoute(*web.Request) *web.Response { return web.HTML("") }

func assertStartupError(t *testing.T, panel *flint.Panel, want string) {
	t.Helper()
	app, err := laravel.New(laravel.Options{
		Env: config.NewEnv(map[string]string{"APP_ENV": "testing"}), Packages: []laravel.Package{panel},
	})
	if app != nil {
		t.Cleanup(func() { _ = app.Close() })
	}
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("startup returned %v, want error containing %q", err, want)
	}
}

func panelConfig() flint.Config {
	return flint.Config{
		ClientFS: testClient(9),
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) {
			return flint.Principal{Namespace: "test", Subject: "operator"}, true, nil
		},
		Authorize: func(context.Context, flint.Principal) error { return nil },
	}
}

func testClient(contract int) fs.FS {
	manifest := fmt.Sprintf(`{
		"client": "react", "contract": %d, "components": [],
		"pages": ["Flint/Root", "Flint/Error", "Flint/Dashboard", "Flint/Resources/Index", "Flint/Resources/Form",
			"Flint/Settings/Appearance", "Flint/Settings/Index", "Flint/Settings/Profile",
			"Host/Dashboard", "Host/Private", "Host/Report"],
		"slots": ["flint.breadcrumbs", "flint.inbox", "flint.operations", "flint.search", "flint.sidebar",
			"flint.theme", "flint.locale", "flint.profile", "flint.settings.appearance", "flint.settings.locale",
			"flint.settings.theme", "host.first", "host.last"]
	}`, contract)

	return fstest.MapFS{
		"app.js":              {Data: []byte("// stub\n")},
		"style.css":           {Data: []byte("/* stub */\n")},
		"flint-manifest.json": {Data: []byte(manifest)},
	}
}
