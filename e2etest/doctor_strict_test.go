package e2etest_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/inbox"
	"github.com/assurrussa/flint/internal/commands"
	"github.com/assurrussa/flint/operations"
)

const strictDoctor = "flint:doctor --strict --json"

func TestDoctorStrictIndependentLogin(t *testing.T) {
	t.Parallel()
	for _, backend := range []struct {
		name, variable string
		driver         db.Driver
	}{
		{"sqlite", "", sqlite.Driver},
		{"postgres", "FLINT_TEST_DOCTOR_POSTGRES_URL", postgres.Driver},
		{"mysql", "FLINT_TEST_DOCTOR_MYSQL_URL", mysql.Driver},
	} {
		t.Run(backend.name, func(t *testing.T) {
			t.Parallel()
			panel := flint.New(flint.Config{}, adminauth.Module(), flint.Dashboard())
			options := appearanceAppOptions(t, panel, "check_")
			options.Env = options.Env.With(map[string]string{"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4"})
			if backend.variable != "" {
				options.Drivers = []db.Driver{backend.driver}
				dsn := os.Getenv(backend.variable)
				if dsn == "" {
					t.Skip("set " + backend.variable + " to an empty disposable database")
				}
				options.Env = options.Env.With(map[string]string{"DATABASE_URL": dsn})
			}
			verifyStrictLogin(t, options)
		})
	}
}

func verifyStrictLogin(t *testing.T, options laravel.Options) {
	t.Helper()
	app := laraveltest.New(t, options)
	if tables, err := schema.Tables(db.Writer(app.Context())); err != nil || len(tables) != 0 {
		t.Fatal("strict doctor migration test requires an empty disposable database")
	}
	const legacy = "flint:doctor --json"
	before := app.Command(legacy).AssertSuccessful().Stdout
	if strings.Contains(before, `"connection":`) || !strings.Contains(before, `"status": "warn"`) {
		t.Fatalf("legacy report changed: %s", before)
	}
	assertStrictFailure(t, app, "database.migrations", "panel", "")
	// An advisory check must never hide a real failure.
	app.Command(strictDoctor + " --index-prefix=orders:id").AssertExitCode(1).AssertOutputContains("database.migrations")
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
	verifyDoctorIndexPrefix(t, app, first)

	// Same database and ledger, different physical tables.
	wrong := options
	wrong.Packages = []laravel.Package{
		flint.New(flint.Config{TablePrefix: "alternate_"}, adminauth.Module(), flint.Dashboard()),
	}
	other := laraveltest.New(t, wrong)
	other.Command(legacy).AssertSuccessful()
	assertStrictFailure(t, other, "database.schema", "panel", "alternate_admin_accounts")
	if db.From(app.Context()).Dialect() == db.Postgres {
		execConnectionFixture(t, app.Context(), `ALTER TABLE check_admin_sessions RENAME COLUMN payload TO "Payload"`)
		assertStrictFailure(t, app, "database.schema", "panel", "check_admin_sessions")
		execConnectionFixture(t, app.Context(), `ALTER TABLE check_admin_sessions RENAME COLUMN "Payload" TO payload`)
	}
	if _, err := db.Exec(app.Context(), "ALTER TABLE check_admin_sessions DROP COLUMN payload"); err != nil {
		t.Fatal(err)
	}
	app.Command(legacy).AssertSuccessful()
	assertStrictFailure(t, app, "database.schema", "panel", "check_admin_sessions")
	if ok, err := schema.HasColumn(app.Context(), "check_admin_sessions", "payload"); err != nil || ok {
		t.Fatal("doctor changed schema")
	}
}

func verifyDoctorIndexPrefix(t *testing.T, client *laraveltest.Client, legacy string) {
	t.Helper()
	const flag = " --index-prefix=orders:"
	const keys = "organization_id,status,placed,id"
	execConnectionFixture(t, client.Context(),
		"CREATE TABLE orders (id INTEGER PRIMARY KEY, organization_id INT, status VARCHAR(16), placed INT)",
		"CREATE INDEX separate_org ON orders (organization_id)",
		"CREATE INDEX separate_status ON orders (status, placed, id)")
	report := func(columns, want string) {
		t.Helper()
		raw := client.Command(strictDoctor + flag + columns).AssertSuccessful().Stdout
		var result commands.DoctorReport
		if err := json.Unmarshal([]byte(raw), &result); err != nil || !result.OK || result.Summary.Fail != 0 {
			t.Fatalf("doctor result: %v, %s", err, raw)
		}
		for _, check := range result.Checks {
			if check.ID == "database.index-prefix" && check.Table == "orders" && check.Status == want {
				return
			}
		}
		t.Fatalf("missing %s for %s: %s", want, columns, raw)
	}
	report(keys, "warn")
	report("missing", "warn")
	report("id", "ok")
	if idx, err := schema.Indexes(client.Context(), "orders"); err != nil || len(idx) != 3 {
		t.Fatalf("unexpected schema after doctor: %+v, %v", idx, err)
	}
	execConnectionFixture(t, client.Context(), "CREATE INDEX ordered_list ON orders (organization_id, status, placed DESC, id)")
	report(keys, "ok")
	report("organization_id,status", "ok")
	report("status,organization_id", "warn")
	report("organization_id,placed", "warn")
	if got := client.Command(strictDoctor).AssertSuccessful().Stdout; got != legacy {
		t.Fatal("optional prefix changed ordinary diagnostics")
	}
	for _, value := range []string{"orders", "orders:", "orders:id,id", "orders:id,,placed", "orders:sum(id)", "db.orders:id"} {
		client.Command("flint:doctor --index-prefix=" + value).AssertFailed()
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
	panel := flint.New(flint.Config{}, adminauth.Module(adminauth.Config{
		Invitations: true, Security: adminauth.SecurityConfig{Mail: make(accountRecoveryMailbox, 1)},
	}), access.Module(access.Config{Administrators: true}), flint.Dashboard(),
		flint.Settings(), flint.Locale(), flint.ProjectAppearance(nil), flint.PersonalTheme(),
		inbox.Module(), flint.Workspace(), operations.Module(operations.Config{Connection: "database"}))
	app := laraveltest.New(t, appearanceAppOptions(t, panel, "opt_"), laraveltest.Env(map[string]string{
		"APP_URL": recoveryOrigin, "QUEUE_CONNECTION": "database", "WORKFLOW_STORE": "database",
	}))
	app.Command("migrate --force").AssertSuccessful()
	checkStrictColumns(t, app, "opt_admin_owners", "member_key")
	checkStrictColumns(t, app, "opt_rbac_roles", "role_id", "display_name")
	checkStrictColumns(t, app, "opt_rbac_grants", "scope_kind", "scope_id")
	checkStrictColumns(t, app, "opt_inbox_heads", "position_no")
	checkStrictColumns(t, app, "opt_admin_invites", "delivery_id", "language", "brand")
	checkStrictColumns(t, app, "opt_operations", "next_at", "expires_at")
	execConnectionFixture(t, app.Context(),
		"ALTER TABLE opt_rbac_roles RENAME TO actual_roles",
		"CREATE VIEW opt_rbac_roles AS SELECT * FROM actual_roles")
	assertStrictFailure(t, app, "database.schema", "panel", "opt_rbac_roles")
}

func TestDoctorStrictMCPTransports(t *testing.T) {
	mixed, _ := setupMCPTransports(t, "", nil, remoteConfig())
	checkStrictColumns(t, mixed.app, bootstrapGuardPrefix+"mcp_keys", "verified_mfa", "expires_at")
	remote := remoteConfig()
	remote.Stdio = false
	only, _ := setupMCPTransports(t, "", nil, remote)
	checkStrictColumns(t, only.app, bootstrapGuardPrefix+"mcp_remote_grants", "verified_mfa", "expires_at")
}

func checkStrictColumns(t *testing.T, app *laraveltest.Client, table string, columns ...string) {
	t.Helper()
	rename := func(from, to string) {
		t.Helper()
		if err := schema.Alter(app.Context(), table, func(b *schema.Blueprint) { b.RenameColumn(from, to) }); err != nil {
			t.Fatal(err)
		}
	}
	app.Command(strictDoctor).AssertSuccessful()
	for _, column := range columns {
		rename(column, "unused")
		assertStrictFailure(t, app, "database.schema", "panel", table)
		rename("unused", column)
	}
	app.Command(strictDoctor).AssertSuccessful()
}
