package e2etest_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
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
	"github.com/assurrussa/flint/authmail"
	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/invitations"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/workflows/admininvite"
)

const (
	inviteLogin     = "/panel/login"
	inviteSettings  = "/panel/settings/admin-invitations"
	invitePage      = "Flint/Settings/AdminInvitations"
	invitedAddress  = "invited@example.test"
	invitedPassword = "a wholly different test password"
)

func TestAdministratorInvitationHTTP(t *testing.T) {
	for _, entry := range []struct {
		name   string
		driver db.Driver
		env    string
	}{
		{name: "SQLite"},
		{"PostgreSQL", postgres.Driver, "FLINT_TEST_INVITE_POSTGRES_URL"},
		{"MySQL", mysql.Driver, "FLINT_TEST_INVITE_MYSQL_URL"},
	} {
		t.Run(entry.name, func(t *testing.T) {
			dsn := os.Getenv(entry.env)
			if entry.env != "" && dsn == "" {
				t.Skip("provide an isolated database: " + entry.env)
			}
			checkInvitationHTTP(t, entry.driver, dsn)
		})
	}
}

func TestInvitationRecoveryIsolation(t *testing.T) {
	panel := flint.New(flint.Config{BasePath: "/panel"},
		flintadminauth.Module(flintadminauth.Config{
			Invitations: true,
			Security:    flintadminauth.SecurityConfig{Mail: make(accountRecoveryMailbox, 1)},
		}),
		flint.Settings(), access.Module(access.Config{Administrators: true}),
	)
	options := appearanceAppOptions(t, panel, "isolate_")
	// Run a second command synchronously during the first recovery query.
	// This keeps the overlap deterministic without depending on a cache key.
	var overlap func()
	options.QueryListener = func(_ context.Context, q db.ExecutedQuery) {
		if overlap != nil && strings.Contains(q.SQL, "isolate_admin_invites") {
			run := overlap
			overlap = nil
			run()
		}
	}
	app := laraveltest.New(t, options, laraveltest.Env(map[string]string{
		"APP_URL": recoveryOrigin, "QUEUE_CONNECTION": "database", "WORKFLOW_STORE": "database", "CACHE_STORE": "memory",
	}))
	app.Command("migrate --force").AssertSuccessful()
	const command = "flint:invitations:recover --isolated=12"
	overlap = func() { app.Command(command).AssertExitCode(12).AssertOutputContains("already running") }
	app.Command(command).AssertSuccessful()
	if overlap != nil {
		t.Fatal("recovery did not query the invitation table")
	}
	app.Command(command).AssertSuccessful()
}

func startInvitationTestAccess(t *testing.T, ctx context.Context, panel *flint.Panel) {
	t.Helper()
	if err := panel.Access().Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)

	ready, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := panel.Access().WaitReady(ready); err != nil {
		t.Fatalf("invitation fixture access did not become ready: %v (last load error: %s)", err, panel.Access().Status().LastError)
	}
}

func checkInvitationHTTP(t *testing.T, driver db.Driver, dsn string) {
	t.Helper()
	mailbox := make(accountRecoveryMailbox, 8)
	panel := flint.New(flint.Config{BasePath: "/panel"},
		flintadminauth.Module(flintadminauth.Config{
			Invitations: true,
			Security:    flintadminauth.SecurityConfig{Mail: mailbox},
		}),
		flint.Settings(), flint.PersonalTheme(), access.Module(access.Config{Administrators: true}), flint.Breadcrumbs(),
	)
	options := appearanceAppOptions(t, panel, "http_invite_")
	env := map[string]string{
		"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4", "QUEUE_CONNECTION": "database", "WORKFLOW_STORE": "database",
	}
	if dsn == "" {
		env["DATABASE_URL"] = "sqlite:" + filepath.Join(t.TempDir(), "invitations.sqlite")
	} else {
		options.Drivers = []db.Driver{driver}
		env["DATABASE_URL"] = dsn
	}
	options.Migrations = []db.Migration{
		{Name: "2026_12_06_100001_create_queue_tables", Run: queue.CreateTables},
		{Name: "2026_12_06_100002_create_workflow_tables", Run: workflow.CreateTables},
	}
	app := laraveltest.New(t, options, laraveltest.Env(env))
	app.Command("migrate --force").AssertSuccessful()
	app.Command("flint:admin:create "+recoveryEmail, laraveltest.Answer("Administrator password", recoveryPassword),
		laraveltest.Answer("Repeat the administrator password", recoveryPassword)).AssertSuccessful()
	startInvitationTestAccess(t, app.Context(), panel)
	client := app.Client.WithoutRedirects()
	sendAdminCookieRequest(t, client, http.MethodGet, inviteSettings, nil).
		AssertRedirect(inviteLogin + "?return_to=" + url.QueryEscape(inviteSettings))
	owner := signInForInvitation(t, client, recoveryEmail, recoveryPassword)
	sendAdminCookieRequest(t, client, http.MethodGet, "/panel/access/administrators", nil, owner).AssertOK().
		AssertInertia("Flint/Access/AdministratorGrid").AssertProp("titleAction.url", inviteSettings)
	settings := sendAdminCookieRequest(t, client, http.MethodGet, "/panel/settings/interface", nil, owner).AssertOK()
	if !strings.Contains(settings.Body, inviteSettings) {
		t.Fatal("settings does not link to the invitation form")
	}
	page := sendAdminCookieRequest(t, client, http.MethodGet, inviteSettings, nil, owner).AssertOK()
	page.AssertInertia(invitePage).AssertProp("invitationSettings.action", inviteSettings).
		AssertProp("invitationSettings.recovery", false).
		AssertProp("invitationSettings.back", "/panel/access/administrators").
		AssertProp("invitationSettings.backLabel", "Back to administrators").
		AssertProp("breadcrumbs.2.url", "/panel/access/administrators").
		AssertProp("breadcrumbs.3.title", "Invite an administrator").
		AssertProp("activeUrl", inviteSettings)
	inertiaClient := client.WithHeader("X-Inertia", "true")
	invalid := url.Values{"email": {"invalid"}, "_token": {page.Request.Session().Token()}}
	sendAdminCookieRequest(t, inertiaClient, http.MethodPost, inviteSettings, invalid, owner).
		AssertStatus(http.StatusSeeOther).AssertRedirect(inviteSettings)
	sendAdminCookieRequest(t, client, http.MethodGet, inviteSettings, nil, owner).AssertOK().
		AssertFlash("invitationFeedback", "Enter a valid email address.")
	form := url.Values{"email": {"Invited@Example.Test"}, "_token": {page.Request.Session().Token()}}
	sendAdminCookieRequest(t, inertiaClient, http.MethodPost, inviteSettings, form, owner).
		AssertStatus(http.StatusSeeOther).AssertRedirect(inviteSettings)
	sendAdminCookieRequest(t, client, http.MethodGet, inviteSettings, nil, owner).AssertOK().
		AssertFlash("invitationFeedback", "Invitation saved for email delivery.")
	sendAdminCookieRequest(t, client, http.MethodPost, inviteSettings, form, owner).AssertStatus(http.StatusConflict)
	sendAdminCookieRequest(t, inertiaClient, http.MethodPost, inviteSettings, form, owner).
		AssertStatus(http.StatusSeeOther).AssertRedirect(inviteSettings)
	sendAdminCookieRequest(t, client, http.MethodGet, inviteSettings, nil, owner).AssertOK().
		AssertFlash("invitationFeedback", "This address already has an account or pending invitation.")
	sendAdminCookieRequest(t, client, http.MethodGet, inviteSettings, nil, owner).AssertOK().
		AssertFlashMissing("invitationFeedback")
	app.Command("queue:work --stop-when-empty --max-time=5").AssertSuccessful()
	queued := checkDisabledInvitationMail(t, options, env, app)

	ctx, cancel := context.WithCancel(app.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = panel.Auth().RunMail(ctx)
	}()
	t.Cleanup(func() { cancel(); <-done })
	message := mailbox.requireEvent(t, "admin_invite")
	if message.ID != queued.ID || message.ExpiresAt.Unix() != queued.ExpiresAt ||
		message.To != invitedAddress || !message.Secret || !strings.Contains(message.HTML, "<a ") {
		t.Fatal("invitation did not use confidential delivery with a link")
	}
	link := capturedInvitationLink(t, message)
	checkInvitationResend(t, app, owner, mailbox, message)
	accept := sendAdminCookieRequest(t, client, http.MethodGet, link.Path, nil).AssertOK()
	accept.AssertHeader("Cache-Control", "private, no-store").AssertInertia("Flint/Guest")
	guest := flintWireCookie(t, accept)
	confirm := url.Values{
		"_token": {accept.Request.Session().Token()}, "password": {invitedPassword}, "confirmation": {invitedPassword},
		"proof": {strings.Repeat("0", 64)}, "email": {recoveryEmail}, "owner": {"true"},
	}
	sendAdminCookieRequest(t, client, http.MethodPost, link.Path, confirm, guest).AssertStatus(http.StatusUnprocessableEntity)
	confirm.Del("_token")
	sendAdminCookieRequest(t, client, http.MethodPost, link.Path, confirm, guest).AssertStatus(419)
	confirm.Set("_token", accept.Request.Session().Token())
	proof := strings.TrimPrefix(link.Fragment, "proof=")
	confirm.Set("proof", proof)
	confirm.Set("confirmation", "mistyped")
	retry := sendAdminCookieRequest(t, client, http.MethodPost, link.Path, confirm, guest).
		AssertStatus(http.StatusUnprocessableEntity).AssertInertia("Flint/Guest")
	if !strings.Contains(retry.Body, proof) || strings.Contains(guestInertiaPayload(t, retry.Body), proof) {
		t.Fatal("invitation retry must keep the proof in the native form only")
	}
	confirm.Set("confirmation", invitedPassword)
	generation := panel.Access().Status().Generation
	sendAdminCookieRequest(t, client, http.MethodPost, link.Path, confirm, guest).AssertRedirect(inviteLogin)
	// Acceptance itself has not authenticated the browser.
	sendAdminCookieRequest(t, client, http.MethodGet, "/panel", nil, guest).AssertRedirect(inviteLogin)
	second := sendAdminCookieRequest(t, client, http.MethodGet, link.Path, nil).AssertOK()
	confirm.Set("_token", second.Request.Session().Token())
	sendAdminCookieRequest(t, client, http.MethodPost, link.Path, confirm, flintWireCookie(t, second)).
		AssertStatus(http.StatusUnprocessableEntity)
	deadline := time.Now().Add(3 * time.Second)
	for panel.Access().Status().Generation <= generation {
		if time.Now().After(deadline) {
			t.Fatal("accepted account did not refresh RBAC")
		}
		time.Sleep(10 * time.Millisecond)
	}
	verified, err := db.Table("http_invite_admin_accounts").WhereEq("email", invitedAddress).
		WhereEq("verified_email", invitedAddress).Exists(app.Context())
	if err != nil || !verified {
		t.Fatal("invited address unverified", err)
	}
	account := signInForInvitation(t, client, invitedAddress, invitedPassword)
	sendAdminCookieRequest(t, client, http.MethodGet, "/panel", nil, account).AssertOK()
	sendAdminCookieRequest(t, client, http.MethodGet, inviteSettings, nil, account).AssertStatus(http.StatusForbidden)
	page = sendAdminCookieRequest(t, client, http.MethodGet, "/panel", nil, account).AssertOK()
	resendForm := url.Values{"id": {"unavailable"}, "_token": {page.Request.Session().Token()}}
	sendAdminCookieRequest(t, client, http.MethodPost, inviteSettings+"/resend", resendForm, account).
		AssertStatus(http.StatusForbidden)
	normalSettings := sendAdminCookieRequest(t, client, http.MethodGet, "/panel/settings/interface", nil, account).AssertOK()
	if strings.Contains(normalSettings.Body, inviteSettings) {
		t.Fatal("ordinary invited account sees the invitation form")
	}
	t.Run("manual_recovery_single_connection", func(t *testing.T) {
		// Migrations require a second connection for their lock. Limit the
		// actual application's writer only after migrations have finished.
		pool := db.From(app.Context()).Writer().Pool()
		previous := pool.Stats().MaxOpenConnections
		pool.SetMaxOpenConns(1)
		t.Cleanup(func() { pool.SetMaxOpenConns(previous) })
		checkManualInvitationRecovery(t, app, panel, owner, account)
	})
	t.Run("resend_history_get", func(t *testing.T) {
		const route = inviteSettings + "/resend"
		sendAdminCookieRequest(t, client, http.MethodGet, route, nil).AssertRedirect(inviteLogin)
		sendAdminCookieRequest(t, client, http.MethodGet, route, nil, account).AssertStatus(http.StatusForbidden)
		sendAdminCookieRequest(t, client, http.MethodGet, route, nil, owner).
			AssertStatus(http.StatusSeeOther).AssertRedirect(inviteSettings)
	})
	checkInvitationEnqueueGap(t, app, options, env)
	checkInvitationExpiryAndRecovery(t, app, mailbox)
	checkRecoveryHistoryCutoffDoesNotStarveRecentInvitations(t, app)
	checkInvitedAccountMFA(t, options, env)
}

func checkManualInvitationRecovery(t *testing.T, app *laraveltest.Client, flintPanel *flint.Panel, owner, ordinary *http.Cookie) {
	t.Helper()
	const path = inviteSettings + "/recovery"
	ctx := app.Context()
	actor, err := db.SelectOne[int64](ctx, "SELECT id FROM http_invite_admin_accounts WHERE email = ?", recoveryEmail)
	if err != nil {
		t.Fatal(err)
	}
	service := invitations.Service{Prefix: "http_invite_"}
	issue := func(email string) admininvite.Invitation {
		value, err := service.Issue(ctx, actor, email, "en", "Flint")
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	const missingEmail = "manual-missing@example.test"
	const terminalEmail = "manual-existing-cancelled@example.test"
	const expiredEmail = "manual-expired@example.test"
	missing, terminal, expired := issue(missingEmail), issue(terminalEmail), issue(expiredEmail)
	// A native run was saved, but the process did not mark dispatch as completed.
	run, err := admininvite.Start(ctx, terminal)
	if err != nil {
		t.Fatal(err)
	}
	// Predating the recovery feature: no opaque journal attribute exists.
	if _, err := db.Table("workflow_attributes").WhereEq("run_id", string(run.ID)).Delete(ctx); err != nil {
		t.Fatal(err)
	}
	cancelled, err := workflow.Cancel(ctx, run.ID, "private workflow failure")
	if err != nil || !cancelled {
		t.Fatalf("cancel fixture run: %v", err)
	}
	if _, err := db.Table("http_invite_admin_invites").WhereEq("id", expired.ID).
		Update(ctx, db.Values{"expires_at": time.Now().Unix() - 1}); err != nil {
		t.Fatal(err)
	}
	client := app.Client.WithoutRedirects()
	sendAdminCookieRequest(t, client, http.MethodGet, path, nil).
		AssertRedirect(inviteLogin + "?return_to=" + url.QueryEscape(path))
	sendAdminCookieRequest(t, client, http.MethodGet, path, nil, ordinary).AssertStatus(http.StatusForbidden)
	ordinaryPage := sendAdminCookieRequest(t, client, http.MethodGet, "/panel/settings/interface", nil, ordinary).AssertOK()
	sendAdminCookieRequest(t, client, http.MethodPost, path,
		url.Values{"id": {missing.ID}, "_token": {ordinaryPage.Request.Session().Token()}}, ordinary).AssertStatus(http.StatusForbidden)
	page := sendAdminCookieRequest(t, client, http.MethodGet, path, nil, owner).AssertOK()
	page.AssertInertia(invitePage).AssertProp("invitationSettings.recovery", true).
		AssertProp("invitationSettings.rowAction", path).
		AssertProp("breadcrumbs.1.url", "/panel/settings").
		AssertProp("breadcrumbs.2.title", "Recover invitation workflows").
		AssertProp("invitationSettings.back", "/panel/settings")
	if !strings.Contains(page.Body, missingEmail) {
		t.Fatal("owner did not see the persisted invitation missing a run")
	}
	for _, hidden := range []string{terminalEmail, expiredEmail, "private workflow failure", "name=\"proof\""} {
		if strings.Contains(page.Body, hidden) {
			t.Fatalf("recovery page unexpectedly exposes %q", hidden)
		}
	}
	operatorID := grantInvitationRecovery(t, app, flintPanel, owner, page.Request.Session().Token())
	sendAdminCookieRequest(t, client, http.MethodGet, inviteSettings, nil, ordinary).AssertStatus(http.StatusForbidden)
	page = sendAdminCookieRequest(t, client, http.MethodGet, path, nil, ordinary).AssertOK()
	if !strings.Contains(page.Body, missingEmail) {
		t.Fatal("dedicated permission did not permit recovery")
	}
	form := url.Values{"id": {missing.ID}}
	sendAdminCookieRequest(t, client, http.MethodPost, path, form, ordinary).AssertStatus(419)
	form.Set("_token", page.Request.Session().Token())
	for _, id := range []string{terminal.ID, expired.ID, strings.Repeat("0", 32)} {
		form.Set("id", id)
		sendAdminCookieRequest(t, client, http.MethodPost, path, form, ordinary).AssertStatus(http.StatusConflict)
	}
	form.Set("id", missing.ID)
	inertiaClient := client.WithHeader("X-Inertia", "true")
	logPath := captureInvitationRecoveryLog(t, func() {
		sendAdminCookieRequest(t, inertiaClient, http.MethodPost, path, form, ordinary).
			AssertStatus(http.StatusSeeOther).AssertRedirect(path)
	})
	after := sendAdminCookieRequest(t, client, http.MethodGet, path, nil, ordinary).AssertOK()
	after.AssertFlash("invitationFeedback", "Invitation workflow recovery requested.")
	sendAdminCookieRequest(t, client, http.MethodPost, path, form, ordinary).AssertStatus(http.StatusConflict)
	sendAdminCookieRequest(t, inertiaClient, http.MethodPost, path, form, ordinary).
		AssertStatus(http.StatusSeeOther).AssertRedirect(path)
	sendAdminCookieRequest(t, client, http.MethodGet, path, nil, ordinary).AssertOK().
		AssertFlash("invitationFeedback", "This invitation is no longer available for recovery.")
	if strings.Contains(after.Body, missingEmail) {
		t.Fatal("recovered invitation is still offered")
	}
	count, err := db.Table("http_invite_admin_invites").WhereEq("email", missingEmail).Count(ctx)
	if err != nil || count != 1 {
		t.Fatalf("expected original invitation only, got %d: %v", count, err)
	}
	count, err = db.Table("http_invite_admin_audit").WhereEq("action", "admin.invite.recover").
		WhereEq("account_id", operatorID).WhereEq("outcome", "requested").Count(ctx)
	if err != nil || count != 1 {
		t.Fatalf("expected one audited request, got %d: %v", count, err)
	}
	auditOperation, err := db.Table("http_invite_admin_audit").WhereEq("action", "admin.invite.recover").
		WhereEq("account_id", operatorID).First[struct{ Operation string }](ctx)
	if err != nil {
		t.Fatal(err)
	}
	logBytes, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	logBody := string(logBytes)
	if !strings.Contains(logBody, missing.ID) || !strings.Contains(logBody, auditOperation.Operation) ||
		strings.Contains(logBody, missingEmail) {
		t.Fatal("manual recovery audit did not safely correlate the target")
	}
	cancelManualRecoveryFixture(t, ctx, missing.ID)
}

func cancelManualRecoveryFixture(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	// Cancel the fixture only; the existing expiry/recovery test expects its own email.
	runs, err := workflow.From(ctx).Store().List(ctx, workflow.Filter{Workflow: "flint.admin-invitation.v1", Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, run := range runs {
		if !strings.Contains(run.Input, id) {
			continue
		}
		n++
		if _, err := workflow.Cancel(ctx, run.ID, "cleanup fixture"); err != nil {
			t.Fatal(err)
		}
	}
	if n != 1 {
		t.Fatalf("expected exactly one native run for invitation, got %d", n)
	}
}

func captureInvitationRecoveryLog(t *testing.T, run func()) string {
	t.Helper()
	file, err := os.CreateTemp(t.TempDir(), "invitation-audit")
	if err != nil {
		t.Fatal(err)
	}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(file, nil)))
	defer func() {
		slog.SetDefault(previous)
		if err := file.Close(); err != nil {
			t.Error(err)
		}
	}()
	run()
	return file.Name()
}

func checkRecoveryHistoryCutoffDoesNotStarveRecentInvitations(t *testing.T, app *laraveltest.Client) {
	t.Helper()
	ctx := app.Context()
	service := invitations.Service{Prefix: "http_invite_"}
	actor, err := db.SelectOne[int64](ctx, "SELECT id FROM http_invite_admin_accounts WHERE email = ?", recoveryEmail)
	if err != nil {
		t.Fatal(err)
	}
	const n = 55
	now := time.Now()
	// Insert candidates older than the bounded history, simulating stored
	// invitations whose historic workflows cannot safely be ruled out.
	err = db.Transaction(ctx, func(ctx context.Context) error {
		for i := range n {
			if err := db.Table("http_invite_admin_invites").Insert(ctx, db.Values{
				"id": fmt.Sprintf("b%031x", i), "email": fmt.Sprintf("old-%d@example.test", i),
				"language": "en", "brand": "Flint", "owner_id": actor, "expires_at": now.Add(time.Hour).Unix(),
				"status": "pending", "delivery_id": "", "started": false,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	labelled, err := service.Issue(ctx, actor, "old-labelled@example.test", "en", "Flint")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := admininvite.Start(ctx, labelled); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("http_invite_admin_invites").WhereEq("id", labelled.ID).
		Update(ctx, db.Values{"expires_at": now.Add(2 * time.Hour).Unix()}); err != nil {
		t.Fatal(err)
	}
	// The native journal is bound to its own writer. Seed it outside the
	// invitation transaction, just like the actual dispatch path.
	for i := range 500 {
		_, err := workflow.From(ctx).Store().Create(ctx, workflow.NewRun{
			ID: workflow.RunID(fmt.Sprintf("b%035x", i)), Workflow: "flint.admin-invitation.v1",
			Input: fmt.Sprintf(`{"id":"b%031x"}`, 1000+i), Context: "{}", Connection: "database", Queue: "default",
			CreatedAt: now.Add(-time.Hour), WakeAt: now.Add(time.Hour),
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	target, err := service.Issue(ctx, actor, "new-after-cutoff@example.test", "en", "Flint")
	if err != nil {
		t.Fatal(err)
	}
	list, err := service.RecoveryCandidates(ctx)
	if err != nil || len(list) != 1 || list[0].ID != target.ID {
		t.Fatalf("new candidate was starved or an old candidate leaked: %+v, %v", list, err)
	}
	app.Command("flint:invitations:recover").AssertSuccessful()
	row, err := db.Table("http_invite_admin_invites").WhereEq("id", target.ID).First[invitations.Record](ctx)
	if err != nil || !row.Started {
		t.Fatalf("old candidates blocked a safely dispatchable invitation: %v", err)
	}
	oldRow, err := db.Table("http_invite_admin_invites").WhereEq("id", labelled.ID).First[invitations.Record](ctx)
	if err != nil || !oldRow.Started {
		t.Fatalf("older labelled run was not recognized by exact lookup: %v", err)
	}
}

func grantInvitationRecovery(
	t *testing.T, app *laraveltest.Client, flintPanel *flint.Panel, owner *http.Cookie, token string,
) int64 {
	t.Helper()
	client := app.Client.WithoutRedirects()
	operatorID, err := db.SelectOne[int64](app.Context(),
		"SELECT id FROM http_invite_admin_accounts WHERE email = ?", invitedAddress)
	if err != nil {
		t.Fatal(err)
	}
	operator := flint.Principal{Namespace: panel.AdminNamespace, Subject: strconv.FormatInt(operatorID, 10)}
	changes := []access.Change{
		{Operation: access.CreateRole, Role: access.Role{
			ID: "invite-operator", Name: "Invitation operator", Permissions: []string{flintadminauth.InvitationsRecover},
		}},
		{Operation: access.AssignRole, Assignment: access.Assignment{Principal: operator, RoleID: "invite-operator"}},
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
			t.Fatal("assigned recovery capability did not reach the panel")
		}
		time.Sleep(10 * time.Millisecond)
	}
	return operatorID
}

func checkInvitationEnqueueGap(t *testing.T, app *laraveltest.Client, options laravel.Options, env map[string]string) {
	t.Helper()
	normal := app.Context()
	actor, err := db.SelectOne[int64](normal, "SELECT id FROM http_invite_admin_accounts WHERE email = ?", recoveryEmail)
	if err != nil {
		t.Fatal(err)
	}
	service := invitations.Service{Prefix: "http_invite_"}
	saved, err := service.Issue(normal, actor, "enqueue-gap@example.test", "en", "Flint")
	if err != nil {
		t.Fatal(err)
	}
	broken := flint.New(flint.Config{BasePath: "/panel"},
		flintadminauth.Module(flintadminauth.Config{
			Invitations: true,
			Security:    flintadminauth.SecurityConfig{Mail: make(accountRecoveryMailbox, 1)},
		}),
		flint.Settings(), flint.PersonalTheme(), access.Module(access.Config{Administrators: true}),
	)
	options.Packages = []laravel.Package{broken}
	badEnv := make(map[string]string, len(env)+1)
	for key, value := range env {
		badEnv[key] = value
	}
	badEnv["DB_QUEUE_TABLE"] = "missing_invitation_queue"
	failing := laraveltest.New(t, options, laraveltest.Env(badEnv))
	if err := service.Start(failing.Context(), saved); err == nil {
		t.Fatal("expected native enqueue to fail after persisting the workflow")
	}
	row, err := db.Table("http_invite_admin_invites").WhereEq("id", saved.ID).First[invitations.Record](normal)
	if err != nil || !row.Started {
		t.Fatalf("native run was not reflected in the domain row: %v", err)
	}
	// Simulate a crash after the native save but before updating the domain marker.
	if _, err := db.Table("http_invite_admin_invites").WhereEq("id", saved.ID).
		Update(normal, db.Values{"started": false}); err != nil {
		t.Fatal(err)
	}
	if err := service.RecoverOne(normal, actor, saved.ID); !errors.Is(err, invitations.ErrUnavailable) {
		t.Fatalf("manual recovery did not recognize the existing run: %v", err)
	}
	app.Command("flint:invitations:recover").AssertSuccessful()
	row, err = db.Table("http_invite_admin_invites").WhereEq("id", saved.ID).First[invitations.Record](normal)
	if err != nil || !row.Started {
		t.Fatalf("scheduler did not reconcile existing run: %v", err)
	}
	runs, err := workflow.From(normal).Store().List(normal, workflow.Filter{Workflow: "flint.admin-invitation.v1", Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, run := range runs {
		if strings.Contains(run.Input, saved.ID) {
			count++
			if _, err := workflow.Cancel(normal, run.ID, "cleanup fixture"); err != nil {
				t.Fatal(err)
			}
		}
	}
	if count != 1 {
		t.Fatalf("enqueue failure must preserve a single run, found %d", count)
	}
}

type pendingInvitationMail struct {
	ID        string
	ExpiresAt int64
}

func checkDisabledInvitationMail(
	t *testing.T, options laravel.Options, env map[string]string, enabled *laraveltest.Client,
) pendingInvitationMail {
	t.Helper()
	const invitationEvent = "admin_invite"
	outbox := db.Table("http_invite_admin_outbox")
	queued, err := outbox.WhereEq("event", invitationEvent).First[pendingInvitationMail](enabled.Context())
	if err != nil {
		t.Fatal(err)
	}

	mailbox := make(accountRecoveryMailbox, 3)
	disabled := flint.New(flint.Config{BasePath: "/panel"},
		flintadminauth.Module(flintadminauth.Config{
			Security: flintadminauth.SecurityConfig{Mail: mailbox},
		}),
		flint.Settings(), flint.PersonalTheme(), access.Module(access.Config{Administrators: true}),
	)
	options.Packages = []laravel.Package{disabled}
	app := laraveltest.New(t, options, laraveltest.Env(env))
	ctx := panelstore.WithPrefix(app.Context(), "http_invite_")
	now := time.Now()
	ordinary, err := adminauth.EnqueueDelivery(ctx, adminauth.Delivery{
		To: recoveryEmail, Event: "password_reset", Subject: "Test password reset", Text: "Test body", ExpiresAt: now.Add(time.Minute),
	})
	if err != nil {
		t.Fatal(err)
	}
	expired, err := adminauth.EnqueueDelivery(ctx, adminauth.Delivery{
		To: invitedAddress, Event: invitationEvent, Subject: "Expired test invitation",
		Text: "Test body", ExpiresAt: now.Add(-time.Minute),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := outbox.WhereEq("id", queued.ID).Update(ctx, db.Values{"due_at": now.Unix() - 1}); err != nil {
		t.Fatal(err)
	}
	runCtx, stop := context.WithCancel(app.Context())
	done := make(chan error, 1)
	go func() { done <- disabled.Auth().RunMail(runCtx) }()
	defer func() {
		stop()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Errorf("disabled mail runner did not stop with its context: %v", err)
		}
	}()
	select {
	case message := <-mailbox:
		if message.ID != ordinary {
			t.Fatalf("disabled module sent %s instead of ordinary mail", message.Event)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a disabled invitation blocked ordinary mail")
	}
	untouched, err := outbox.WhereEq("id", queued.ID).WhereEq("status", "queued").
		WhereEq("attempts", 0).WhereEq("expires_at", queued.ExpiresAt).WhereNotNull("payload").Exists(ctx)
	if err != nil || !untouched {
		t.Fatalf("disabled invitation was changed: %v", err)
	}
	cleaned, err := outbox.WhereEq("id", expired).WhereEq("status", "expired").WhereNull("payload").Exists(ctx)
	if err != nil || !cleaned {
		t.Fatalf("expired invitation was not scrubbed: %v", err)
	}
	return queued
}

func signInForInvitation(t *testing.T, client *webtest.Client, email, password string) *http.Cookie {
	t.Helper()
	page := sendAdminCookieRequest(t, client, http.MethodGet, inviteLogin, nil).AssertOK()
	form := url.Values{"email": {email}, "password": {password}, "_token": {page.Request.Session().Token()}}
	session := sendAdminCookieRequest(t, client, http.MethodPost, inviteLogin, form, flintWireCookie(t, page))
	session.AssertRedirect("/panel")
	return flintWireCookie(t, session)
}

func checkInvitationExpiryAndRecovery(t *testing.T, app *laraveltest.Client, mailbox accountRecoveryMailbox) {
	t.Helper()
	// Model a process crash before starting the workflow: only the domain row exists.
	const email = "missed-dispatch@example.test"
	service := invitations.Service{Prefix: "http_invite_"}
	id, err := db.SelectOne[int64](app.Context(), "SELECT id FROM http_invite_admin_accounts WHERE email = ?", recoveryEmail)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := service.Issue(app.Context(), id, email, "en", "Flint")
	if err != nil {
		t.Fatal(err)
	}
	app.Command("flint:invitations:recover").AssertSuccessful()
	app.Command("flint:invitations:recover").AssertSuccessful()
	app.Command("queue:work --stop-when-empty --max-time=5").AssertSuccessful()
	message := mailbox.requireEvent(t, "admin_invite")
	if message.To != email {
		t.Fatal("workflow recovery did not queue its own invitation")
	}
	link := capturedInvitationLink(t, message)
	if _, err := db.Exec(app.Context(), "UPDATE http_invite_admin_invites SET expires_at = ? WHERE id = ?",
		time.Now().Unix()-2, saved.ID); err != nil {
		t.Fatal(err)
	}
	client := app.Client.WithoutRedirects()
	open := sendAdminCookieRequest(t, client, http.MethodGet, link.Path, nil).AssertOK()
	form := url.Values{
		"_token": {open.Request.Session().Token()}, "password": {invitedPassword}, "confirmation": {invitedPassword},
		"proof": {strings.TrimPrefix(link.Fragment, "proof=")},
	}
	sendAdminCookieRequest(t, client, http.MethodPost, link.Path, form, flintWireCookie(t, open)).
		AssertStatus(http.StatusUnprocessableEntity)
	exists, err := db.Table("http_invite_admin_accounts").WhereEq("email", email).Exists(app.Context())
	if err != nil || exists {
		t.Fatal("expired invitation created an account or lookup failed")
	}
	// Domain recovery still expires and scrubs records if their workflow no
	// longer progresses (for example, after exhausting its own retry budget).
	app.Command("flint:invitations:recover").AssertSuccessful()
	row, err := db.Table("http_invite_admin_invites").WhereEq("id", saved.ID).First[invitations.Record](app.Context())
	if err != nil || row.Status != "expired" || row.Email != "" || row.Brand != "" {
		t.Fatal("expired started invitation was not reconciled and scrubbed")
	}
}

func checkInvitedAccountMFA(t *testing.T, options laravel.Options, env map[string]string) {
	t.Helper()
	panel := flint.New(flint.Config{BasePath: "/panel"},
		flintadminauth.Module(flintadminauth.Config{
			Security: flintadminauth.SecurityConfig{MFA: flintadminauth.MFARequired},
		}),
		access.Module(access.Config{Headless: true}),
	)
	options.Packages = []laravel.Package{panel}
	app := laraveltest.New(t, options, laraveltest.Env(env))
	if err := panel.Access().Start(app.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)
	client := app.Client.WithoutRedirects()
	page := sendAdminCookieRequest(t, client, http.MethodGet, inviteLogin, nil).AssertOK()
	form := url.Values{"email": {invitedAddress}, "password": {invitedPassword}, "_token": {page.Request.Session().Token()}}
	pending := sendAdminCookieRequest(t, client, http.MethodPost, inviteLogin, form, flintWireCookie(t, page)).
		AssertRedirect("/panel/auth/factor")
	sendAdminCookieRequest(t, client, http.MethodGet, "/panel", nil, flintWireCookie(t, pending)).AssertRedirect(inviteLogin)
}

func capturedInvitationLink(t *testing.T, message authmail.Delivery) *url.URL {
	t.Helper()
	var link *url.URL
	for _, word := range strings.Fields(message.Text) {
		if strings.HasPrefix(word, recoveryOrigin+"/panel/auth/invitation/") {
			link, _ = url.Parse(word)
		}
	}
	if link == nil || link.RawQuery != "" || !strings.HasPrefix(link.Fragment, "proof=") {
		t.Fatal("mail link did not keep the proof out of the request URL")
	}
	return link
}
