//nolint:depguard // These test dependencies open each fixture database and exercise the public adapter.
package authhub_test

import (
	"crypto/rand"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	browser "github.com/assurrussa/gossoclient"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"

	"github.com/assurrussa/flint/authhub"
)

func TestProviderStoreMigrations(t *testing.T) {
	for _, tc := range []struct {
		name   string
		env    string
		driver db.Driver
	}{
		{"sqlite", "", sqlite.Driver},
		{"postgres", "FLINT_TEST_ADMIN_POSTGRES_URL", postgres.Driver},
		{"mysql", "FLINT_TEST_ADMIN_MYSQL_URL", mysql.Driver},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dsn := "sqlite:" + filepath.Join(t.TempDir(), "sso.sqlite")
			if tc.env != "" {
				dsn = os.Getenv(tc.env)
				if dsn == "" {
					t.Skip("set " + tc.env + " to a disposable database")
				}
			}
			checkStoreMigrations(t, dsn, tc.driver)
		})
	}
}

func checkStoreMigrations(t *testing.T, dsn string, driver db.Driver) {
	t.Helper()
	database, err := db.Open(db.Config{URL: dsn}, driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	p := authhub.New(authhub.Config{})
	migrations := p.Migrations()
	// Scope the migration-journal entry to the probe. The SDK schema keeps its real names.
	for i := range migrations {
		migrations[i].Name += "_test_" + strings.ToLower(rand.Text()[:12])
	}
	migrator := db.Migrator{DB: database, Migrations: migrations}
	if applied, err := migrator.Migrate(t.Context()); err != nil || applied != len(migrations) {
		t.Fatalf("fresh migration: applied=%d err=%v", applied, err)
	}
	if applied, err := migrator.Migrate(t.Context()); err != nil || applied != 0 {
		t.Fatalf("repeated migration: applied=%d err=%v", applied, err)
	}
	pool := database.Writer().Pool()
	switch database.Dialect() {
	case db.SQLite:
		_, err = browser.NewSQLiteStore(t.Context(), pool)
	case db.Postgres:
		_, err = browser.NewPostgresStore(t.Context(), pool)
	case db.MySQL:
		_, err = browser.NewMySQLStore(t.Context(), pool)
	default:
		t.Fatalf("unexpected dialect %v", database.Dialect())
	}
	if err != nil {
		t.Fatalf("published SDK could not open migrated store: %v", err)
	}
}

func TestProviderBindsConfiguredCallback(t *testing.T) {
	p := authhub.New(authhub.Config{
		Issuer: "https://identity.example.test", ClientID: "test-client",
		ClientSecret: "fixture", StorageKey: base64.StdEncoding.EncodeToString(make([]byte, 32)),
	})
	const origin = "https://panel.example.test"
	for _, candidate := range []string{"//outside.example.test/callback", "/staff/../auth/sso/callback", "/fresh?next=x"} {
		if err := p.ValidateCallback(origin, candidate, false); err == nil {
			t.Fatalf("accepted invalid callback path %q", candidate)
		}
	}
	if err := p.ValidateCallback(origin, "/staff/auth/sso/callback", false); err != nil {
		t.Fatal(err)
	}
	if err := p.Validate(origin, false); err == nil {
		t.Fatal("reused provider with a different callback")
	}
}
