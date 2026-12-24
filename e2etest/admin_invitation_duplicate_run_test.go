package e2etest_test

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queue"
	"go.laravel.com/webtest"
	"go.laravel.com/workflow"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	flintadminauth "github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/invitations"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/workflows/admininvite"
)

func TestDuplicateInvitationRunsDoNotDuplicateDeliveryOrAccount(t *testing.T) {
	t.Parallel()
	for _, fixture := range []struct {
		name   string
		driver db.Driver
		env    string
	}{
		{name: "SQLite"},
		{"PostgreSQL", postgres.Driver, "FLINT_TEST_INVITE_DUPLICATE_POSTGRES_URL"},
		{"MySQL", mysql.Driver, "FLINT_TEST_INVITE_DUPLICATE_MYSQL_URL"},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			t.Parallel()
			dsn := os.Getenv(fixture.env)
			if fixture.env != "" && dsn == "" {
				t.Skip("provide an isolated database: " + fixture.env)
			}
			checkDuplicateInvitationRuns(t, fixture.driver, dsn)
		})
	}
}

func checkDuplicateInvitationRuns(t *testing.T, driver db.Driver, dsn string) {
	t.Helper()
	const prefix, email = "dupe_invite_", "duplicate-run@example.test"
	panel := flint.New(flint.Config{BasePath: "/panel"},
		flintadminauth.Module(flintadminauth.Config{
			Invitations: true,
			Security:    flintadminauth.SecurityConfig{Mail: make(accountRecoveryMailbox, 1)},
		}),
		flint.Settings(),
		access.Module(access.Config{Administrators: true}),
	)
	options := appearanceAppOptions(t, panel, prefix)
	env := map[string]string{
		"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4", "QUEUE_CONNECTION": "database", "WORKFLOW_STORE": "database",
	}
	if dsn == "" {
		dsn = "sqlite:" + filepath.Join(t.TempDir(), "invitations.sqlite")
	} else {
		options.Drivers = []db.Driver{driver}
	}
	env["DATABASE_URL"] = dsn
	options.Migrations = []db.Migration{
		{Name: "2026_12_06_100001_create_queue_tables", Run: queue.CreateTables},
		{Name: "2026_12_06_100002_create_workflow_tables", Run: workflow.CreateTables},
	}
	app := laraveltest.New(t, options, laraveltest.Env(env))
	app.Command("migrate --force").AssertSuccessful()
	app.Command("flint:admin:create "+recoveryEmail, laraveltest.Answer("Administrator password", recoveryPassword),
		laraveltest.Answer("Repeat the administrator password", recoveryPassword)).AssertSuccessful()
	ctx := app.Context()
	startInvitationTestAccess(t, ctx, panel)
	owner, err := db.SelectOne[int64](ctx, "SELECT id FROM dupe_invite_admin_accounts WHERE email = ?", recoveryEmail)
	if err != nil {
		t.Fatal(err)
	}
	service := invitations.Service{Prefix: prefix}
	invite, err := service.Issue(ctx, owner, email, "en", "Flint")
	if err != nil {
		t.Fatal(err)
	}
	manager := workflow.From(ctx)
	first := advanceDuplicateInvitationRun(t, ctx, manager, invite)
	queued := requireSingleDuplicateRunMail(t, ctx, prefix)
	ended, err := workflow.Cancel(ctx, first, "simulate a terminal run before the stale recovery caller starts")
	if err != nil || !ended {
		t.Fatalf("cancel first invitation workflow: %v, %v", ended, err)
	}
	// Model the late caller that already observed no run before the first
	// caller started. The native key was released on cancellation.
	second := advanceDuplicateInvitationRun(t, ctx, manager, invite)
	if first == second {
		t.Fatal("fixture did not create two distinct native runs")
	}
	if after := requireSingleDuplicateRunMail(t, ctx, prefix); after != queued {
		t.Fatal("late duplicate run replaced the existing outbox delivery")
	}
	assertDuplicateInvitationAccept(t, app, panel, prefix, invite.ID, email)
}

func requireSingleDuplicateRunMail(t *testing.T, ctx context.Context, prefix string) string {
	t.Helper()
	ids, err := db.Table(prefix+"admin_outbox").WhereEq("event", "admin_invite").Pluck[string](ctx, "id")
	if err != nil || len(ids) != 1 {
		t.Fatalf("invitation has %d outbox deliveries, want one: %v", len(ids), err)
	}
	return ids[0]
}

func advanceDuplicateInvitationRun(
	t *testing.T, ctx context.Context, manager *workflow.Workflows, invite admininvite.Invitation,
) workflow.RunID {
	t.Helper()
	started, err := admininvite.Start(ctx, invite)
	if err != nil || started.Outcome != workflow.StartedNew || started.ID == "" {
		t.Fatalf("start native invitation workflow: %+v, %v", started, err)
	}
	if err := manager.Advance(ctx, started.ID, nil); err != nil {
		t.Fatal(err)
	}
	entries, err := manager.Store().Entries(ctx, started.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name == "queue delivery" && entry.Status == workflow.Completed {
			return started.ID
		}
	}
	t.Fatal("workflow did not reach and complete the delivery step")
	return ""
}

func assertDuplicateInvitationAccept(t *testing.T, app *laraveltest.Client, panel *flint.Panel, prefix, id, email string) {
	t.Helper()
	ctx := app.Context()
	proof, err := adminauth.InvitationProof(panelstore.WithPrefix(ctx, prefix), prefix, id)
	if err != nil {
		t.Fatal(err)
	}
	client := app.Client.WithoutRedirects()
	path := "/panel/auth/invitation/" + id
	accept := func(realProof string) *webtest.Response {
		open := sendAdminCookieRequest(t, client, http.MethodGet, path, nil).AssertOK()
		form := url.Values{
			"_token": {open.Request.Session().Token()}, "proof": {realProof},
			"password": {invitedPassword}, "confirmation": {invitedPassword},
		}
		return sendAdminCookieRequest(t, client, http.MethodPost, path, form, flintWireCookie(t, open))
	}
	accept(strings.Repeat("0", 64)).AssertStatus(http.StatusUnprocessableEntity)
	generation := panel.Access().Status().Generation
	accept(proof).AssertRedirect(inviteLogin)
	accept(proof).AssertStatus(http.StatusUnprocessableEntity)
	accounts, err := db.Table(prefix+"admin_accounts").WhereEq("email", email).Count(ctx)
	if err != nil || accounts != 1 {
		t.Fatalf("invitation created %d accounts, want one: %v", accounts, err)
	}
	waitAccessGeneration(t, panel, generation+1)
	invited := signInForInvitation(t, client, email, invitedPassword)
	sendAdminCookieRequest(t, client, http.MethodGet, "/panel", nil, invited).AssertOK()
	sendAdminCookieRequest(t, client, http.MethodGet, inviteSettings, nil, invited).AssertStatus(http.StatusForbidden)
}
