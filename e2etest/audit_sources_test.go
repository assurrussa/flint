package e2etest_test

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"sync/atomic"
	"testing"

	audit "github.com/assurrussa/laravel-go-audit"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"

	"github.com/assurrussa/flint/history"
	"github.com/assurrussa/flint/resource"
)

func TestAuditSources(t *testing.T) {
	t.Parallel()
	conn, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(t.TempDir(), "shops.sqlite")}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	var hidden atomic.Bool
	h := historyFixtureOn(t, true, conn, history.AuditSource{Key: "panel", Label: "Staff"},
		history.AuditSource{Key: "business", Label: "Catalog", Connection: conn, Authorize: func(ctx context.Context) error {
			if hidden.Load() || db.From(ctx).Pool() == conn.Pool() {
				return resource.ErrForbidden
			}
			return nil
		}})
	ctx := h.actor()
	m := db.Migrator{DB: conn, Migrations: h.journal.Migrations()}
	if _, err = m.Migrate(conn.Context(ctx)); err != nil {
		t.Fatal(err)
	}
	if _, err = h.panel.Records().Update(ctx, "products", "1", resource.UpdateCommand{
		Revision: "1", Values: map[string]any{"price": 42},
	}); err != nil {
		t.Fatal(err)
	}
	// A copied record ID on the wrong pool must not acquire the real subject's access.
	err = db.Transaction(ctx, func(tx context.Context) error {
		return h.journal.Append(tx, audit.Entry{
			Resource: "products", RecordID: "1", Kind: audit.Updated,
			Scope: "team/north", Source: audit.API, Outcome: audit.Success, Action: "wrong_pool",
			Before: map[string]any{"price": 1}, After: map[string]any{"price": 2},
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	f := history.AuditFilter{Database: "business", Source: audit.API}
	page, err := h.panel.History().AuditEvents(ctx, f)
	if err != nil || len(page.Entries) != 1 || page.Entries[0].RecordID != "1" {
		t.Fatalf("business: %v %v", page, err)
	}
	for _, filter := range []history.AuditFilter{{Database: "panel"}, {Database: "business", Source: audit.Panel}} {
		if got, err := h.panel.History().AuditEvents(ctx, filter); err != nil || len(got.Entries) != 0 {
			t.Fatalf("filters: %v %v", got, err)
		}
	}
	const route = "/manage/audit-log"
	h.client.Get(route+"?database=business").AssertOK().AssertProp("audit.database", "business").
		AssertProp("audit.databases.1.label", "Catalog").AssertDontSee("wrong_pool")
	h.client.Get(route + "?database=missing").AssertStatus(http.StatusForbidden)
	hidden.Store(true)
	h.client.Get(route).AssertOK().AssertPropMissing("audit.databases").AssertDontSee("Catalog")
	h.client.Get(route + "?database=business").AssertStatus(http.StatusForbidden)
	if _, err = h.panel.History().AuditEvents(ctx, f); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("source permission: %v", err)
	}
}

func TestAuditSourcesRejectNestedBusinessWriterBeforeAuthorization(t *testing.T) {
	t.Parallel()
	conn, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(t.TempDir(), "inventory.sqlite")}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	h := historyFixtureOn(t, true, conn, history.AuditSource{
		Key: "panel", Label: "Staff", Authorize: func(c context.Context) error {
			if db.From(c).Pool() == conn.Pool() {
				t.Fatal("source policy received the business connection")
			}
			return nil
		},
	})
	ctx := h.actor()
	migrator := db.Migrator{DB: conn, Migrations: h.journal.Migrations()}
	if _, err = migrator.Migrate(conn.Context(ctx)); err != nil {
		t.Fatal(err)
	}
	called := false
	ctx = context.WithValue(ctx, historyWriteHook{}, func(tx context.Context) error {
		called = true
		if _, err := h.panel.History().AuditEvents(tx, history.AuditFilter{}); !errors.Is(err, resource.ErrForbidden) {
			t.Fatalf("nested source selection: %v", err)
		}
		return nil
	})
	if _, err = h.panel.Records().Update(ctx, "products", "1", resource.UpdateCommand{
		Revision: "1", Values: map[string]any{"price": 42},
	}); err != nil || !called {
		t.Fatalf("update: called=%v, err=%v", called, err)
	}
	if page, err := h.panel.History().AuditEvents(ctx, history.AuditFilter{}); err != nil || len(page.Entries) != 0 {
		t.Fatalf("application journal: %+v, %v", page, err)
	}
}
