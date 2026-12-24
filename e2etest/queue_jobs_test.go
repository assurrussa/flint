package e2etest_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queue"
	"go.laravel.com/schema"
	"go.laravel.com/workflow"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/monitor"
)

func TestQueueJobControl(t *testing.T) {
	t.Parallel()
	t.Run("SQLite", func(t *testing.T) {
		t.Parallel()
		checkQueueJobControl(t, nil, "")
	})
	for _, f := range []struct {
		name, env string
		driver    db.Driver
	}{
		{"PostgreSQL", "FLINT_TEST_QUEUE_CONTROL_POSTGRES_URL", postgres.Driver},
		{"MySQL", "FLINT_TEST_QUEUE_CONTROL_MYSQL_URL", mysql.Driver},
	} {
		t.Run(f.name, func(t *testing.T) {
			t.Parallel()
			dsn := os.Getenv(f.env)
			if dsn == "" {
				t.Skip("requires a disposable database")
			}
			checkQueueJobControl(t, f.driver, dsn)
		})
	}
}

func checkQueueJobControl(t *testing.T, driver db.Driver, dsn string) {
	t.Helper()
	app, panel := newQueueControlApp(t, driver, dsn)
	ctx := app.Context()
	now := time.Now().UTC()
	store := workflow.From(ctx).Store()
	completed := createQueueControlRun(t, app, "test.visible", true)
	active := createQueueControlRun(t, app, "test.visible", false)
	invisible := createQueueControlRun(t, app, "test.secret", true)
	type ref struct {
		id           int64
		confirmation string
	}
	add := func(run, que, extra string, reserved *time.Time) ref {
		uid := queue.NewID()
		payload := fmt.Sprintf(`{"version":1,"id":%q,"job":"laravel.workflow.advance",`+
			`"data":{"run_id":%q},"context":{"secret":"private-args"}%s}`, uid, run, extra)
		id, err := db.Table("control_jobs").InsertGetID(ctx, db.Values{
			"queue": que, "payload": payload, "attempts": 0, "available_at": now.Add(time.Hour),
			"created_at": now, "reserved_at": reserved,
		})
		if err != nil {
			t.Fatal(err)
		}
		return ref{id, uid}
	}
	valid := add(completed, "default", "", nil)
	armed := add(active, "default", "", nil)
	hidden := add(invisible, "default", "", nil)
	reserved := add(completed, "default", "", &now)
	chain := add(completed, "default", `,"batch":"somebatch"`, nil)
	other := add(completed, "other", "", nil)
	const jobs = "/panel/queues/0/jobs"
	client := app.Client.WithoutRedirects()
	owner := signInForInvitation(t, client, recoveryEmail, recoveryPassword)
	guest := sendAdminCookieRequest(t, client, http.MethodGet, jobs, nil)
	guest.AssertStatus(http.StatusFound)
	ordinary := signInForInvitation(t, client, "member@queue.test", recoveryPassword)
	page := sendAdminCookieRequest(t, client, http.MethodGet, jobs, nil, owner).AssertOK().
		AssertSee("Workflow wake-up").
		AssertSee("Visible workflow").
		AssertSee(valid.confirmation).
		AssertDontSee("private-args").
		AssertDontSee(invisible).
		AssertDontSee(armed.confirmation).
		AssertDontSee(reserved.confirmation).
		AssertDontSee(chain.confirmation).
		AssertDontSee(other.confirmation)
	sendAdminCookieRequest(t, client, http.MethodGet, "/panel/queues/1/jobs", nil, owner).AssertStatus(http.StatusNotFound)
	token := page.Request.Session().Token()
	post := func(rec ref, confirm string, cookie *http.Cookie, csrf string, status int) {
		path := jobs + "/" + strconv.FormatInt(rec.id, 10) + "/remove"
		form := url.Values{"confirmation": {confirm}, "_token": {csrf}}
		sendAdminCookieRequest(t, client, http.MethodPost, path, form, cookie).AssertStatus(status)
	}
	grantQueueReader(t, app, panel, owner, token)
	ordinaryPage := sendAdminCookieRequest(t, client, http.MethodGet, jobs, nil, ordinary).AssertOK().
		AssertSee("Workflow wake-up").
		AssertDontSee(valid.confirmation).
		AssertDontSee("/remove").
		AssertDontSee(completed)
	post(valid, valid.confirmation, ordinary, ordinaryPage.Request.Session().Token(), http.StatusForbidden)
	post(valid, "", owner, token, http.StatusUnprocessableEntity)
	post(valid, queue.NewID(), owner, token, http.StatusConflict)
	for _, bad := range []ref{armed, hidden, reserved, chain, other} {
		post(bad, bad.confirmation, owner, token, http.StatusConflict)
	}
	// Lose an audit write after the DELETE: the transaction must preserve the row.
	if err := schema.Rename(ctx, "jobctrl_admin_audit", "unavailable_audit"); err != nil {
		t.Fatal(err)
	}
	post(valid, valid.confirmation, owner, token, http.StatusServiceUnavailable)
	if err := schema.Rename(ctx, "unavailable_audit", "jobctrl_admin_audit"); err != nil {
		t.Fatal(err)
	}
	// A worker takes a formerly offered wake. Removal must not touch its reservation.
	racing := add(completed, "default", "", nil)
	if _, err := db.Table("control_jobs").WhereEq("id", racing.id).Update(ctx, db.Values{"available_at": now}); err != nil {
		t.Fatal(err)
	}
	worker := queue.NewDatabaseDriver(db.From(ctx), "control_jobs")
	lease, err := worker.Reserve(ctx, []string{"default"})
	if err != nil || lease == nil {
		t.Fatalf("worker reserve: %v", err)
	}
	post(racing, racing.confirmation, owner, token, http.StatusConflict)
	if deleted, err := lease.Delete(ctx); err != nil || !deleted {
		t.Fatalf("worker claim lost: deleted=%v error=%v", deleted, err)
	}
	post(valid, valid.confirmation, owner, token, http.StatusSeeOther)
	post(valid, valid.confirmation, owner, token, http.StatusConflict)
	n, err := db.Table("jobctrl_admin_audit").WhereEq("action", "queue.remove.completed-wake").
		WhereEq("outcome", valid.confirmation).Count(ctx)
	if err != nil || n != 1 {
		t.Fatalf("audit count=%d err=%v", n, err)
	}
	kept, err := db.Table("control_jobs").Count(ctx)
	if err != nil || kept != 5 {
		t.Fatalf("retained %d jobs: %v", kept, err)
	}
	r, ok, err := store.Find(ctx, workflow.RunID(completed))
	if err != nil || !ok || r.Status != workflow.Completed {
		t.Fatalf("completed run changed: %v %v", ok, err)
	}
	// Simulate a stale RCU grant after an ownership revocation. The GET still
	// offers the action, but the authoritative owner row inside the POST tx wins.
	stale := add(completed, "default", "", nil)
	if _, err := db.Table("jobctrl_admin_owners").Where("account_id", ">", 0).Delete(ctx); err != nil {
		t.Fatal(err)
	}
	sendAdminCookieRequest(t, client, http.MethodGet, jobs, nil, owner).AssertOK().AssertSee(stale.confirmation)
	post(stale, stale.confirmation, owner, token, http.StatusForbidden)
	kept, err = db.Table("control_jobs").WhereEq("id", stale.id).Count(ctx)
	if err != nil || kept != 1 {
		t.Fatalf("stale owner changed job: %d %v", kept, err)
	}
	// More than one page; malformed, oversized, foreign and unsupported payloads never leak.
	for i := 0; i < 50; i++ {
		if err := db.Table("control_jobs").Insert(ctx, db.Values{
			"queue": "default", "payload": strings.Repeat("private-", 1100),
			"available_at": now, "created_at": now, "attempts": 0,
		}); err != nil {
			t.Fatal(err)
		}
	}
	sendAdminCookieRequest(t, client, http.MethodGet, jobs, nil, owner).AssertOK().
		AssertSee("Next page").
		AssertDontSee("private-")
}

func grantQueueReader(
	t *testing.T, app *laraveltest.Client, flintPanel *flint.Panel, owner *http.Cookie, token string,
) {
	t.Helper()
	client := app.Client.WithoutRedirects()
	operatorID, err := db.SelectOne[int64](app.Context(),
		"SELECT id FROM jobctrl_admin_accounts WHERE email = ?", "member@queue.test")
	if err != nil {
		t.Fatal(err)
	}
	operator := flint.Principal{Namespace: "flint-admin", Subject: strconv.FormatInt(operatorID, 10)}
	changes := []access.Change{
		{Operation: access.AddMember, Principal: operator},
		{Operation: access.CreateRole, Role: access.Role{
			ID: "queue-reader", Name: "Queue reader", Permissions: []string{monitor.QueuesView},
		}},
		{Operation: access.AssignRole, Assignment: access.Assignment{Principal: operator, RoleID: "queue-reader"}},
	}
	getCatalogue := httptest.NewRequestWithContext(t.Context(), http.MethodGet, recoveryOrigin+"/panel/access", nil)
	getCatalogue.Header.Set("Accept", "application/json")
	getCatalogue.AddCookie(owner)
	catalogue := client.Do(getCatalogue).AssertOK()
	var current struct {
		Snapshot struct {
			Generation uint64 `json:"generation,string"`
		} `json:"snapshot"`
	}
	if err := json.Unmarshal([]byte(catalogue.Body), &current); err != nil {
		t.Fatal(err)
	}
	for offset, change := range changes {
		change.ExpectedGeneration = current.Snapshot.Generation + uint64(offset)
		payload, err := json.Marshal(change)
		if err != nil {
			t.Fatal(err)
		}
		request := httptest.NewRequestWithContext(t.Context(), http.MethodPost,
			recoveryOrigin+"/panel/access", bytes.NewReader(payload))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Accept", "application/json")
		request.Header.Set("X-CSRF-Token", token)
		request.AddCookie(owner)
		client.Do(request).AssertOK()
	}
	deadline := time.Now().Add(3 * time.Second)
	for flintPanel.Access().Status().Generation < current.Snapshot.Generation+uint64(len(changes)) {
		if time.Now().After(deadline) {
			t.Fatal("queue reader grant did not reach the panel")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func newQueueControlApp(t *testing.T, driver db.Driver, dsn string) (*laraveltest.Client, *flint.Panel) {
	t.Helper()
	cfg := monitor.WorkflowConfig{Scenarios: map[string]monitor.WorkflowScenario{
		"test.visible": {Title: "Visible workflow"},
	}}
	panel := flint.New(
		flint.Config{BasePath: "/panel"},
		adminauth.Module(),
		flint.Settings(), access.Module(access.Config{Administrators: true}), monitor.Workflows(cfg),
		monitor.Queues(monitor.QueueOptions{
			Targets: []monitor.QueueTarget{
				{Title: "Current queue", DatabaseJobs: true, Workflows: &cfg},
				{Title: "Sync", Connection: "sync", DatabaseJobs: true},
			},
		}),
	)
	opts := appearanceAppOptions(t, panel, "jobctrl_")
	env := map[string]string{
		"APP_URL": recoveryOrigin, "DB_MAX_CONNECTIONS": "1", "BCRYPT_ROUNDS": "4", "QUEUE_CONNECTION": "database",
		"DB_QUEUE_TABLE": "control_jobs", "WORKFLOW_STORE": "database",
	}
	if dsn == "" {
		dsn = "sqlite:" + filepath.Join(t.TempDir(), "queue.sqlite")
	} else {
		opts.Drivers = []db.Driver{driver}
		env["DB_MAX_CONNECTIONS"] = "3"
	}
	env["DATABASE_URL"] = dsn
	opts.Migrations = []db.Migration{
		{Name: "2026_12_08_142001_jobctrl_jobs", Run: queue.CreateTables},
		{Name: "2026_12_08_142002_jobctrl_runs", Run: workflow.CreateTables},
	}
	app := laraveltest.New(t, opts, laraveltest.Env(env))
	app.Command("migrate --force").AssertSuccessful()
	for _, email := range []string{recoveryEmail, "member@queue.test"} {
		app.Command("flint:admin:create "+email,
			laraveltest.Answer("Administrator password", recoveryPassword),
			laraveltest.Answer("Repeat the administrator password", recoveryPassword)).AssertSuccessful()
	}
	if err := panel.Access().Start(app.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)
	return app, panel
}

func createQueueControlRun(t *testing.T, app *laraveltest.Client, name string, complete bool) string {
	t.Helper()
	ctx := app.Context()
	now := time.Now().UTC()
	store := workflow.From(ctx).Store()

	id := workflow.RunID(queue.NewID())
	_, err := store.Create(ctx, workflow.NewRun{
		ID: id, Workflow: name, Connection: "database", Queue: "default", CreatedAt: now, WakeAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if complete {
		claim, e := store.Claim(ctx, id, time.Minute)
		if e != nil {
			t.Fatal(e)
		}
		if e = store.Release(ctx, id, claim.Lease, workflow.Outcome{Status: workflow.Completed, Output: "null"}, now); e != nil {
			t.Fatal(e)
		}
	}
	return string(id)
}
