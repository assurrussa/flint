package e2etest_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	audit "github.com/assurrussa/laravel-go-audit"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/history"
	"github.com/assurrussa/flint/profile"
)

func TestDoctorChecksEachJournalOnItsOwnPool(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
	conn, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(t.TempDir(), "reports.sqlite")}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	h := historyFixtureOn(t, true, nil, history.AuditSource{Key: "reports", Label: "Reports", Connection: conn})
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

func TestDoctorStrictPanelJournalWriters(t *testing.T) {
	staff := testStaffProfileOptions()
	staff.ID = "employees"
	reports := reportResource(10000, nil, func(context.Context) error { return nil })
	for _, tc := range []struct {
		name   string
		module flint.Module
	}{
		{"export", flint.CRUD(reports)},
		{"staff", profile.StaffModule(staff)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := panelConfig()
			cfg.ClientFS = nil
			cfg.Journal = audit.New(audit.Config{Prefix: "logs_"})
			panel := flint.New(cfg, flint.Dashboard(), tc.module)
			opts := appearanceAppOptions(t, panel, "fixture_")
			opts.Migrations = cfg.Journal.Migrations()
			app := laraveltest.New(t, opts)
			const legacy = "flint:doctor --json"
			app.Command(legacy).AssertSuccessful()
			assertStrictFailure(t, app, "database.migrations", "panel", "")
			app.Command("migrate --force").AssertSuccessful()
			app.Command(strictDoctor).AssertSuccessful()
			execConnectionFixture(t, app.Context(), "ALTER TABLE logs_events RENAME COLUMN lifecycle TO unused")
			assertStrictFailure(t, app, "database.schema", "panel", "logs_events")
			app.Command(legacy).AssertSuccessful()
		})
	}
}

func TestDoctorStrictBusinessOnlyJournal(t *testing.T) {
	t.Parallel()
	conn, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(t.TempDir(), "catalog.sqlite")}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	cfg := panelConfig()
	cfg.ClientFS = nil
	cfg.Journal = audit.New(audit.Config{})
	panel := flint.New(cfg, flint.Dashboard(), flint.CRUD(historyResourceOn(conn)))
	app := laraveltest.New(t, appearanceAppOptions(t, panel, "fixture_"))
	assertStrictFailure(t, app, "database.migrations", "catalog", "")
	migrator := db.Migrator{DB: conn, Migrations: cfg.Journal.Migrations()}
	if _, err := migrator.Migrate(conn.Context(app.Context())); err != nil {
		t.Fatal(err)
	}
	app.Command(strictDoctor).AssertSuccessful()
}
