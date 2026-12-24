package e2etest_test

import (
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/inertia"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/datagrid"
	gridmodel "github.com/assurrussa/flint/datagrid/laravel"
	"github.com/assurrussa/flint/inspector"
	"github.com/assurrussa/flint/telemetry"
)

type inspectionRow struct {
	ID          int64
	PrivateName string
}

func inspectionAccess(r *web.Request, scope inspector.Scope) inspector.Access {
	switch r.Header.Get("X-Test-User") {
	case "engineer":
		return inspector.Access{Max: inspector.Debug, ProductionDebug: true}
	case "staff":
		return inspector.Access{Max: inspector.Debug}
	case "first-only":
		if scope.Table == "first" {
			return inspector.Access{Max: inspector.Detailed}
		}
	}
	return inspector.Access{}
}

func TestInspectorFlashBoundToCurrentPage(t *testing.T) {
	t.Parallel()
	const component = "Host/Report"
	cfg := panelConfig()
	cfg.Inspector = inspector.New(inspector.Config{
		Enabled:   true,
		Pages:     map[string]inspector.Settings{"/observed": {Mode: inspector.Debug}},
		Authorize: inspectionAccess,
	})
	handler := func(r *web.Request) *web.Response {
		ctx := cfg.Inspector.ForTable(r.Context(), "private")
		if _, err := db.Table("sqlite_master").Count(ctx); err != nil {
			return web.Fail(err)
		}
		inertia.Flash(r, "hostNotice", "saved")
		return web.HTML("").Then(func(_ *web.Request, res *web.Response) error {
			res.Body = []byte("Deferred document")
			return nil
		})
	}
	panel := flint.New(cfg, flint.Module{ID: "host.metrics", Pages: []string{component}, Routes: []flint.Route{
		{Method: http.MethodGet, Path: "/observed", Page: component, Handler: handler},
	}})
	opts := laravel.Options{Drivers: []db.Driver{sqlite.Driver}, Packages: []laravel.Package{panel}}
	cfg.Inspector.Install(&opts)
	client := laraveltest.New(t, opts, laraveltest.Env(map[string]string{
		"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "app.sqlite"),
	}))
	client.WithHeader("X-Test-User", "engineer").Get("/admin/observed").AssertOK().AssertSee("Deferred document")
	client.WithHeader("X-Test-User", "revoked").Get("/admin").AssertOK().
		AssertFlash("hostNotice", "saved").AssertFlashMissing("flintInspector").AssertDontSee("SELECT COUNT")
	client.Get("/admin").AssertOK().AssertFlashMissing("hostNotice").AssertFlashMissing("flintInspector")
}

func TestInspectorInertiaAndPagination(t *testing.T) {
	t.Parallel()
	const component = "Host/Report"
	cfg := panelConfig()
	var queries atomic.Int64
	i := inspector.New(inspector.Config{
		Enabled: true,
		Pages:   map[string]inspector.Settings{"/observed": {Mode: inspector.Debug}},
		Tables: map[inspector.Table]inspector.Settings{
			{Page: "/observed", Key: "second"}:   {Mode: inspector.Detailed, HideHeader: true},
			{Page: "/observed", Key: "external"}: {Mode: inspector.Basic},
		},
		Authorize: inspectionAccess,
	})
	cfg.Inspector = i
	handler := func(r *web.Request) *web.Response { return inspectionPage(t, i, r) }
	panel := flint.New(cfg, flint.Module{ID: "host.metrics", Pages: []string{component}, Routes: []flint.Route{
		{Method: http.MethodGet, Path: "/observed", Page: component, Handler: handler},
	}})
	options := laravel.Options{
		Drivers: []db.Driver{sqlite.Driver}, Packages: []laravel.Package{panel},
		QueryListener: func(_ context.Context, q db.ExecutedQuery) {
			if strings.Contains(q.SQL, "inspection_rows") && strings.HasPrefix(strings.ToLower(q.SQL), "select") {
				queries.Add(1)
			}
		},
	}
	i.Install(&options)
	monitor := telemetry.New(telemetry.Config{Mode: telemetry.Basic})
	monitor.Install(&options)
	client := laraveltest.New(t, options, laraveltest.Env(map[string]string{
		"APP_ENV": "production", "APP_URL": "http://example.com",
		"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "example.sqlite"),
	}))
	for _, sql := range []string{
		`CREATE TABLE inspection_rows(id INTEGER PRIMARY KEY,private_name TEXT)`,
		`INSERT INTO inspection_rows VALUES(1,'secret-value')`,
	} {
		if _, err := db.Exec(client.Context(), sql); err != nil {
			t.Fatal(err)
		}
	}
	version := client.WithHeader("X-Inertia", "true").Get("/admin").AssertStatus(http.StatusConflict).Header.Get("X-Inertia-Version")
	for _, mode := range []string{"document", "visit", "partial"} {
		for _, user := range []string{"engineer", "staff", "revoked"} {
			request := client.WithHeader("X-Test-User", user)
			if mode != "document" {
				request = request.WithHeader("X-Inertia", "true").WithHeader("X-Inertia-Version", version)
			}
			if mode == "partial" {
				request = request.WithHeader("X-Inertia-Partial-Component", component).WithHeader("X-Inertia-Partial-Data", "title")
			}
			queries.Store(0)
			page := request.Get("/admin/observed").AssertOK().AssertDontSee("private_name").AssertDontSee("secret-value").
				AssertDontSee("inspection_rows")
			if n := queries.Load(); n != 4 {
				t.Fatalf("%s %s: got %d queries; want one host query and 2 + 1 table queries", mode, user, n)
			}
			if user == "revoked" {
				page.AssertFlashMissing("flintInspector").AssertDontSee("flintInspector")
				continue
			}
			page.AssertFlash("flintInspector.tables.0.key", "first").
				AssertFlash("flintInspector.tables.0.sql.dialect", "sqlite").
				AssertFlash("flintInspector.tables.0.sql.count", 2).
				AssertFlash("flintInspector.tables.0.sql.counted", true).
				AssertFlash("flintInspector.tables.1.header", false).
				AssertFlash("flintInspector.tables.1.sql.count", 1).
				AssertFlash("flintInspector.tables.1.sql.counted", false).
				AssertFlashMissing("flintInspector.tables.1.sql.queries").
				AssertFlashMissing("flintInspector.tables.2.sql")
			if user == "engineer" {
				page.AssertSee("SELECT COUNT")
			} else {
				page.AssertFlashMissing("flintInspector.tables.0.sql.queries")
			}
		}
	}
	if monitor.Snapshot().HTTP["2xx"].Count != 9 {
		t.Fatal("telemetry did not observe all visits")
	}
	// Only this table inherits the page settings. The page itself and both
	// tables with explicit settings are denied to this user.
	client.WithHeader("X-Test-User", "first-only").Get("/admin/observed").AssertOK().
		AssertFlash("flintInspector.tables.0.key", "first").
		AssertFlash("flintInspector.tables.0.sql.count", 2).
		AssertFlashMissing("flintInspector.tables.0.sql.queries").
		AssertFlashMissing("flintInspector.tables.1")
}

func inspectionPage(tb testing.TB, i *inspector.Inspector, r *web.Request) *web.Response {
	tb.Helper()
	if _, err := db.Table("inspection_rows").Count(r); err != nil {
		return web.Fail(err)
	}
	for _, grid := range []struct {
		key      string
		strategy string
	}{{"first", datagrid.Counted}, {"second", datagrid.Simple}} {
		ctx := i.ForTable(r.Context(), grid.key)
		builder := model.Query[inspectionRow]().WhereEq("private_name", "secret-value").OrderBy("id")
		rows, err := gridmodel.ReadPage(ctx, builder, datagrid.Query{Page: 1, PageSize: 10, PageURL: r.URL, Strategy: grid.strategy})
		if err != nil {
			return web.Fail(err)
		}
		if len(rows.Rows) != 1 {
			tb.Errorf("table %s returned %d rows", grid.key, len(rows.Rows))
		}
	}
	_ = i.ForTable(r.Context(), "external")
	return inertia.Render("Host/Report", inertia.Props{"title": "Observed", "other": "later"})
}

// Include the same two tables, shared panel data and HTML serialization
// in each case. Listener-only overhead is measured in the inspector package.
func BenchmarkInspectorDocument(b *testing.B) {
	for _, name := range []string{"baseline", "off", "exception", "basic", "detailed", "debug"} {
		b.Run(name, func(b *testing.B) {
			cfg := panelConfig()
			mode := map[string]inspector.Mode{
				"off": inspector.Debug, "exception": inspector.Debug, "basic": inspector.Basic,
				"detailed": inspector.Detailed, "debug": inspector.Debug,
			}[name]
			path := "/observed"
			if name == "exception" {
				path = "/somewhere-else"
			}
			if name != "baseline" {
				cfg.Inspector = inspector.New(inspector.Config{
					Enabled: name != "off",
					Pages:   map[string]inspector.Settings{path: {Mode: mode}},
					Authorize: func(*web.Request, inspector.Scope) inspector.Access {
						return inspector.Access{Max: inspector.Debug, ProductionDebug: true}
					},
				})
			}
			p := flint.New(cfg, flint.Module{ID: "host.metrics", Pages: []string{"Host/Report"}, Routes: []flint.Route{
				{Method: http.MethodGet, Path: "/observed", Page: "Host/Report", Handler: func(r *web.Request) *web.Response {
					return inspectionPage(b, cfg.Inspector, r)
				}},
			}})
			options := laravel.Options{Drivers: []db.Driver{sqlite.Driver}, Packages: []laravel.Package{p}}
			cfg.Inspector.Install(&options)
			client := laraveltest.New(b, options, laraveltest.Env(map[string]string{
				"DATABASE_URL": "sqlite:" + filepath.Join(b.TempDir(), "bench.sqlite"),
			}))
			for _, q := range []string{
				"CREATE TABLE inspection_rows(id INTEGER PRIMARY KEY,private_name TEXT)",
				"INSERT INTO inspection_rows VALUES(1,'secret-value')",
			} {
				if _, err := db.Exec(client.Context(), q); err != nil {
					b.Fatal(err)
				}
			}
			b.ReportAllocs()
			for b.Loop() {
				client.Get("/admin/observed").AssertOK()
			}
		})
	}
}
