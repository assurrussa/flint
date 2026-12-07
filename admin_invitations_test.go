package flint_test

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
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
	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/invitations"
	"github.com/assurrussa/flint/internal/panelstore"
)

const (
	inviteLogin     = "/panel/login"
	inviteSettings  = "/panel/settings/admin-invitations"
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

func checkInvitationHTTP(t *testing.T, driver db.Driver, dsn string) {
	t.Helper()
	mailbox := make(accountRecoveryMailbox, 8)
	panel := flint.NewWithModules(flint.Config{
		BasePath: "/panel", IndependentAuth: true, Access: &flint.AccessConfig{}, AdminInvitations: true,
		AdminSecurity: flint.AdminSecurityConfig{Mail: mailbox},
	}, flint.Settings(), flint.PersonalTheme(), flint.AccessWithAdministrators())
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
	if err := panel.StartAccess(app.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.StopAccess)
	if err := panel.WaitAccessReady(app.Context()); err != nil {
		t.Fatal(err)
	}
	client := app.Client.WithoutRedirects()
	sendAdminCookieRequest(t, client, http.MethodGet, inviteSettings, nil).AssertRedirect(inviteLogin)
	owner := signInForInvitation(t, client, recoveryEmail, recoveryPassword)
	sendAdminCookieRequest(t, client, http.MethodGet, "/panel/access/administrators", nil, owner).AssertOK().
		AssertInertia("Flint/Access/AdministratorGrid").AssertProp("titleAction.url", inviteSettings)
	settings := sendAdminCookieRequest(t, client, http.MethodGet, "/panel/settings/interface", nil, owner).AssertOK()
	if !strings.Contains(settings.Body, inviteSettings) {
		t.Fatal("settings does not link to the invitation form")
	}
	page := sendAdminCookieRequest(t, client, http.MethodGet, inviteSettings, nil, owner).AssertOK()
	form := url.Values{"email": {"Invited@Example.Test"}, "_token": {page.Request.Session().Token()}}
	sendAdminCookieRequest(t, client, http.MethodPost, inviteSettings, form, owner).AssertRedirect(inviteSettings)
	sendAdminCookieRequest(t, client, http.MethodPost, inviteSettings, form, owner).AssertStatus(http.StatusConflict)
	sendAdminCookieRequest(t, client, http.MethodGet, inviteSettings, nil, owner).AssertOK()
	app.Command("queue:work --stop-when-empty --max-time=5").AssertSuccessful()
	queued := checkDisabledInvitationMail(t, options, env, app)

	ctx, cancel := context.WithCancel(app.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = panel.RunAuthMail(ctx)
	}()
	t.Cleanup(func() { cancel(); <-done })
	message := mailbox.requireEvent(t, "admin_invite")
	if message.ID != queued.ID || message.ExpiresAt.Unix() != queued.ExpiresAt ||
		message.To != invitedAddress || !message.Secret || !strings.Contains(message.HTML, "<a ") {
		t.Fatal("invitation did not use confidential delivery with a link")
	}
	link := capturedInvitationLink(t, message)
	accept := sendAdminCookieRequest(t, client, http.MethodGet, link.Path, nil).AssertOK()
	accept.AssertHeader("Cache-Control", "private, no-store")
	guest := flintWireCookie(t, accept)
	confirm := url.Values{
		"_token": {accept.Request.Session().Token()}, "password": {invitedPassword}, "confirmation": {invitedPassword},
		"proof": {strings.Repeat("0", 64)}, "email": {recoveryEmail}, "owner": {"true"},
	}
	sendAdminCookieRequest(t, client, http.MethodPost, link.Path, confirm, guest).AssertStatus(http.StatusUnprocessableEntity)
	confirm.Del("_token")
	sendAdminCookieRequest(t, client, http.MethodPost, link.Path, confirm, guest).AssertStatus(419)
	confirm.Set("_token", accept.Request.Session().Token())
	confirm.Set("proof", strings.TrimPrefix(link.Fragment, "proof="))
	generation := panel.AccessStatus().Generation
	sendAdminCookieRequest(t, client, http.MethodPost, link.Path, confirm, guest).AssertRedirect(inviteLogin)
	// Acceptance itself has not authenticated the browser.
	sendAdminCookieRequest(t, client, http.MethodGet, "/panel", nil, guest).AssertRedirect(inviteLogin)
	second := sendAdminCookieRequest(t, client, http.MethodGet, link.Path, nil).AssertOK()
	confirm.Set("_token", second.Request.Session().Token())
	sendAdminCookieRequest(t, client, http.MethodPost, link.Path, confirm, flintWireCookie(t, second)).
		AssertStatus(http.StatusUnprocessableEntity)
	deadline := time.Now().Add(3 * time.Second)
	for panel.AccessStatus().Generation <= generation {
		if time.Now().After(deadline) {
			t.Fatal("accepted account did not refresh RBAC")
		}
		time.Sleep(10 * time.Millisecond)
	}
	account := signInForInvitation(t, client, invitedAddress, invitedPassword)
	sendAdminCookieRequest(t, client, http.MethodGet, "/panel", nil, account).AssertOK()
	sendAdminCookieRequest(t, client, http.MethodGet, inviteSettings, nil, account).AssertStatus(http.StatusForbidden)
	normalSettings := sendAdminCookieRequest(t, client, http.MethodGet, "/panel/settings/interface", nil, account).AssertOK()
	if strings.Contains(normalSettings.Body, inviteSettings) {
		t.Fatal("ordinary invited account sees the invitation form")
	}
	checkInvitationExpiryAndRecovery(t, app, mailbox)
	checkInvitedAccountMFA(t, options, env)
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
	disabled := flint.NewWithModules(flint.Config{
		BasePath: "/panel", IndependentAuth: true, Access: &flint.AccessConfig{},
		AdminSecurity: flint.AdminSecurityConfig{Mail: mailbox},
	}, flint.Settings(), flint.PersonalTheme(), flint.AccessWithAdministrators())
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
	go func() { done <- disabled.RunAuthMail(runCtx) }()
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
	panel := flint.NewWithModules(flint.Config{
		BasePath: "/panel", IndependentAuth: true, Access: &flint.AccessConfig{},
		AdminSecurity: flint.AdminSecurityConfig{MFA: flint.MFARequired},
	})
	options.Packages = []laravel.Package{panel}
	app := laraveltest.New(t, options, laraveltest.Env(env))
	if err := panel.StartAccess(app.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.StopAccess)
	waitForAccess(t, panel)
	client := app.Client.WithoutRedirects()
	page := sendAdminCookieRequest(t, client, http.MethodGet, inviteLogin, nil).AssertOK()
	form := url.Values{"email": {invitedAddress}, "password": {invitedPassword}, "_token": {page.Request.Session().Token()}}
	pending := sendAdminCookieRequest(t, client, http.MethodPost, inviteLogin, form, flintWireCookie(t, page)).
		AssertRedirect("/panel/auth/factor")
	sendAdminCookieRequest(t, client, http.MethodGet, "/panel", nil, flintWireCookie(t, pending)).AssertRedirect(inviteLogin)
}

func capturedInvitationLink(t *testing.T, message flint.AuthMailDelivery) *url.URL {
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
