//nolint:testpackage // Use the shared disposable database fixtures for admin security.
package adminauth

import (
	"context"
	"crypto/rand"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/panelstore"
)

func TestSSOLinkIdentityIndexMigration(t *testing.T) {
	forEachSecurityDB(t, func(t *testing.T, dsn string, driver db.Driver) {
		t.Helper()
		client := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{driver}},
			laraveltest.Env(map[string]string{"DATABASE_URL": dsn}))
		for _, scenario := range []string{"fresh", "retry", "repair", "legacy index"} {
			t.Run(scenario, func(t *testing.T) {
				checkSSOIdentityIndex(t, client.Context(), scenario)
			})
		}
		t.Run("conflicting records", func(t *testing.T) {
			checkSSOIdentityIndexConflict(t, client.Context())
		})
		for name, definition := range incompleteSSOIndexFixtures(db.From(client.Context()).Dialect()) {
			t.Run(name, func(t *testing.T) {
				checkSSOIdentityIndexRepair(t, client.Context(), definition)
			})
		}
	})
}

func incompleteSSOIndexFixtures(dialect db.Dialect) map[string]string {
	switch dialect {
	case db.Postgres, db.SQLite:
		return map[string]string{
			"partial unique index": "(identity_key) where account_id = 1",
			"expression key part":  "(identity_key, length(issuer))",
		}
	case db.MySQL:
		return map[string]string{
			"expression key part": "(identity_key, (char_length(issuer)))",
			"column prefix":       "(identity_key(16))",
		}
	case db.MariaDB:
		return map[string]string{"column prefix": "(identity_key(16))"}
	default:
		return nil
	}
}

func checkSSOIdentityIndexRepair(t *testing.T, base context.Context, definition string) {
	t.Helper()
	ctx, install, repair := ssoIndexFixture(base)
	table := panelstore.Table(ctx, AdminSSOLinks)
	index := panelstore.Table(ctx, "admin_sso_fixture")
	runSSOIndexMigrations(t, ctx, 1, legacySSOLinkTable(ctx, install.Name, false))
	// The identifiers and index definition originate only from this fixture.
	if _, err := db.Exec(ctx, "create unique index "+index+" on "+table+" "+definition); err != nil {
		t.Fatal(err)
	}
	runSSOIndexMigrations(t, ctx, 1, install, repair)
	runSSOIndexMigrations(t, ctx, 0, install, repair)

	for _, name := range []string{index, panelstore.Table(ctx, "admin_sso_key_uq")} {
		if exists, err := schema.HasUnique(ctx, table, name); err != nil || !exists {
			t.Errorf("unique index %s: exists=%v, err=%v", name, exists, err)
		}
	}
	if err := schema.Drop(ctx, table); err != nil {
		t.Fatal(err)
	}
}

func checkSSOIdentityIndex(t *testing.T, base context.Context, scenario string) {
	t.Helper()
	ctx, install, repair := ssoIndexFixture(base)
	table := panelstore.Table(ctx, AdminSSOLinks)
	legacy := legacySSOLinkTable(ctx, install.Name, scenario == "legacy index")
	pending := 2
	switch scenario {
	case "retry":
		if err := legacy.Run(ctx); err != nil {
			t.Fatal(err)
		}
	case "repair", "legacy index":
		runSSOIndexMigrations(t, ctx, 1, legacy)
		pending = 1
	}
	runSSOIndexMigrations(t, ctx, pending, install, repair)
	runSSOIndexMigrations(t, ctx, 0, install, repair)

	indexes, err := schema.Indexes(ctx, table)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, index := range indexes {
		if index.Unique && len(index.Columns) == 1 && index.Columns[0] == "identity_key" {
			names = append(names, index.Name)
		}
	}
	if len(names) != 1 || scenario != "legacy index" && names[0] != panelstore.Table(ctx, "admin_sso_key_uq") {
		t.Fatalf("unexpected unique identity indexes: %v", names)
	}
	if err := schema.Drop(ctx, table); err != nil {
		t.Fatal(err)
	}
}

func checkSSOIdentityIndexConflict(t *testing.T, base context.Context) {
	t.Helper()
	ctx, install, repair := ssoIndexFixture(base)
	table := panelstore.Table(ctx, AdminSSOLinks)
	runSSOIndexMigrations(t, ctx, 1, legacySSOLinkTable(ctx, install.Name, false))
	for id := range 2 {
		if err := db.Table(table).Insert(ctx, db.Values{
			accountIDField: id + 1, "identity_key": strings.Repeat("a", 64),
			"issuer": "https://issuer.example.test", "subject": "synthetic-test-identity",
		}); err != nil {
			t.Fatal(err)
		}
	}
	migrator := db.Migrator{DB: db.From(ctx).Writer(), Migrations: []db.Migration{install, repair}}
	if applied, err := migrator.Migrate(ctx); err == nil || applied != 0 {
		t.Fatalf("migration with conflicting fixtures: applied=%d, err=%v", applied, err)
	}
	status, err := migrator.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, migration := range status {
		if migration.Name == repair.Name && migration.Batch != 0 {
			t.Fatalf("failed repair was journaled: %+v", migration)
		}
	}
	if count, err := db.Table(table).Count(ctx); err != nil || count != 2 {
		t.Fatalf("failed repair changed existing fixtures: count=%d, err=%v", count, err)
	}
	if err := schema.Drop(ctx, table); err != nil {
		t.Fatal(err)
	}
}

func ssoIndexFixture(base context.Context) (ctx context.Context, install, repair db.Migration) {
	prefix := "sso_test_" + strings.ToLower(rand.Text()[:12]) + "_"
	install, repair = SSOLinkMigration(), SSOLinkIndexMigration()
	install.Name += "_" + prefix
	repair.Name += "_" + prefix
	return panelstore.WithPrefix(base, prefix), install, repair
}

func legacySSOLinkTable(ctx context.Context, name string, unique bool) db.Migration {
	table := panelstore.Table(ctx, AdminSSOLinks)
	return db.Migration{Name: name, Run: func(ctx context.Context) error {
		return schema.Create(ctx, table, func(t *schema.Blueprint) {
			t.BigInteger(accountIDField).Primary()
			key := t.String("identity_key").Length(64)
			if unique {
				key.Unique()
			}
			t.Text("issuer")
			t.Text("subject")
		})
	}}
}

func runSSOIndexMigrations(t *testing.T, ctx context.Context, want int, migrations ...db.Migration) {
	t.Helper()
	migrator := db.Migrator{DB: db.From(ctx).Writer(), Migrations: migrations}
	if applied, err := migrator.Migrate(ctx); err != nil || applied != want {
		t.Fatalf("applied %d migrations, want %d: %v", applied, want, err)
	}
}
