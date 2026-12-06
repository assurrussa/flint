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
	if got := SSOLinkMigration().Name; got != "2026_12_04_010008_flint_admin_sso_link" {
		t.Fatalf("original SSO migration name changed: %q", got)
	}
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
		if db.From(client.Context()).Dialect() != db.MySQL {
			for _, scenario := range []string{"partial", "expression"} {
				t.Run(scenario, func(t *testing.T) {
					checkIncompleteSSOIndex(t, client.Context(), scenario)
				})
			}
		}
	})
}

func checkIncompleteSSOIndex(t *testing.T, base context.Context, scenario string) {
	t.Helper()
	ctx, install, repair := ssoIndexFixture(base)
	table := panelstore.Table(ctx, AdminSSOLinks)
	runSSOIndexMigrations(t, ctx, 1, legacySSOLinkTable(ctx, install.Name, false))
	t.Cleanup(func() {
		if err := schema.Drop(ctx, table); err != nil {
			t.Error(err)
		}
	})
	quote := db.From(ctx).Dialect().Quote
	sql := "create unique index " + quote(panelstore.Table(ctx, "admin_sso_extra_uq")) + " on " + quote(table)
	switch scenario {
	case "partial":
		sql += " (identity_key) where account_id = 3"
	case "expression":
		sql += " (identity_key, (account_id + 1))"
	default:
		t.Fatalf("unknown index fixture %q", scenario)
	}
	if _, err := db.Exec(ctx, sql); err != nil {
		t.Fatal(err)
	}

	runSSOIndexMigrations(t, ctx, 1, install, repair)
	values := func(id int) db.Values {
		return db.Values{
			accountIDField: id, "identity_key": strings.Repeat("b", 64),
			"issuer": "https://issuer.example.test", "subject": "synthetic-test-identity",
		}
	}
	if err := db.Table(table).Insert(ctx, values(1)); err != nil {
		t.Fatal(err)
	}
	if err := db.Table(table).Insert(ctx, values(2)); !db.IsUniqueViolation(err) {
		t.Fatalf("identity key did not have a full unique index: %v", err)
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
