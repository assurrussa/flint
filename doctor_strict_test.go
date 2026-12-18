package flint_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/internal/commands"
)

const strictDoctor = "flint:doctor --strict --json"

func TestDoctorStrictIndependentLogin(t *testing.T) {
	for _, backend := range []struct {
		name, variable string
		driver         db.Driver
	}{
		{"sqlite", "", sqlite.Driver},
		{"postgres", "FLINT_TEST_ADMIN_POSTGRES_URL", postgres.Driver},
		{"mysql", "FLINT_TEST_ADMIN_MYSQL_URL", mysql.Driver},
	} {
		t.Run(backend.name, func(t *testing.T) {
			panel := flint.New(flint.Config{}, flint.IndependentAuth(), flint.Dashboard())
			options := appearanceAppOptions(t, panel, "check_")
			options.Env = options.Env.With(map[string]string{"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4"})
			if backend.variable != "" {
				options.Drivers = []db.Driver{backend.driver}
				dsn := doctorDatabase(t, backend.driver, backend.variable)
				options.Env = options.Env.With(map[string]string{"DATABASE_URL": dsn})
			}
			verifyStrictLogin(t, options)
		})
	}
}

// The schema drift and bootstrap tests require a genuinely empty database.
// Use a disposable sibling to keep DDL outside other tests' transactions.
func doctorDatabase(t *testing.T, driver db.Driver, variable string) string {
	t.Helper()
	source := os.Getenv(variable)
	if source == "" {
		t.Skip("set " + variable + " to a disposable database")
	}
	dsn, err := url.Parse(source)
	if err != nil || dsn.Path == "" {
		t.Fatal("expected a test database URL")
	}
	pool, _, err := driver.Open(db.Config{URL: source})
	if err != nil {
		t.Fatal("cannot open test database")
	}
	t.Cleanup(func() { _ = pool.Close() })
	name := fmt.Sprintf("doctor_%d", time.Now().UnixNano())
	if _, err := pool.ExecContext(t.Context(), "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(t.Context()), 5*time.Second)
		defer cancel()
		if _, err := pool.ExecContext(ctx, "DROP DATABASE "+name); err != nil {
			t.Error(err)
		}
	})
	dsn.Path = "/" + name
	return dsn.String()
}

func verifyStrictLogin(t *testing.T, options laravel.Options) {
	t.Helper()
	app := laraveltest.New(t, options)
	const legacy = "flint:doctor --json"
	before := app.Command(legacy).AssertSuccessful().Stdout
	if strings.Contains(before, `"connection":`) || !strings.Contains(before, `"status": "warn"`) {
		t.Fatalf("legacy report changed: %s", before)
	}
	assertStrictFailure(t, app, "database.migrations", "panel", "")
	if exists, err := schema.HasTable(app.Context(), "migrations"); err != nil || exists {
		t.Fatalf("unexpected ledger before migrate: %t, %v", exists, err)
	}
	if again := app.Command(legacy).AssertSuccessful().Stdout; again != before {
		t.Fatal("legacy report changed after --strict")
	}
	app.Command("migrate --force").AssertSuccessful()
	app.Command("flint:admin:create "+recoveryEmail,
		laraveltest.Answer("Administrator password", recoveryPassword),
		laraveltest.Answer("Repeat the administrator password", recoveryPassword)).AssertSuccessful()
	client := app.Client.WithoutRedirects().WithHeader("Sec-Fetch-Mode", "navigate")
	policyLogin(t, client, recoveryLogin, false).AssertRedirect("/admin")
	first := app.Command(strictDoctor).AssertSuccessful().Stdout
	if second := app.Command(strictDoctor).AssertSuccessful().Stdout; second != first {
		t.Fatal("inconsistent doctor output")
	}
	app.AssertDatabaseCount("check_admin_accounts", 1)
	app.AssertDatabaseCount("check_admin_sessions", 1)

	// Same database and ledger, different physical tables.
	wrong := options
	wrong.Packages = []laravel.Package{
		flint.New(flint.Config{TablePrefix: "alternate_"}, flint.IndependentAuth(), flint.Dashboard()),
	}
	other := laraveltest.New(t, wrong)
	other.Command(legacy).AssertSuccessful()
	assertStrictFailure(t, other, "database.schema", "panel", "alternate_admin_accounts")
	if _, err := db.Exec(app.Context(), "ALTER TABLE check_admin_sessions DROP COLUMN payload"); err != nil {
		t.Fatal(err)
	}
	app.Command(legacy).AssertSuccessful()
	assertStrictFailure(t, app, "database.schema", "panel", "check_admin_sessions")
	if ok, err := schema.HasColumn(app.Context(), "check_admin_sessions", "payload"); err != nil || ok {
		t.Fatal("doctor changed schema")
	}
}

func assertStrictFailure(t *testing.T, app *laraveltest.Client, id, conn, table string) {
	t.Helper()
	raw := app.Command(strictDoctor).AssertExitCode(1).Stdout
	var report commands.DoctorReport
	if err := json.Unmarshal([]byte(raw), &report); err != nil || report.OK || report.Summary.Fail == 0 {
		t.Fatalf("invalid failure report: %v\n%s", err, raw)
	}
	for _, check := range report.Checks {
		if check.ID == id && check.Status == "fail" && check.Connection == conn && check.Table == table {
			return
		}
	}
	t.Fatalf("missing %s %s %s: %s", id, conn, table, raw)
}

func TestDoctorStrictDashboardWithoutStorage(t *testing.T) {
	options := appearanceAppOptions(t, flint.New(panelConfig(), flint.Dashboard()), "check_")
	options.Env = options.Env.With(map[string]string{"DATABASE_URL": "", "SESSION_DRIVER": "cookie"})
	options.Drivers = nil
	app := laraveltest.New(t, options)
	raw := app.Command(strictDoctor).AssertSuccessful().Stdout
	if strings.Contains(raw, "database.") {
		t.Fatalf("unexpected storage check: %s", raw)
	}
}

func TestDoctorStrictOptionalStorage(t *testing.T) {
	panel := flint.New(flint.Config{}, flint.IndependentAuth(), flint.Access(), flint.Dashboard(),
		flint.Settings(), flint.Locale(), flint.ProjectAppearance(nil), flint.PersonalTheme(),
		flint.NotificationCenter(), flint.Workspace())
	app := laraveltest.New(t, appearanceAppOptions(t, panel, "opt_"))
	app.Command("migrate --force").AssertSuccessful()
	app.Command(strictDoctor).AssertSuccessful()
	if _, err := db.Exec(app.Context(), "ALTER TABLE opt_inbox_heads RENAME COLUMN position_no TO unused"); err != nil {
		t.Fatal(err)
	}
	assertStrictFailure(t, app, "database.schema", "panel", "opt_inbox_heads")
}
