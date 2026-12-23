package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/examples/starter/bootstrap"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/resource"
)

const (
	ssoOwner  = "directory-owner@example.test"
	ssoEditor = "editor@example.test"
)

func TestAuthHubBrowser(t *testing.T) {
	client := os.Getenv("FLINT_TEST_SSO_BROWSER")
	if client != "react" && client != "vue" {
		t.Skip("run with web/test-sso.sh in an isolated test process")
	}
	dir := t.TempDir()
	server := httptest.NewUnstartedServer(nil)
	t.Cleanup(func() { _ = server.Listener.Close() })
	origin := "https://" + strings.Replace(server.Listener.Addr().String(), "127.0.0.1", "localhost", 1)
	issuer := newBrowserIssuer(t, origin+"/panel/auth/sso/callback", dir)
	var storageKey [32]byte
	if _, err := rand.Read(storageKey[:]); err != nil {
		t.Fatal(err)
	}
	options, p := bootstrap.Build(config.NewEnv(map[string]string{
		"APP_BASE_PATH": dir, "APP_URL": origin, "APP_ENV": "testing", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
		"DATABASE_URL": "sqlite:" + filepath.Join(dir, "starter.sqlite"), "BCRYPT_ROUNDS": "4",
		"FLINT_CLIENT": client, "FLINT_BASE_PATH": "/panel", "FLINT_INDEPENDENT_AUTH": "true", "FLINT_ACCESS": "true",
		"FLINT_SSO_ISSUER": issuer.root, "FLINT_SSO_CLIENT_ID": issuerClient, "FLINT_SSO_PROJECT_ID": issuerProject,
		"FLINT_SSO_CLIENT_SECRET": issuer.secret, "FLINT_SSO_STORAGE_KEY": base64.StdEncoding.EncodeToString(storageKey[:]),
		"FLINT_DEMO_CATALOG": "true", "FLINT_DEMO_AUDIT": "true", "FLINT_BACKGROUND_OPERATIONS": "false",
		"FLINT_DEMO_MESSAGES": "false", "FLINT_STARTER_VIDEO": "false", "FLINT_DEMO_PRODUCT_UPLOADS": "false",
		// Keep the save itself as the first protected request after 30 seconds.
		"FLINT_NOTIFICATION_CENTER": "false",
	}), bootstrap.DemoVideo{})
	setup := laraveltest.New(t, options)
	setup.Command("migrate --force").AssertSuccessful()
	setup.Command("db:seed demo-catalog --force").AssertSuccessful()
	for _, email := range []string{ssoOwner, ssoEditor} {
		setup.Command("flint:admin:create "+email,
			laraveltest.Answer("Administrator password", "directory-fixture-password"),
			laraveltest.Answer("Repeat the administrator password", "directory-fixture-password")).AssertSuccessful()
	}
	app, err := laravel.New(options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	ctx := app.Context(t.Context())
	issuer.failNextInstall = func() error {
		// Fail the SDK's commit after the issuer has accepted the old token.
		// A subsequent explicit sign-in must be able to create a new login.
		_, err := db.Exec(ctx, `CREATE TRIGGER fail_refresh_install BEFORE UPDATE ON sso_example_sessions
			WHEN OLD.refresh_state = 'claimed' AND NEW.refresh_state = 'ready'
			BEGIN SELECT RAISE(ABORT, 'test: interrupted installation'); END`)
		return err
	}
	startManagedPanelRuntime(ctx, t, p)
	editor := grantSSOEditor(ctx, t, p, issuer.root)
	server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/panel/demo-products" {
			if r.Header.Get("X-Test-Check-Claim") == "1" {
				// Check before the new login replaces the broken session.
				claimed, err := db.SelectOne[int](ctx, "SELECT COUNT(*) FROM sso_example_sessions WHERE refresh_state = 'claimed'")
				if err != nil || claimed != 1 {
					t.Errorf("expected the failed commit to leave a claim: rows=%d, err=%v", claimed, err)
				}
			}
			issuer.serveCatalog(w, r, app)
			return
		}
		app.ServeHTTP(w, r)
	})
	server.StartTLS()
	t.Cleanup(server.Close)

	cmd := exec.CommandContext(ctx, "./node_modules/.bin/playwright", "test", "-c", "playwright.sso.config.js")
	cmd.Dir = "web"
	pin := sha256.Sum256(server.Certificate().RawSubjectPublicKeyInfo)
	cmd.Env = append(os.Environ(), "FLINT_TEST_SSO_URL="+origin, "FLINT_TEST_SSO_DIR="+dir,
		"FLINT_TEST_SSO_PIN="+base64.StdEncoding.EncodeToString(pin[:]))
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	checkSSOWrites(ctx, t, issuer, editor)
}

// Cancel the incoming request exactly when the issuer receives its
// refresh token. Keep the socket open to observe the rejection.
func (i *browserIssuer) serveCatalog(w http.ResponseWriter, r *http.Request, app http.Handler) {
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	i.mu.Lock()
	i.disconnect = cancel
	i.mu.Unlock()
	app.ServeHTTP(w, r.WithContext(ctx))
}

func grantSSOEditor(ctx context.Context, t *testing.T, p *flint.Panel, issuer string) flint.Principal {
	t.Helper()
	account, err := adminauth.FindEmail(ctx, ssoEditor)
	if err != nil {
		t.Fatal(err)
	}
	if err := adminauth.LinkSSO(ctx, adminauth.Settings{}, account, rand.Text(), adminauth.DefaultSSOProvider, issuer, issuerSubject,
		func(context.Context) error { return nil }); err != nil {
		t.Fatal(err)
	}
	owner, err := adminauth.FindEmail(ctx, ssoOwner)
	if err != nil {
		t.Fatal(err)
	}
	manager := flint.WithPrincipal(ctx, flint.Principal{Namespace: panel.AdminNamespace, Subject: strconv.FormatInt(owner.ID, 10)})
	editor := flint.Principal{Namespace: panel.AdminNamespace, Subject: strconv.FormatInt(account.ID, 10)}
	role := access.Role{ID: "catalog-editor", Name: "Catalog editor", Permissions: []string{
		flint.ResourcePermission("demo-products", resource.List), flint.ResourcePermission("demo-products", resource.Update),
		flint.ResourcePermission("demo-sellers", resource.List),
	}}
	generation := p.Access().Status().Generation
	for _, change := range []access.Change{
		{Operation: access.AddMember, Principal: editor},
		{Operation: access.CreateRole, Role: role},
		{Operation: access.AssignRole, Assignment: access.Assignment{Principal: editor, RoleID: role.ID}},
	} {
		change.ExpectedGeneration = generation
		generation, err = p.Access().Change(manager, change)
		if err != nil {
			t.Fatal(err)
		}
	}
	waitManagedMedia(t, "editor grants were not published", func() bool { return p.Access().Status().Generation >= generation })
	return editor
}

func checkSSOWrites(ctx context.Context, t *testing.T, issuer *browserIssuer, editor flint.Principal) {
	t.Helper()
	issuer.mu.Lock()
	defer issuer.mu.Unlock()
	if issuer.exchanges != 4 || issuer.refreshes != 3 {
		t.Fatalf("authorization code exchanges=%d, refresh attempts=%d, expected 4 and 3", issuer.exchanges, issuer.refreshes)
	}
	// Confirm the SDK installed a new signed proof for the original login,
	// rather than admitting the request under the still-valid first proof.
	rotated, err := db.SelectOne[int](ctx, `SELECT COUNT(*) FROM sso_example_sessions
		WHERE status = 'active' AND refresh_state = 'ready' AND json_extract(proof, '$.subject') = ?
		AND generation = json_extract(proof, '$.loginGeneration') + 1 AND fresh_until > ?`,
		issuerSubject, issuer.firstLogin.Add(time.Minute).UnixNano())
	if err != nil || rotated != 2 {
		t.Fatalf("expected two rotated proofs including the disconnected login: rows=%d, err=%v", rotated, err)
	}
	product, err := model.Query[models.DemoProduct]().WhereEq("name", "Reading Lamp").First(ctx)
	if err != nil || product.Revision != 2 || product.Price != 250000 {
		t.Fatalf("expected exactly one change to the product name, err=%v", err)
	}
	events, err := db.Select[struct{ ActorNamespace, ActorSubject, RecordID, Revision, AfterValues string }](ctx,
		`SELECT e.actor_namespace, e.actor_subject, e.record_id, e.revision, v.after_values
		 FROM audit_events e LEFT JOIN audit_versions v ON e.id = v.event_id WHERE e.resource = 'demo-products'`)
	if err != nil || len(events) != 1 || events[0].ActorNamespace != editor.Namespace || events[0].ActorSubject != editor.Subject ||
		events[0].RecordID != strconv.FormatInt(product.ID, 10) || events[0].Revision != "2" ||
		!strings.Contains(events[0].AfterValues, "Reading Lamp") {
		t.Fatalf("expected exactly one product version attributed to the original editor: rows=%d err=%v", len(events), err)
	}
}
