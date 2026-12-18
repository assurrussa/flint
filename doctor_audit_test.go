package flint_test

import (
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"

	"github.com/assurrussa/flint"
)

func TestDoctorChecksEachJournalOnItsOwnPool(t *testing.T) {
	h, business := historyBusiness(t, true)
	migrations := h.journal.Migrations()
	migrate := func(n int) {
		t.Helper()
		m := db.Migrator{DB: db.From(business), Migrations: migrations[:n]}
		if _, err := m.Migrate(business); err != nil {
			t.Fatal(err)
		}
	}
	// Application migrations have already run. A partial business schema still fails.
	migrate(1)
	const command = "flint:doctor --json"
	assertStrictFailure(t, h.client, "database.migrations", "catalog", "")
	before := h.client.Command(command).AssertFailed().Stdout
	for _, want := range []string{"history.products", "catalog", migrations[1].Name} {
		if !strings.Contains(before, want) {
			t.Fatalf("missing %q in %s", want, before)
		}
	}
	migrate(len(migrations))
	h.client.Command(strictDoctor).AssertSuccessful()
	h.client.Command(command).AssertSuccessful()
	disabled, _ := historyBusiness(t, false)
	if report := disabled.client.Command(command).AssertSuccessful().Stdout; strings.Contains(report, "history.products") {
		t.Fatal("doctor requires audit migrations when history is disabled")
	}
}

func TestDoctorChecksStandaloneAuditSourceAndMissingTable(t *testing.T) {
	conn, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(t.TempDir(), "reports.sqlite")}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	h := historyFixtureOn(t, true, nil, flint.AuditSource{Key: "reports", Label: "Reports", Connection: conn})
	const command = "flint:doctor --json"
	assertFailure := func() {
		t.Helper()
		report := h.client.Command(command).AssertFailed().Stdout
		if !strings.Contains(report, "audit.source.reports") || strings.Contains(report, "reports.sqlite") {
			t.Fatalf("missing or sensitive audit source diagnostics: %s", report)
		}
	}
	assertFailure()
	ctx := conn.Context(h.actor())
	migrator := db.Migrator{DB: conn, Migrations: h.journal.Migrations()}
	if _, err = migrator.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	h.client.Command(command).AssertSuccessful()
	if _, err = db.Exec(ctx, "ALTER TABLE audit_events RENAME COLUMN lifecycle TO unused"); err != nil {
		t.Fatal(err)
	}
	assertStrictFailure(t, h.client, "database.schema", "reports", "audit_events")
	if _, err = db.Exec(ctx, "ALTER TABLE audit_events RENAME COLUMN unused TO lifecycle"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, "ALTER TABLE audit_versions RENAME TO hidden_versions"); err != nil {
		t.Fatal(err)
	}
	assertFailure()
	assertStrictFailure(t, h.client, "database.schema", "reports", "audit_versions")
}
