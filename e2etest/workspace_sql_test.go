package e2etest_test

import (
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/laraveltest"
	"go.laravel.com/schema"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/dashboard"
	"github.com/assurrussa/flint/resource"
)

func TestWorkspacePreferencesSQLDialects(t *testing.T) {
	t.Parallel()
	for _, target := range []struct {
		dialect string
		driver  db.Driver
		env     string
	}{
		{"sqlite", nil, ""},
		{"postgres", postgres.Driver, "FLINT_TEST_WORKSPACE_POSTGRES_URL"},
		{"mysql", mysql.Driver, "FLINT_TEST_WORKSPACE_MYSQL_URL"},
	} {
		t.Run(target.dialect, func(t *testing.T) {
			t.Parallel()
			dsn := ""
			if target.env != "" {
				dsn = os.Getenv(target.env)
				if dsn == "" {
					t.Skip("set " + target.env + " to a disposable empty database")
				}
			}
			checkWorkspacePreferencesSQL(t, target.driver, dsn)
		})
	}
}

func checkWorkspacePreferencesSQL(t *testing.T, driver db.Driver, dsn string) {
	t.Helper()
	const endpoint = "/admin/settings/workspace"
	reports := flint.Page(flint.PageOptions{
		ID: "reports", Path: "/reports", Component: "Host/Report", Title: "Reports",
	})
	products := flint.CRUD(navigationResource("products", resource.Navigation{}, nil))
	workspace := flint.Workspace(flint.WorkspaceOptions{
		Grids:           map[string]string{"sample-stock": reports.ID},
		DashboardWidths: true,
	})
	widgets := flint.DashboardWidgets(
		dashboard.Widget{
			Key: "product-count", Title: "Products", Kind: dashboard.MetricWidget, Span: 3,
			Load: func(*web.Request) (dashboard.WidgetData, error) { return dashboard.WidgetData{Value: "1"}, nil },
		},
		dashboard.Widget{
			Key: "category-activity", Title: "Categories", Kind: dashboard.MetricWidget, Span: 3,
			Load: func(*web.Request) (dashboard.WidgetData, error) { return dashboard.WidgetData{Value: "2"}, nil },
		},
	)
	cfg := panelConfig()
	cfg.BasePath = "/admin"
	cfg.ResolvePrincipal = func(r *web.Request) (flint.Principal, bool, error) {
		subject := r.Header.Get("X-Test-Subject")
		if subject == "" {
			return flint.Principal{}, false, nil
		}
		return flint.Principal{Namespace: "e2e", Subject: subject}, true, nil
	}
	panel := flint.New(cfg, flint.Dashboard(), reports, products, workspace, widgets)
	options := appearanceAppOptions(t, panel, "ws_sql_")
	env := map[string]string{"SESSION_DRIVER": "memory"}
	if dsn == "" {
		env["DATABASE_URL"] = "sqlite:" + filepath.Join(t.TempDir(), "workspace.sqlite")
	} else {
		options.Drivers = []db.Driver{driver}
		env["DATABASE_URL"] = dsn
	}
	app := laraveltest.New(t, options, laraveltest.Env(env))
	app.Command("migrate --force").AssertSuccessful()
	if err := schema.DropIfExists(app.Context(), "connection_records"); err != nil {
		t.Fatal(err)
	}
	if err := schema.Create(app.Context(), "connection_records", func(b *schema.Blueprint) {
		b.ID()
		b.String("name")
		b.BigInteger("revision").Default(1)
	}); err != nil {
		t.Fatal(err)
	}

	app.PostJSON(endpoint, map[string]any{}).AssertStatus(http.StatusUnauthorized)
	owner := app.WithHeader("X-Test-Subject", "owner")
	other := app.WithHeader("X-Test-Subject", "other")

	grid := map[string]any{
		"key": "grid:sample-stock", "revision": "0",
		"value": map[string]any{
			"layout": map[string]string{"density": "compact"},
			"views":  []map[string]string{{"id": "user:warehouse", "name": "Warehouse", "sort": "-stock"}},
		},
	}
	owner.PostJSON(endpoint, grid).AssertOK().AssertJSONPath("revision", "1")
	owner.PostJSON(endpoint, grid).AssertStatus(http.StatusConflict).AssertJSONPath("revision", "1")
	other.PostJSON(endpoint, grid).AssertOK().AssertJSONPath("revision", "1")

	const gridPath = "workspace.entries.grid:sample-stock.value.views.0.name"
	owner.Get("/admin/reports").AssertOK().AssertProp(gridPath, "Warehouse")
	other.Get("/admin/reports").AssertOK().AssertProp(gridPath, "Warehouse")
	owner.Get("/admin/products").AssertOK().AssertPropMissing(gridPath)

	grid["revision"] = "1"
	grid["value"] = map[string]any{"layout": map[string]string{"density": "invalid"}}
	owner.PostJSON(endpoint, grid).AssertStatus(http.StatusUnprocessableEntity)
	grid["value"] = map[string]any{"layout": map[string]string{"density": "spacious"}}
	owner.PostJSON(endpoint, grid).AssertOK().AssertJSONPath("revision", "2")
	owner.Get("/admin/reports").AssertOK().
		AssertProp("workspace.entries.grid:sample-stock.value.layout.density", "spacious")
	other.Get("/admin/reports").AssertOK().
		AssertProp("workspace.entries.grid:sample-stock.value.layout.density", "compact")

	owner.Get("/admin").AssertOK().AssertProp("workspace.dashboardWidths", true)
	owner.PostJSON(endpoint, sqlDashboardPayload("0", nil)).AssertOK().AssertJSONMissingPath("value.spans")
	owner.PostJSON(endpoint, sqlDashboardPayload("1", map[string]int{"product-count": 13})).
		AssertStatus(http.StatusUnprocessableEntity).AssertJSONPath("code", "invalid_workspace")
	owner.PostJSON(endpoint, sqlDashboardPayload("1", map[string]int{"product-count": 6})).
		AssertOK().AssertJSONPath("revision", "2")
	other.PostJSON(endpoint, sqlDashboardPayload("0", map[string]int{"product-count": 12})).
		AssertOK().AssertJSONPath("revision", "1")

	owner.PostJSON(endpoint, sqlDashboardPayload("2", nil)).
		AssertOK().AssertJSONPath("revision", "3").AssertJSONPath("value.spans.product-count", 6)

	start := make(chan struct{})
	var wg sync.WaitGroup
	var responses [2]*webtest.Response
	for idx, widths := range []map[string]int{nil, {"product-count": 8}} {
		wg.Go(func() {
			<-start
			responses[idx] = owner.PostJSON(endpoint, sqlDashboardPayload("3", widths))
		})
	}
	close(start)
	wg.Wait()
	winner, wantWidth := 0, 6
	if responses[1].Status == http.StatusOK {
		winner, wantWidth = 1, 8
	}
	responses[winner].AssertOK()
	responses[1-winner].AssertStatus(http.StatusConflict)
	for _, res := range responses {
		res.AssertJSONPath("revision", "4").AssertJSONPath("value.spans.product-count", wantWidth)
	}
	owner.Get("/admin").AssertOK().AssertProp("workspace.entries.dashboard.value.spans.product-count", wantWidth)
	other.Get("/admin").AssertOK().
		AssertProp("workspace.entries.dashboard.revision", "1").
		AssertProp("workspace.entries.dashboard.value.spans.product-count", 12)
}

func sqlDashboardPayload(revision string, spans map[string]int) map[string]any {
	value := map[string]any{"order": []string{"product-count", "category-activity"}, "hidden": []string{}}
	if spans != nil {
		value["spans"] = spans
	}
	return map[string]any{"key": "dashboard", "revision": revision, "value": value}
}
