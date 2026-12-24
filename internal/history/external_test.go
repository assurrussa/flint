//go:build !flintfast

package history_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/history"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type extInvoice struct {
	ID       int64  `db:"id,pk"`
	Number   string `db:"number"`
	Status   string `db:"status"`
	Secret   string `db:"secret"`
	Tenant   string `db:"tenant"`
	Revision int64  `db:"revision"`
}

func (extInvoice) TableName() string { return "ext_invoices" }

type fakeListOnlySource struct {
	pages map[string]laravelmodel.ExternalHistoryPage
}

func (f fakeListOnlySource) List(_ context.Context, q laravelmodel.HistoryQuery) (laravelmodel.ExternalHistoryPage, error) {
	return f.pages[q.Cursor], nil
}

type fakeFinderSource struct {
	fakeListOnlySource
	byID map[string]laravelmodel.ExternalHistoryEntry
}

func (f fakeFinderSource) Find(_ context.Context, _, _, versionID string) (laravelmodel.ExternalHistoryEntry, error) {
	entry, ok := f.byID[versionID]
	if !ok {
		return laravelmodel.ExternalHistoryEntry{}, resource.ErrNotFound
	}
	return entry, nil
}

func setupExtInvoiceApp(t *testing.T) context.Context {
	t.Helper()
	tmp := t.TempDir()
	client := laraveltest.New(t, laravel.Options{
		Drivers: []db.Driver{sqlite.Driver},
	}, laraveltest.Env(map[string]string{
		"APP_KEY":      crypt.GenerateKey(crypt.AES256CBC),
		"DATABASE_URL": "sqlite:" + filepath.Join(tmp, "ext-history.sqlite"),
	}))
	if _, err := db.Exec(client.Context(), `CREATE TABLE ext_invoices (
		id INTEGER PRIMARY KEY,
		number TEXT NOT NULL,
		status TEXT NOT NULL,
		secret TEXT NOT NULL,
		tenant TEXT NOT NULL,
		revision INTEGER NOT NULL DEFAULT 1
	)`); err != nil {
		t.Fatal(err)
	}
	row := extInvoice{ID: 1, Number: "INV-100", Status: "paid", Secret: "top-secret", Tenant: "org/1", Revision: 2}
	if err := model.Create(client.Context(), &row); err != nil {
		t.Fatal(err)
	}
	return client.Context()
}

func TestExternalHistoryAllowlistMaskingCapsScopeAndCursor(t *testing.T) {
	ctx := setupExtInvoiceApp(t)
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)

	oversized := strings.Repeat("x", 70*1024)
	manyEntries := make([]laravelmodel.ExternalHistoryEntry, 0, 55)
	// First entry: valid scope, contains allowed field, masked field, AND undeclared secret field.
	manyEntries = append(manyEntries, laravelmodel.ExternalHistoryEntry{
		ID:        "evt-2",
		Kind:      "record.updated",
		Actor:     "ext/worker",
		Source:    "queue",
		Outcome:   "success",
		Scope:     "org/1",
		Revision:  "2",
		CreatedAt: now,
		Before:    map[string]any{"status": "draft", "secret": "old-secret", "undeclared": "leak-a"},
		After:     map[string]any{"status": "paid", "secret": "new-secret", "undeclared": "leak-b"},
	})
	// Second entry: cross-tenant scope mismatch -> MUST be dropped!
	manyEntries = append(manyEntries, laravelmodel.ExternalHistoryEntry{
		ID:        "evt-other-tenant",
		Kind:      "record.updated",
		Actor:     "ext/worker",
		Source:    "queue",
		Outcome:   "success",
		Scope:     "org/2",
		CreatedAt: now.Add(-time.Minute),
		Before:    map[string]any{"status": "draft"},
		After:     map[string]any{"status": "hacked"},
	})
	// Third entry: oversized > 64 KiB snapshot -> header kept, snapshots stripped!
	manyEntries = append(manyEntries, laravelmodel.ExternalHistoryEntry{
		ID:               "evt-huge",
		Kind:             "record.updated",
		Actor:            "ext/worker",
		Source:           "queue",
		Outcome:          "success",
		Scope:            "org/1",
		CreatedAt:        now.Add(-2 * time.Minute),
		After:            map[string]any{"status": oversized},
		CompleteSnapshot: true,
	})
	for i := range 52 {
		manyEntries = append(manyEntries, laravelmodel.ExternalHistoryEntry{
			ID:        "evt-pad-" + string(rune('a'+(i%26))) + string(rune('0'+(i/26))),
			Kind:      "record.updated",
			Actor:     "ext/worker",
			Source:    "api",
			Outcome:   "success",
			Scope:     "org/1",
			CreatedAt: now.Add(-time.Duration(i+3) * time.Minute),
		})
	}

	src := fakeListOnlySource{
		pages: map[string]laravelmodel.ExternalHistoryPage{
			"": {Entries: manyEntries, Next: "opaque:cursor:page2"},
			"opaque:cursor:page2": {
				Entries: []laravelmodel.ExternalHistoryEntry{{
					ID:        "evt-page2",
					Kind:      "record.created",
					Actor:     "ext/worker",
					Source:    "api",
					Outcome:   "success",
					Scope:     "org/1",
					CreatedAt: now.Add(-time.Hour),
				}},
			},
		},
	}

	compiled, err := laravelmodel.Compile(resource.Definition[extInvoice]{
		Key:         "invoices",
		Title:       "Invoices",
		Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{
			fields.Text("number", "Number", fields.Editable()),
			fields.Text("status", "Status", fields.Editable()),
			fields.Text("secret", "Secret", fields.Editable()),
		},
	}, laravelmodel.Options[extInvoice]{
		Scope: func(_ context.Context, q *model.Builder[extInvoice]) *model.Builder[extInvoice] {
			return q.WhereGt("id", int64(0))
		},
		Authorize: func(context.Context, resource.Operation, *extInvoice) error { return nil },
		History: laravelmodel.History[extInvoice]().
			Fields("status", "secret").
			Mask("secret").
			Scope(func(_ context.Context, row extInvoice) (string, error) { return row.Tenant, nil }).
			AuthorizeView(func(context.Context, extInvoice) error { return nil }).
			ExternalSource(src),
	})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}

	// Open works WITHOUT laravel-go-audit Journal in ctx!
	view, err := history.Open(ctx, compiled, "1", "en")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if view.CanCompare() {
		t.Fatal("list-only source must not report CanCompare() == true")
	}

	page, err := view.ListCursor(ctx, "")
	if err != nil {
		t.Fatalf("ListCursor: %v", err)
	}
	// Page size cap is 50 input entries; 1 cross-scope entry was dropped => 49 emitted.
	if len(page.Entries) != 49 {
		t.Fatalf("len(Entries) = %d, want 49 (50 cap minus 1 dropped cross-scope)", len(page.Entries))
	}
	if page.Next != "opaque:cursor:page2" {
		t.Fatalf("Next = %q, want opaque:cursor:page2", page.Next)
	}
	// First entry must expose ONLY "status" change; masked "secret" and undeclared key MUST NOT appear!
	first := page.Entries[0]
	if first.ID != "evt-2" || len(first.Changes) != 1 || first.Changes[0].Key != "status" {
		t.Fatalf("allowlist/mask violated: %+v", first)
	}
	// Cross-tenant entry must never appear.
	for _, entry := range page.Entries {
		if entry.ID == "evt-other-tenant" {
			t.Fatal("cross-scope entry leaked into external history")
		}
	}
	// Oversized entry keeps header but drops snapshot/changes/version.
	huge := page.Entries[1]
	if huge.ID != "evt-huge" || len(huge.Changes) != 0 || huge.Version {
		t.Fatalf("oversized entry should strip snapshots and forbid version: %+v", huge)
	}

	// Opaque string cursor fetches page 2.
	page2, err := view.ListCursor(ctx, page.Next)
	if err != nil || len(page2.Entries) != 1 || page2.Entries[0].ID != "evt-page2" {
		t.Fatalf("page2 = %+v, err=%v", page2, err)
	}

	// Oversized or control-char cursor rejected with ErrInvalidQuery.
	if _, err := view.ListCursor(ctx, strings.Repeat("a", 257)); !errors.Is(err, resource.ErrInvalidQuery) {
		t.Fatalf("overlong cursor want ErrInvalidQuery, got %v", err)
	}
	if _, err := view.ListCursor(ctx, "bad\ncursor"); !errors.Is(err, resource.ErrInvalidQuery) {
		t.Fatalf("control-char cursor want ErrInvalidQuery, got %v", err)
	}
	// Compare fails cleanly with ErrNotFound when HistoryVersionFinder is not implemented.
	if _, err := view.Compare(ctx, "evt-2", "evt-page2"); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("Compare without finder want ErrNotFound, got %v", err)
	}
}

func TestExternalHistoryCompleteSnapshotGuardForRestore(t *testing.T) {
	ctx := setupExtInvoiceApp(t)
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)

	partial := laravelmodel.ExternalHistoryEntry{
		ID:               "v-partial",
		Kind:             "record.updated",
		Actor:            "ext/worker",
		Source:           "api",
		Outcome:          "success",
		Scope:            "org/1",
		Revision:         "1",
		CreatedAt:        now.Add(-2 * time.Minute),
		After:            map[string]any{"status": "draft"},
		CompleteSnapshot: false,
	}
	complete := laravelmodel.ExternalHistoryEntry{
		ID:               "v-complete",
		Kind:             "record.updated",
		Actor:            "ext/worker",
		Source:           "api",
		Outcome:          "success",
		Scope:            "org/1",
		Revision:         "1",
		CreatedAt:        now.Add(-time.Minute),
		After:            map[string]any{"status": "draft", "number": "INV-100"},
		CompleteSnapshot: true,
	}
	src := fakeFinderSource{
		fakeListOnlySource: fakeListOnlySource{
			pages: map[string]laravelmodel.ExternalHistoryPage{
				"": {Entries: []laravelmodel.ExternalHistoryEntry{complete, partial}},
			},
		},
		byID: map[string]laravelmodel.ExternalHistoryEntry{
			"v-partial":  partial,
			"v-complete": complete,
		},
	}

	compiled, err := laravelmodel.Compile(resource.Definition[extInvoice]{
		Key:         "invoices",
		Title:       "Invoices",
		Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{
			fields.Text("number", "Number", fields.Editable()),
			fields.Text("status", "Status", fields.Editable()),
		},
	}, laravelmodel.Options[extInvoice]{
		Scope: func(_ context.Context, q *model.Builder[extInvoice]) *model.Builder[extInvoice] {
			return q.WhereGt("id", int64(0))
		},
		Authorize: func(context.Context, resource.Operation, *extInvoice) error { return nil },
		History: laravelmodel.History[extInvoice]().
			Fields("number", "status").
			Scope(func(_ context.Context, row extInvoice) (string, error) { return row.Tenant, nil }).
			AuthorizeView(func(context.Context, extInvoice) error { return nil }).
			AllowRestore().
			AuthorizeRestore(func(context.Context, extInvoice) error { return nil }).
			ExternalSource(src),
	})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}

	view, err := history.Open(ctx, compiled, "1", "en")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	page, err := view.ListCursor(ctx, "")
	if err != nil {
		t.Fatalf("ListCursor: %v", err)
	}
	if !page.Entries[0].Version || page.Entries[1].Version {
		t.Fatalf("expected only CompleteSnapshot entry marked Version=true: %+v", page.Entries)
	}

	// Partial snapshot MUST be rejected for Preview & Restore!
	if _, err := view.Preview(ctx, "v-partial"); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("Preview partial want ErrForbidden, got %v", err)
	}
	if _, err := view.Restore(ctx, history.RestoreCommand{
		Version: "v-partial", Revision: "2", Fields: []string{"status"},
	}); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("Restore partial want ErrForbidden, got %v", err)
	}

	// Complete snapshot previews & restores cleanly!
	preview, err := view.Preview(ctx, "v-complete")
	if err != nil || len(preview.Changes) != 1 || preview.Changes[0].Key != "status" || preview.Changes[0].After != "draft" {
		t.Fatalf("Preview complete: %+v, err=%v", preview, err)
	}
	outcome, err := view.Restore(ctx, history.RestoreCommand{
		Version: "v-complete", Revision: "2", Fields: []string{"status"},
	})
	if err != nil || outcome.Record.Values["status"] != "draft" || outcome.Record.Revision != "3" {
		t.Fatalf("Restore complete: %+v, err=%v", outcome, err)
	}
}
