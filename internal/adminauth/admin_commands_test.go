//go:build !flintfast

//nolint:testpackage // Reuse the package's TOTP test helper without exporting it.
package adminauth

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint/internal/panelstore"
)

func TestAdminListAndMFAResetCommands(t *testing.T) {
	settings := Settings{MFA: Optional}
	prefix := panelstore.DefaultPrefix
	app := laraveltest.New(t, laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Migrations: Migrations(),
		Commands: []laravel.Command{
			CreateCommand(prefix),
			ListCommand(prefix),
			MFAResetCommand(prefix, settings),
		},
	}, laraveltest.Env(map[string]string{
		"APP_KEY":      crypt.GenerateKey(crypt.AES256CBC),
		"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "admin-cli.sqlite"),
	}))
	app.Command("migrate --force").AssertSuccessful()

	ctx := panelstore.WithPrefix(app.Context(), prefix)
	_, digest, err := PrepareAdminCredentials(ctx, "owner@example.test", "SuperSecretPass123!")
	if err != nil {
		t.Fatal(err)
	}
	_, digest2, err := PrepareAdminCredentials(ctx, "former@example.test", "SuperSecretPass123!")
	if err != nil {
		t.Fatal(err)
	}
	table := panelstore.Table(ctx, panelstore.AdminAccounts)
	if err := db.Table(table).Insert(ctx, db.Values{
		"email": "owner@example.test", "password_hash": digest, "display_name": "Owner",
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.Table(table).Insert(ctx, db.Values{
		"email": "former@example.test", "password_hash": digest2, "deleted_at": time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}

	account, err := FindEmail(ctx, "owner@example.test")
	if err != nil {
		t.Fatal(err)
	}
	pendingID, err := BeginFactor(ctx, account)
	if err != nil {
		t.Fatal(err)
	}
	secret := NewTOTP()
	code := testSecurityOTP(t, secret, time.Now())
	if _, err := CompleteFactor(ctx, settings, account, pendingID, FactorTOTP, secret, code, ""); err != nil {
		t.Fatal(err)
	}
	account, err = Find(ctx, account.ID)
	if err != nil {
		t.Fatal(err)
	}

	// 1. flint:admin:list --json excludes trashed by default and never leaks secrets.
	rawActive := app.Command("flint:admin:list --json").AssertSuccessful().Stdout
	if strings.Contains(rawActive, secret) || strings.Contains(rawActive, digest) {
		t.Fatal("flint:admin:list leaked secret material")
	}
	var active []AccountSummary
	if err := json.Unmarshal([]byte(rawActive), &active); err != nil {
		t.Fatalf("decode active list: %v\n%s", err, rawActive)
	}
	if len(active) != 1 || active[0].Email != "owner@example.test" || active[0].MFA != FactorTOTP {
		t.Fatalf("active accounts = %+v", active)
	}

	// 2. --trashed includes soft-deleted administrators.
	rawAll := app.Command("flint:admin:list --trashed --json").AssertSuccessful().Stdout
	var all []AccountSummary
	if err := json.Unmarshal([]byte(rawAll), &all); err != nil {
		t.Fatalf("decode all list: %v", err)
	}
	if len(all) != 2 || !all[1].Trashed {
		t.Fatalf("expected 2 accounts with trashed entry, got %+v", all)
	}

	// 3. flint:admin:mfa:reset aborts without --force or "yes" confirmation.
	prompt := "Reset MFA and revoke all sessions for owner@example.test? (yes/no)"
	app.Command("flint:admin:mfa:reset owner@example.test", laraveltest.Answer(prompt, "no")).AssertFailed()

	// 4. flint:admin:mfa:reset --force clears factor + codes and bumps security_version.
	beforeVer := account.SecurityVersion
	app.Command("flint:admin:mfa:reset --force owner@example.test").AssertSuccessful()
	factor, err := ReadFactor(ctx, account.ID)
	if err != nil {
		t.Fatal(err)
	}
	if factor.Kind != "" {
		t.Fatalf("expected cleared MFA factor, got %+v", factor)
	}
	reloaded, err := Find(ctx, account.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.SecurityVersion <= beforeVer {
		t.Fatalf("expected security_version bump after MFA reset: before=%d after=%d", beforeVer, reloaded.SecurityVersion)
	}
}
