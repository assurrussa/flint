package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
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
	startManagedPanelRuntime(ctx, t, p)
	editor := grantSSOEditor(ctx, t, p, issuer.root)
	server.Config.Handler = app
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

func grantSSOEditor(ctx context.Context, t *testing.T, p *flint.Panel, issuer string) flint.Principal {
	t.Helper()
	account, err := adminauth.FindEmail(ctx, ssoEditor)
	if err != nil {
		t.Fatal(err)
	}
	if err := adminauth.LinkSSO(ctx, adminauth.Settings{}, account, rand.Text(), issuer, issuerSubject,
		func(context.Context) error { return nil }); err != nil {
		t.Fatal(err)
	}
	owner, err := adminauth.FindEmail(ctx, ssoOwner)
	if err != nil {
		t.Fatal(err)
	}
	manager := flint.WithPrincipal(ctx, flint.Principal{Namespace: panel.AdminNamespace, Subject: strconv.FormatInt(owner.ID, 10)})
	editor := flint.Principal{Namespace: panel.AdminNamespace, Subject: strconv.FormatInt(account.ID, 10)}
	role := flint.AccessRole{ID: "catalog-editor", Name: "Catalog editor", Permissions: []string{
		flint.ResourcePermission("demo-products", resource.List), flint.ResourcePermission("demo-products", resource.Update),
		flint.ResourcePermission("demo-sellers", resource.List),
	}}
	generation := p.AccessStatus().Generation
	for _, change := range []flint.AccessChange{
		{Operation: flint.AccessAddMember, Principal: editor},
		{Operation: flint.AccessCreateRole, Role: role},
		{Operation: flint.AccessAssignRole, Assignment: flint.AccessAssignment{Principal: editor, RoleID: role.ID}},
	} {
		change.ExpectedGeneration = generation
		generation, err = p.ChangeAccess(manager, change)
		if err != nil {
			t.Fatal(err)
		}
	}
	waitManagedMedia(t, "editor grants were not published", func() bool { return p.AccessStatus().Generation >= generation })
	return editor
}

func checkSSOWrites(ctx context.Context, t *testing.T, issuer *browserIssuer, editor flint.Principal) {
	t.Helper()
	issuer.mu.Lock()
	defer issuer.mu.Unlock()
	if issuer.exchanges != 1 || issuer.refreshes != 1 {
		t.Fatalf("authorization code exchanges=%d, refresh attempts=%d, expected one each", issuer.exchanges, issuer.refreshes)
	}
	// Confirm the SDK installed a new signed proof for the original login,
	// rather than admitting the request under the still-valid first proof.
	rotated, err := db.SelectOne[int](ctx, `SELECT COUNT(*) FROM sso_example_sessions
		WHERE status = 'active' AND refresh_state = 'ready' AND json_extract(proof, '$.subject') = ?
		AND generation = json_extract(proof, '$.loginGeneration') + 1 AND fresh_until > ?`,
		issuerSubject, issuer.start.Add(time.Minute).UnixNano())
	if err != nil || rotated != 1 {
		t.Fatalf("expected a rotated proof for one unchanged login: rows=%d, err=%v", rotated, err)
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
