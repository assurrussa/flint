package e2etest_test

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"
	"go.laravel.com/workflow"

	"github.com/assurrussa/flint"
	flintmonitor "github.com/assurrussa/flint/monitor"
)

const monitorSummaryPath = monitorPath + "?view=summary"

func TestWorkflowMonitorSummary(t *testing.T) {
	t.Parallel()
	for _, fixture := range []struct {
		name, env string
		driver    db.Driver
	}{
		{name: "SQLite"},
		{"PostgreSQL", "FLINT_TEST_WORKFLOW_SUMMARY_POSTGRES_URL", postgres.Driver},
		{"MySQL", "FLINT_TEST_WORKFLOW_SUMMARY_MYSQL_URL", mysql.Driver},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			t.Parallel()
			variants := []flint.Client{flint.React}
			dsn := os.Getenv(fixture.env)
			if fixture.env == "" {
				dsn = ""
				variants = append(variants, flint.Vue)
			} else if dsn == "" {
				t.Skip("set " + fixture.env + " to a dedicated disposable database")
			}
			for _, variant := range variants {
				t.Run(string(variant), func(t *testing.T) {
					t.Parallel()
					journal := dsn
					if journal == "" {
						journal = "sqlite:" + filepath.Join(t.TempDir(), "journal.sqlite")
					}
					workflowSummaryHTTP(t, variant, fixture.driver, journal)
				})
			}
		})
	}
}

func workflowSummaryHTTP(t *testing.T, variant flint.Client, driver db.Driver, dsn string) {
	t.Helper()
	monitor := flintmonitor.Workflows(flintmonitor.WorkflowConfig{
		Scenarios: map[string]flintmonitor.WorkflowScenario{
			monitorScenario: {Title: "Test invitation"},
			"test.zero":     {Title: "No executions"},
		},
		DefaultJournalSummary: true,
	})
	cfg := flint.Config{
		BasePath: "/panel", Client: variant,
		ResolvePrincipal: func(r *web.Request) (flint.Principal, bool, error) {
			subject := r.Header.Get("X-Test-Subject")
			return flint.Principal{Namespace: "staff", Subject: subject}, subject != "", nil
		},
	}
	panel := flint.New(cfg, workflowMonitorAccess(), flint.Sidebar(), flint.Breadcrumbs(), monitor)
	options := appearanceAppOptions(t, panel, "summary_"+string(variant)+"_")
	if driver != nil {
		options.Drivers = append(options.Drivers, driver)
	}
	options.Configure = func(settings *config.Config, _ *config.Env) {
		settings.Database.Connections = map[string]config.Connection{"journal": {URL: dsn}}
	}
	options.Migrations = []db.Migration{{Name: "2026_12_08_010001_test_summary_tables", Run: func(ctx context.Context) error {
		return workflow.CreateTables(db.Connection(ctx, "journal"))
	}}}
	env := map[string]string{"WORKFLOW_STORE": "database", "DB_WORKFLOW_CONNECTION": "journal"}
	client := laraveltest.New(t, options, laraveltest.Env(env))
	// The SQLite React and Vue apps use distinct journals.
	client.Command("migrate --force").AssertSuccessful()
	if err := panel.Access().Start(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)

	seedWorkflowSummary(t, client)
	request := client.WithHeader("X-Inertia", "true")
	firstVisit := request.WithHeader("X-Test-Subject", "reader").Get("/panel").AssertStatus(http.StatusConflict)
	request = request.WithHeader("X-Inertia-Version", firstVisit.Header.Get("X-Inertia-Version"))
	request.WithHeader("X-Test-Subject", "member").Get(monitorSummaryPath).AssertStatus(http.StatusForbidden)
	reader := request.WithHeader("X-Test-Subject", "reader")
	reader.Get(monitorPath).AssertOK().AssertSee("Workflow summary")
	reader.Get(monitorSummaryPath).AssertOK().AssertHeader("Cache-Control", "private, no-store").
		AssertJSONPath("component", "Flint/Monitor/Workflows").
		AssertJSONPath("props.breadcrumbs.0.url", "/panel").
		AssertJSONPath("props.breadcrumbs.1.url", "/panel/workflows").
		AssertJSONPath("props.breadcrumbs.2.title", "Workflow summary").
		AssertJSONPath("props.monitor.rows.0.0.text", "No executions").
		AssertJSONPath("props.monitor.rows.0.1.text", "0").
		AssertJSONPath("props.monitor.rows.1.1.text", "51").
		AssertJSONPath("props.monitor.rows.1.2.text", "50").
		AssertJSONPath("props.monitor.rows.1.5.text", "1").AssertDontSee(sensitive)
	reader.Get(monitorSummaryPath+"&window=7d").AssertOK().
		AssertJSONPath("props.monitor.rows.1.1.text", "52").
		AssertJSONPath("props.monitor.rows.1.6.text", "1").
		AssertSee("Last 24 hours").AssertDontSee("test.hidden")
	reader.Get(monitorSummaryPath + "&window=1y").AssertStatus(http.StatusBadRequest)
	reader.Get(monitorPath + "?scenario=test.zero").AssertOK().AssertSee("No executions").AssertDontSee("Test invitation")
	reader.Get(monitorPath + "?scenario=test.hidden").AssertStatus(http.StatusNotFound)
	reader.Get(monitorPath + "?scenario=test.invitation").AssertOK().AssertSee("Test invitation").
		AssertDontSee("No executions").AssertDontSee(sensitive)
}

func TestWorkflowMonitorSummaryUsesApplicationDefault(t *testing.T) {
	monitor := flintmonitor.Workflows(flintmonitor.WorkflowConfig{
		Scenarios: map[string]flintmonitor.WorkflowScenario{
			monitorScenario: {Title: "Test invitation"},
		},
		DefaultJournalSummary: true,
	})
	panel := flint.New(flint.Config{
		BasePath: "/panel", Client: flint.React,
		ResolvePrincipal: func(_ *web.Request) (flint.Principal, bool, error) {
			return flint.Principal{Namespace: "staff", Subject: "reader"}, true, nil
		},
	}, workflowMonitorAccess(), flint.Sidebar(), monitor)
	opts := appearanceAppOptions(t, panel, "summary_default_")
	reporting := "sqlite:" + filepath.Join(t.TempDir(), "reporting.sqlite")
	opts.Configure = func(settings *config.Config, _ *config.Env) {
		settings.Database.Connections = map[string]config.Connection{"reporting": {URL: reporting}}
	}
	opts.Middleware = func(m *laravel.Middleware, _ *config.Config) {
		m.Web.Prepend(web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
			return next(r.WithContext(db.Connection(r, "reporting")))
		}))
	}
	client := laraveltest.New(t, opts, laraveltest.Env(map[string]string{
		"WORKFLOW_STORE": "database", "DB_WORKFLOW_CONNECTION": "", "DB_CONNECTION": "",
	}))
	ctx := client.Context()
	reportingCtx := db.Connection(ctx, "reporting")
	for _, storage := range []context.Context{ctx, reportingCtx} {
		if err := workflow.CreateTables(storage); err != nil {
			t.Fatal(err)
		}
	}
	store := workflow.From(ctx).Store()
	reportingStore := workflow.NewDatabaseStore(db.From(reportingCtx))
	now := time.Now().UTC()
	seed := func(store workflow.Store, ctx context.Context, id workflow.RunID) {
		t.Helper()
		if _, err := store.Create(ctx, workflow.NewRun{
			ID: id, Workflow: monitorScenario, CreatedAt: now, WakeAt: now, Input: "{}",
		}); err != nil {
			t.Fatal(err)
		}
	}
	const mainRun = "12345678-1234-1234-1234-000000000001"
	const reportingRun = "12345678-1234-1234-1234-000000000002"
	seed(store, ctx, mainRun)
	seed(reportingStore, reportingCtx, reportingRun)
	seed(reportingStore, reportingCtx, "12345678-1234-1234-1234-000000000003")

	if err := panel.Access().Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)

	request := client.WithHeader("X-Inertia", "true")
	firstVisit := request.Get("/panel").AssertStatus(http.StatusConflict)
	request = request.WithHeader("X-Inertia-Version", firstVisit.Header.Get("X-Inertia-Version"))
	request.Get(monitorPath).AssertOK().AssertSee(mainRun).AssertDontSee(reportingRun)
	request.Get(monitorSummaryPath).AssertOK().AssertJSONPath("props.monitor.rows.0.1.text", "1")
}

func seedWorkflowSummary(t *testing.T, client *laraveltest.Client) {
	t.Helper()
	ctx := client.Context()
	store := workflow.From(ctx).Store()
	now := time.Now().UTC()
	makeRun := func(n int, scenario string, created time.Time, status workflow.Status) {
		t.Helper()
		id := workflow.RunID(fmt.Sprintf("12345678-1234-1234-1234-%012d", n))
		if _, err := store.Create(ctx, workflow.NewRun{
			ID: id, Workflow: scenario, CreatedAt: created, WakeAt: created, Input: `{"private":"` + sensitive + `"}`,
		}); err != nil {
			t.Fatal(err)
		}
		if status != workflow.Pending {
			if _, err := db.Table("workflow_runs").WhereEq("id", string(id)).
				Update(db.Connection(ctx, "journal"), db.Values{"status": string(status)}); err != nil {
				t.Fatal(err)
			}
		}
	}
	for i := range 51 {
		status := workflow.Pending
		if i == 0 {
			status = workflow.Completed
		}
		makeRun(i, monitorScenario, now.Add(-time.Hour), status)
	}
	makeRun(51, monitorScenario, now.Add(-48*time.Hour), workflow.Failed)
	makeRun(52, monitorScenario, now.Add(-8*24*time.Hour), workflow.Completed)
	makeRun(53, "test.hidden", now.Add(-time.Hour), workflow.Completed)
	makeRun(54, strings.ToUpper(monitorScenario), now.Add(-time.Hour), workflow.Completed)
	makeRun(55, monitorScenario, now.Add(time.Hour), workflow.Completed)
}
