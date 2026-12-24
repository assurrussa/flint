package commands //nolint:testpackage // Exercise metadata reads against a closed writer with a live replica.

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"

	"github.com/assurrussa/flint/internal/importing"
)

func TestStrictDoctorUsesPrimaryAndRedactsErrors(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	const secret = "secret-writer-url"
	conn, err := db.Open(db.Config{
		URL:       "sqlite://" + filepath.Join(t.TempDir(), secret+".sqlite"),
		ReadHosts: []string{"sqlite://" + filepath.Join(t.TempDir(), "replica.sqlite")},
	}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	ctx := conn.Context(t.Context())
	if _, err := db.Exec(db.Writer(ctx), "CREATE TABLE deployed (id INTEGER)"); err != nil {
		t.Fatal(err)
	}
	tables := map[string][]string{"deployed": {"id"}}
	if check := inspectWriter(ctx, conn, "panel", nil, "", tables); check.Status != statusOK {
		t.Fatalf("unexpected writer result: %+v", check)
	}
	if err := conn.Pool().Close(); err != nil {
		t.Fatal(err)
	}
	check := inspectWriter(ctx, conn, "panel", nil, "", tables)
	raw, err := json.Marshal(check)
	if err != nil || check.Status != statusFail || check.ID != checkDBConnection || strings.Contains(string(raw), secret) ||
		strings.Contains(string(raw), "database is closed") {
		t.Fatalf("unsafe or inaccurate diagnostic: %s", raw)
	}
}

func TestStrictDoctorMissingWriter(t *testing.T) {
	checks := strictStorage(t.Context(), DoctorSnapshot{
		MigrationNames: []string{"primary"},
		histories:      []auditTarget{{name: "history"}},
		imports:        []importTarget{{resource: "products", queued: true}},
	})
	if len(checks) != 3 {
		t.Fatalf("expected three independent failures: %v", checks)
	}
	for _, check := range checks {
		if check.ID != checkDBConnection || check.Status != statusFail || check.Connection == "" {
			t.Fatalf("unexpected diagnostic: %+v", check)
		}
	}
}

func TestStrictDoctorRequiresExecutionStorageOnlyWithOperations(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	conn, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(t.TempDir(), "business.sqlite")}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	const prefix = "shop_"
	migrator := db.Migrator{DB: conn, Migrations: importing.RequiredBusinessMigrations(prefix, false)}
	if _, err := migrator.Migrate(conn.Context(t.Context())); err != nil {
		t.Fatal(err)
	}
	s := DoctorSnapshot{
		TablePrefix: prefix,
		imports:     []importTarget{{resource: "products", connection: conn, queued: true}},
	}
	checks := strictStorage(t.Context(), s)
	if len(checks) != 1 || checks[0].Status != statusOK {
		t.Fatalf("unexpected execution requirement for synchronous imports: %+v", checks)
	}
	s.Modules = []string{"flint.operations"}
	checks = strictStorage(t.Context(), s)
	if len(checks) != 1 || checks[0].Status != statusFail || checks[0].ID != checkDBMigrations {
		t.Fatalf("missing execution migration not detected: %+v", checks)
	}
}
