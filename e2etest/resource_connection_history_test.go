package e2etest_test

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	audit "github.com/assurrussa/laravel-go-audit"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/history"
	"github.com/assurrussa/flint/resource"
)

func historyBusiness(t *testing.T, enabled bool) (historyFixture, context.Context) {
	t.Helper()
	conn, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(t.TempDir(), "catalog.sqlite")}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	h := historyFixtureOn(t, enabled, conn)
	return h, conn.Context(h.actor())
}

func TestResourceConnectionHistory(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) {
		h, business := historyBusiness(t, true)
		checkBusinessHistory(h.actor(), business, t, h)
	})
	for _, backend := range []struct {
		name, variable string
		driver         db.Driver
	}{
		{"postgres", "FLINT_TEST_RESOURCE_POSTGRES_URL", postgres.Driver},
		{"mysql", "FLINT_TEST_RESOURCE_MYSQL_URL", mysql.Driver},
	} {
		t.Run(backend.name, func(t *testing.T) {
			dsn := os.Getenv(backend.variable)
			if dsn == "" {
				t.Skip("set " + backend.variable + " to a disposable database")
			}
			conn, err := db.Open(db.Config{URL: dsn}, backend.driver)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = conn.Close() })
			h := historyFixtureOn(t, true, conn)
			checkBusinessHistory(h.actor(), conn.Context(h.actor()), t, h)
		})
	}
}

func checkBusinessHistory(ctx, business context.Context, t *testing.T, h historyFixture) {
	t.Helper()
	change := func(c context.Context, revision, name string) error {
		_, err := h.panel.Records().Update(c, "products", "1", resource.UpdateCommand{
			Revision: revision, Values: map[string]any{"name": name},
		})
		return err
	}
	if err := change(ctx, "1", "No migration"); err == nil || !strings.Contains(err.Error(), "catalog") ||
		!strings.Contains(err.Error(), "products") {
		t.Fatalf("missing migrations: %v", err)
	}
	for _, m := range h.journal.Migrations() {
		if err := m.Run(business); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Transaction(ctx, func(tx context.Context) error { return change(tx, "1", "Foreign transaction") }); err == nil {
		t.Fatal("joined app transaction")
	}
	execConnectionFixture(t, business,
		"ALTER TABLE audit_versions RENAME TO hidden_versions")
	if err := change(ctx, "1", "Rollback"); err == nil || !strings.Contains(err.Error(), "audit_versions") {
		t.Fatalf("snapshot failure: %v", err)
	}
	assertConnectionCount(t, business, "audit_events", 0)
	execConnectionFixture(t, business, "ALTER TABLE hidden_versions RENAME TO audit_versions")
	if err := change(context.WithValue(ctx, skipHistory{}, true), "1", "Skip"); err != nil {
		t.Fatal(err)
	}
	assertConnectionCount(t, business, "audit_events", 0)
	assertConnectionCount(t, business, "audit_versions", 0)
	if err := change(ctx, "2", "Tracked"); err != nil {
		t.Fatal(err)
	}
	if err := change(ctx, "3", "Changed"); err != nil {
		t.Fatal(err)
	}
	page, err := h.panel.History().Read(ctx, "products", "1", "")
	if err != nil || len(page.Entries) != 2 {
		t.Fatalf("history: %+v %v", page, err)
	}
	from, to := page.Entries[1].ID, page.Entries[0].ID
	diff, err := h.panel.History().Compare(ctx, "products", "1", from, to)
	if err != nil || len(diff) != 1 || diff[0].Before != "Tracked" {
		t.Fatalf("compare: %+v %v", diff, err)
	}
	reader := flint.WithPrincipal(ctx, flint.Principal{Namespace: "staff", Subject: "reader"})
	cmd := history.RestoreCommand{Version: from, Revision: "4", Fields: []string{"name"}}
	if _, err = h.panel.History().Restore(reader, "products", "1", cmd); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("restore permission: %v", err)
	}
	if _, err = h.panel.History().Restore(ctx, "products", "1", cmd); err != nil {
		t.Fatal(err)
	}
	const path = "/manage/products/1/history"
	h.client.WithHeader("X-User", "reader").Get(path).AssertStatus(http.StatusForbidden)
	h.client.PostJSON(path+"/view", map[string]any{}).AssertOK()
	page, err = h.panel.History().Read(ctx, "products", "1", "")
	if err != nil || len(page.Entries) != 4 || page.Entries[0].Kind != audit.Viewed ||
		page.Entries[1].Kind != "record.version_restored" || page.Revision != "5" {
		t.Fatalf("restored history: %+v %v", page, err)
	}
	assertConnectionCount(t, business, "audit_versions", 3)
	assertConnectionCount(t, ctx, "audit_events", 0)
}

func TestResourceConnectionHistoryDisabled(t *testing.T) {
	h, _ := historyBusiness(t, false)
	if _, err := h.panel.Records().Update(h.actor(), "products", "1", resource.UpdateCommand{
		Revision: "1", Values: map[string]any{"name": "No journal"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.panel.History().Read(h.actor(), "products", "1", ""); !errors.Is(err, flint.ErrOperationUnavailable) {
		t.Fatalf("history enabled: %v", err)
	}
}
