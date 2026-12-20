package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint/examples/starter/bootstrap"
	"github.com/assurrussa/flint/internal/adminauth"
)

func TestSSOProvidersBrowser(t *testing.T) {
	checkOfficeProviders(t, false)
}

func TestSSOAvailabilityBrowser(t *testing.T) {
	checkOfficeProviders(t, true)
}

// Each browser case gets a new TLS trust root and a fresh Laravel application,
// including its ordinary eight-per-minute sign-in limit.
func checkOfficeProviders(t *testing.T, outage bool) {
	t.Helper()
	client := os.Getenv("FLINT_TEST_SSO_BROWSER")
	if client != "react" && client != "vue" {
		t.Skip("run with web/test-sso.sh in an isolated test process")
	}
	dir := t.TempDir()
	server := httptest.NewUnstartedServer(nil)
	t.Cleanup(func() { _ = server.Listener.Close() })
	origin := "https://" + strings.Replace(server.Listener.Addr().String(), "127.0.0.1", "localhost", 1)
	roots := x509.NewCertPool()
	hub := startBrowserIssuer(t, origin+"/office/auth/sso/callback", dir, roots, false)
	work := startBrowserIssuer(t, origin+"/office/auth/sso/work/callback", dir, roots, true)
	scenario := "@links"
	expected := []string{"work"}
	if outage {
		scenario = "@outage"
		expected = []string{"default", "work"}
		if err := os.WriteFile(filepath.Join(dir, "work-offline"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	x509.SetFallbackRoots(roots)
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		t.Fatal(err)
	}
	options, panel := bootstrap.Build(config.NewEnv(map[string]string{
		"APP_BASE_PATH": dir, "APP_ENV": "testing", "APP_URL": origin, "APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
		"DATABASE_URL": "sqlite:" + filepath.Join(dir, "staff.sqlite"), "BCRYPT_ROUNDS": "4",
		"FLINT_BASE_PATH": "/office", "FLINT_CLIENT": client, "FLINT_INDEPENDENT_AUTH": "true", "FLINT_ACCESS": "true",
		"FLINT_SSO_ISSUER": hub.root, "FLINT_SSO_CLIENT_ID": issuerClient, "FLINT_SSO_CLIENT_SECRET": hub.secret,
		"FLINT_SSO_PROJECT_ID": issuerProject, "FLINT_SSO_STORAGE_KEY": base64.StdEncoding.EncodeToString(key[:]),
		"FLINT_OIDC_ISSUER": work.root, "FLINT_OIDC_CLIENT_ID": issuerClient, "FLINT_OIDC_CLIENT_SECRET": work.secret,
		"FLINT_OIDC_MFA_AMR": "mfa", "FLINT_DEMO_CATALOG": "false", "FLINT_BACKGROUND_OPERATIONS": "false",
		"FLINT_DEMO_MESSAGES": "false", "FLINT_STARTER_VIDEO": "false", "FLINT_DEMO_PRODUCT_UPLOADS": "false",
		"FLINT_NOTIFICATION_CENTER": "false",
	}), bootstrap.DemoVideo{})
	setup := laraveltest.New(t, options)
	setup.Command("migrate --force").AssertSuccessful()
	setup.Command("flint:admin:create "+ssoOwner, laraveltest.Answer("Administrator password", "directory-fixture-password"),
		laraveltest.Answer("Repeat the administrator password", "directory-fixture-password")).AssertSuccessful()
	app, err := laravel.New(options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	ctx := app.Context(t.Context())
	startManagedPanelRuntime(ctx, t, panel)
	server.Config.Handler = app
	server.StartTLS()
	t.Cleanup(server.Close)
	cmd := exec.CommandContext(ctx, "./node_modules/.bin/playwright", "test", "-c",
		"playwright.sso.config.js", "--grep", scenario)
	cmd.Dir = "web"
	pin := sha256.Sum256(server.Certificate().RawSubjectPublicKeyInfo)
	cmd.Env = append(os.Environ(), "FLINT_TEST_SSO_MULTI=1", "FLINT_TEST_SSO_URL="+origin, "FLINT_TEST_SSO_DIR="+dir,
		"FLINT_TEST_SSO_PIN="+base64.StdEncoding.EncodeToString(pin[:]))
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	owner, err := adminauth.FindEmail(ctx, ssoOwner)
	if err != nil {
		t.Fatal(err)
	}
	links, err := adminauth.LinkedSSO(ctx, owner.ID)
	slices.Sort(links)
	if err != nil || !slices.Equal(links, expected) {
		t.Fatalf("expected links %v, got %v: %v", expected, links, err)
	}
	t.Logf("PASS multi-provider SSO /office %s %s", client, scenario)
}
