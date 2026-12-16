package flint_test

import (
	"strings"
	"testing"

	"go.laravel.com/db"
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
	before := h.client.Command(command).AssertFailed().Stdout
	for _, want := range []string{"history.products", "catalog", migrations[1].Name} {
		if !strings.Contains(before, want) {
			t.Fatalf("missing %q in %s", want, before)
		}
	}
	migrate(len(migrations))
	h.client.Command(command).AssertSuccessful()
	disabled, _ := historyBusiness(t, false)
	if report := disabled.client.Command(command).AssertSuccessful().Stdout; strings.Contains(report, "history.products") {
		t.Fatal("doctor requires audit migrations when history is disabled")
	}
}
