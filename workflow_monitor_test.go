package flint_test

import (
	"context"
	"net/http"
	"os"
	"strconv"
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
	"github.com/assurrussa/flint/internal/appearance"
	"github.com/assurrussa/flint/internal/panelstore"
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
				t.Run(string(variant), func(t *testing.T) { workflowMonitorHTTP(t, variant, fixture.driver, dsn, false) })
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

func TestWorkflowMonitorLegacyHTTP(t *testing.T) {
	workflowMonitorHTTP(t, flint.React, nil, "", true)
}

func workflowMonitorHTTP(t *testing.T, variant flint.Client, driver db.Driver, dsn string, legacy bool) {
	t.Helper()
	cfg := flint.Config{
		BasePath: "/panel", Client: variant, Access: workflowMonitorAccess(),
		ResolvePrincipal: func(r *web.Request) (flint.Principal, bool, error) {
			subject := r.Header.Get("X-Test-Subject")
			return flint.Principal{Namespace: "staff", Subject: subject}, subject != "", nil
		},
	}
	if legacy {
		cfg.ClientFS = testClient(4)
	}
	monitor := flint.WorkflowMonitor(flint.WorkflowMonitorConfig{
		Scenarios: map[string]flint.WorkflowMonitorScenario{monitorScenario: {
			Title: "Test invitation", Steps: map[string]string{"queue delivery": "Queue invitation"},
			SafeErrors: map[string]string{"known-timeout": "Response deadline exceeded"},
		}},
		AllowRun: func(_ context.Context, _ string, id workflow.RunID) bool { return id != privateRunID },
	})
	panel := flint.NewWithModules(cfg, flint.Sidebar(), flint.ProjectAppearance(nil), flint.PersonalTheme(), monitor)
	prefix := "monitor_" + string(variant) + "_"
	options := appearanceAppOptions(t, panel, prefix)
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
	if legacy {
		assertWorkflowMonitorHTTP(t, client)
		t.Run("journal states", func(t *testing.T) { assertWorkflowMonitorStates(t, client) })
		t.Run("appearance", func(t *testing.T) { assertWorkflowMonitorAppearance(t, client, prefix) })
		return
	}
	assertWorkflowMonitorInertia(t, client)
}

func assertWorkflowMonitorInertia(t *testing.T, client *laraveltest.Client) {
	t.Helper()
	path := monitorPath + "/" + string(monitorRunID)
	request := client.WithHeader("X-Inertia", "true")
	firstVisit := request.WithHeader("X-Test-Subject", "reader").Get("/panel").AssertStatus(http.StatusConflict)
	version := firstVisit.Header.Get("X-Inertia-Version")
	request = request.WithHeader("X-Inertia-Version", version)
	reader := request.WithHeader("X-Test-Subject", "reader")
	reader.Get(monitorPath).AssertOK().AssertHeader("Cache-Control", "private, no-store").
		AssertJSONPath("component", "Flint/Monitor/Workflows").
		AssertSee("Test invitation").AssertSee(path).AssertDontSee(string(hiddenRunID)).
		AssertDontSee(string(privateRunID)).AssertDontSee(sensitive)
	reader.Get(path).AssertOK().AssertJSONPath("props.monitor.rows.0.2.text", "2").
		AssertSee("Response deadline exceeded").AssertSee("Error occurred").AssertDontSee(sensitive).
		AssertDontSee("step_failed").AssertDontSee("/diagnostics")
	reader.Get(path + "/diagnostics").AssertStatus(http.StatusForbidden)
	reader.Get(monitorPath + "/" + string(privateRunID)).AssertStatus(http.StatusNotFound)
	request.WithHeader("X-Test-Subject", "member").Get(monitorPath).AssertStatus(http.StatusForbidden)
	request.WithHeader("X-Test-Subject", "diagnostics-only").Get(path + "/diagnostics").AssertStatus(http.StatusForbidden)
	operator := request.WithHeader("X-Test-Subject", "operator")
	operator.Get(path).AssertOK().AssertSee(path + "/diagnostics").AssertDontSee("step_failed")
	operator.Get(path + "/diagnostics").AssertOK().AssertSee("step_failed").AssertSee("workflow_failed").
		AssertDontSee(sensitive)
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

func assertWorkflowMonitorStates(t *testing.T, client *laraveltest.Client) {
	t.Helper()
	ctx := client.Context()
	store := workflow.From(ctx).Store()
	now := time.Now().UTC().Truncate(time.Second)
	due := now.Add(-time.Hour)
	next := now.Add(time.Hour)
	reader := client.WithHeader("X-Test-Subject", "reader")
	operator := client.WithHeader("X-Test-Subject", "operator")
	id := workflow.RunID("12345678-1111-1111-1111-123456789004")
	if _, err := store.Create(ctx, workflow.NewRun{
		ID: id, Workflow: monitorScenario, Input: "{}", CreatedAt: now, WakeAt: due,
	}); err != nil {
		t.Fatal(err)
	}
	path := monitorPath + "/" + string(id)
	reader.Get(path).AssertOK().AssertSee("Next wake").AssertSee(due.Format(time.RFC3339))
	claim, err := store.Claim(ctx, id, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	row, found, err := store.Find(ctx, id)
	if err != nil || !found || row.Status != workflow.Running || !row.WakeAt.Equal(due) {
		t.Fatalf("expected a running fixture with the old wake time, got %v %v %v", row.Status, row.WakeAt, err)
	}

	// The previous wake timestamp is still stored but no longer describes the schedule.
	reader.Get(path).AssertOK().AssertSee("running").AssertDontSee("Next wake").AssertDontSee(due.Format(time.RFC3339))
	reader.Get(monitorPath).AssertOK().AssertDontSee(due.Format(time.RFC3339))
	if err := store.Record(ctx, id, claim.Lease, workflow.Entry{
		Kind: workflow.KindStep, Name: "queue delivery", Status: workflow.Pending, Tries: 1,
		StartedAt: now, Error: sensitive, WakeAt: next,
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.Release(ctx, id, claim.Lease, workflow.Outcome{Status: workflow.Waiting, WakeAt: next}, now); err != nil {
		t.Fatal(err)
	}

	// A waiting retry exposes only a safe summary of the last attempt.
	reader.Get(path).AssertOK().AssertSee("Next wake").AssertSee(next.Format(time.RFC3339)).
		AssertSee("Previous attempt failed").AssertDontSee("Error occurred").AssertDontSee(sensitive)
	operator.Get(path + "/diagnostics").AssertOK().AssertSee("step_attempt_failed").
		AssertDontSee("step_failed").AssertDontSee(sensitive)
	if cancelled, err := store.Cancel(ctx, id, "known-timeout", now); err != nil || !cancelled {
		t.Fatalf("cancel fixture: %v %v", cancelled, err)
	}

	// Even allowlisted text is not an error when used as a cancellation reason.
	for _, page := range []struct {
		actor *laraveltest.Client
		url   string
	}{{reader, path}, {operator, path + "/diagnostics"}} {
		page.actor.Get(page.url).AssertOK().AssertSee("cancelled").
			AssertDontSee("Response deadline exceeded").AssertDontSee("known-timeout").
			AssertDontSee("workflow_failed").AssertDontSee("Next wake").AssertDontSee(sensitive)
	}
}

func assertWorkflowMonitorAppearance(t *testing.T, client *laraveltest.Client, prefix string) {
	t.Helper()
	ctx := panelstore.WithPrefix(client.Context(), prefix)
	projectStore := appearance.ProjectStore{}
	project, err := projectStore.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	revision, err := strconv.ParseInt(project.Revision, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	project.Palette = "emerald"
	project.Dark = &appearance.ModeTheme{Accent: "#345A8F"}
	if saved, err := projectStore.CompareAndSwap(ctx, revision, revision+1, project); err != nil || !saved {
		t.Fatalf("save project fixture: %v %v", saved, err)
	}
	brand, err := appearance.ReadBrand(ctx)
	if err != nil {
		t.Fatal(err)
	}
	revision, err = strconv.ParseInt(brand.Revision, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	if saved, err := appearance.SaveBrand(ctx, "Ops Console", revision, nil, nil); err != nil || !saved {
		t.Fatalf("save brand fixture: %v %v", saved, err)
	}
	operator := client.WithHeader("X-Test-Subject", "operator")
	operator.PostJSON("/panel/settings/appearance/mode", map[string]string{"mode": "dark"}).AssertOK()
	path := monitorPath + "/" + string(monitorRunID)
	for _, url := range []string{monitorPath, path, path + "/diagnostics"} {
		operator.Get(url).AssertOK().AssertSee(`data-theme-mode="dark"`).AssertSee(`data-palette="emerald"`).
			AssertSee("--flint-custom-accent-dark:#345A8F").AssertSee("Workflows · Ops Console")
	}
}
