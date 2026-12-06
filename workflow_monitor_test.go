package flint_test

import (
	"context"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"
	"go.laravel.com/workflow"

	"github.com/assurrussa/flint"
)

const (
	monitorScenario = "test.invitation"
	monitorPath     = "/panel/workflows"
	monitorRunID    = workflow.RunID("12345678-1111-1111-1111-123456789001")
	hiddenRunID     = workflow.RunID("12345678-1111-1111-1111-123456789002")
	privateRunID    = workflow.RunID("12345678-1111-1111-1111-123456abc003")
	sensitive       = "secret_key_do_not_render"
)

func TestWorkflowMonitorHTTP(t *testing.T) {
	for _, fixture := range []struct {
		name, env string
		driver    db.Driver
	}{
		{name: "SQLite"},
		{"PostgreSQL", "FLINT_TEST_WORKFLOW_MONITOR_POSTGRES_URL", postgres.Driver},
		{"MySQL", "FLINT_TEST_WORKFLOW_MONITOR_MYSQL_URL", mysql.Driver},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			dsn := os.Getenv(fixture.env)
			if fixture.env != "" && dsn == "" {
				t.Skip("set " + fixture.env + " to a dedicated disposable database")
			}
			variants := []flint.Client{flint.React, flint.Vue}
			if dsn != "" {
				variants = variants[:1]
			}
			for _, variant := range variants {
				t.Run(string(variant), func(t *testing.T) { workflowMonitorHTTP(t, variant, fixture.driver, dsn) })
			}
		})
	}
}

func workflowMonitorAccess() *flint.AccessConfig {
	snapshot := flint.AccessSnapshot{Generation: 1}
	for name, permissions := range map[string][]string{
		"member":           nil,
		"reader":           {flint.WorkflowsView},
		"operator":         {flint.WorkflowsView, flint.WorkflowsErrorsView},
		"diagnostics-only": {flint.WorkflowsErrorsView},
	} {
		principal := flint.Principal{Namespace: "staff", Subject: name}
		snapshot.Members = append(snapshot.Members, principal)
		snapshot.Roles = append(snapshot.Roles, flint.AccessRole{ID: name, Name: name, Permissions: permissions})
		snapshot.Assignments = append(snapshot.Assignments, flint.AccessAssignment{Principal: principal, RoleID: name})
	}
	return &flint.AccessConfig{Source: readOnlyAccessSource{snapshot}}
}

func workflowMonitorHTTP(t *testing.T, variant flint.Client, driver db.Driver, dsn string) {
	t.Helper()
	panel := flint.NewWithModules(flint.Config{
		BasePath: "/panel", Client: variant, Access: workflowMonitorAccess(),
		ResolvePrincipal: func(r *web.Request) (flint.Principal, bool, error) {
			subject := r.Header.Get("X-Test-Subject")
			return flint.Principal{Namespace: "staff", Subject: subject}, subject != "", nil
		},
	}, flint.Sidebar(), flint.WorkflowMonitor(flint.WorkflowMonitorConfig{
		Scenarios: map[string]flint.WorkflowMonitorScenario{monitorScenario: {
			Title: "Test invitation", Steps: map[string]string{"queue delivery": "Queue invitation"},
			SafeErrors: map[string]string{"known-timeout": "Response deadline exceeded"},
		}},
		AllowRun: func(_ context.Context, _ string, id workflow.RunID) bool { return id != privateRunID },
	}))
	options := appearanceAppOptions(t, panel, "monitor_"+string(variant)+"_")
	env := map[string]string{"WORKFLOW_STORE": "database"}
	if dsn != "" {
		options.Drivers = []db.Driver{driver}
		env["DATABASE_URL"] = dsn
	}
	options.Migrations = []db.Migration{{Name: "2026_12_06_100001_test_create_workflow_tables", Run: workflow.CreateTables}}
	client := laraveltest.New(t, options, laraveltest.Env(env))
	client.Command("migrate --force").AssertSuccessful()
	if err := panel.StartAccess(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.StopAccess)
	waitForAccess(t, panel)

	seedMonitorStore(t, client)
	assertWorkflowMonitorHTTP(t, client)
}

func assertWorkflowMonitorHTTP(t *testing.T, client *laraveltest.Client) {
	t.Helper()
	path := monitorPath + "/" + string(monitorRunID)
	client.WithHeader("X-Test-Subject", "member").Get(monitorPath).AssertStatus(http.StatusForbidden)
	client.WithHeader("X-Test-Subject", "member").Get(path).AssertStatus(http.StatusForbidden)
	client.WithHeader("X-Test-Subject", "diagnostics-only").Get(path + "/diagnostics").AssertStatus(http.StatusForbidden)

	reader := client.WithHeader("X-Test-Subject", "reader")
	reader.Get("/panel").AssertOK().AssertSee(monitorPath)
	reader.Get(monitorPath).AssertOK().AssertSee("Test invitation").AssertSee(path).
		AssertDontSee(string(hiddenRunID)).AssertDontSee(string(privateRunID)).AssertDontSee(sensitive)
	reader.WithHeader("X-Inertia", "true").Get(monitorPath).AssertStatus(http.StatusConflict).
		AssertHeaderContains("X-Inertia-Location", monitorPath)
	reader.Get(path).AssertOK().AssertHeader("Cache-Control", "private, no-store").
		AssertSee("Queue invitation").AssertSee("Attempts: 2").
		AssertSee("Response deadline exceeded").AssertSee("Error occurred").
		AssertDontSee(sensitive).AssertDontSee("step_failed").AssertDontSee("/diagnostics")
	reader.Get(path + "/diagnostics").AssertStatus(http.StatusForbidden)
	reader.Get(monitorPath + "/" + string(hiddenRunID)).AssertStatus(http.StatusNotFound)
	reader.Get(monitorPath + "/" + string(privateRunID)).AssertStatus(http.StatusNotFound)
	reader.Get(monitorPath + "/" + strings.ToUpper(string(privateRunID))).AssertStatus(http.StatusNotFound)
	operator := client.WithHeader("X-Test-Subject", "operator")
	operator.Get(path).AssertOK().AssertSee(path + "/diagnostics").AssertDontSee("step_failed")
	operator.Get(path + "/diagnostics").AssertOK().AssertSee("step_failed").AssertSee("workflow_failed").
		AssertDontSee(sensitive)
}

func seedMonitorStore(t *testing.T, client *laraveltest.Client) {
	t.Helper()
	ctx := client.Context()
	store := workflow.From(ctx).Store()
	now := time.Now()
	for id, name := range map[workflow.RunID]string{
		monitorRunID: monitorScenario, privateRunID: monitorScenario, hiddenRunID: "test.hidden",
	} {
		if _, err := store.Create(ctx, workflow.NewRun{
			ID: id, Workflow: name, Input: `{"value":"` + sensitive + `"}`,
			Attributes: map[string]string{"value": sensitive}, CreatedAt: now, WakeAt: now,
		}); err != nil {
			t.Fatal(err)
		}
	}
	claim, err := store.Claim(ctx, monitorRunID, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	entries := []workflow.Entry{
		{Kind: workflow.KindStep, Name: "queue delivery", Status: workflow.Failed, Tries: 2, Error: "known-timeout"},
		{Kind: workflow.KindInbox, Name: sensitive, Status: workflow.Failed, Error: sensitive},
	}
	for _, entry := range entries {
		entry.StartedAt, entry.FinishedAt = now, now
		if err := store.Record(ctx, monitorRunID, claim.Lease, entry); err != nil {
			t.Fatal(err)
		}
	}
	outcome := workflow.Outcome{Status: workflow.Failed, Error: sensitive}
	if err := store.Release(ctx, monitorRunID, claim.Lease, outcome, now); err != nil {
		t.Fatal(err)
	}
}
