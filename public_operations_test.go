package flint_test

import (
	"context"
	"errors"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func TestHistoryCursorReauthorizesEveryPage(t *testing.T) {
	h := newHistoryFixture(t, true)
	for price := int64(11); price <= 31; price++ {
		externalPrice(t, h, price)
	}
	ctx := h.actor()
	first, err := h.panel.ReadRecordHistoryCursor(ctx, "products", "1", "")
	if err != nil || len(first.Entries) != 20 || first.Next == "" {
		t.Fatalf("first page: %d entries, cursor %q, %v", len(first.Entries), first.Next, err)
	}
	reader := flint.WithPrincipal(h.client.Context(), flint.Principal{Namespace: "staff", Subject: "reader"})
	if _, err := h.panel.ReadRecordHistoryCursor(reader, "products", "1", first.Next); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("another actor used the cursor: %v", err)
	}
	if _, err := h.panel.ReadRecordHistoryCursor(ctx, "products", "1", "broken"); !errors.Is(err, resource.ErrInvalidQuery) {
		t.Fatalf("invalid cursor: %v", err)
	}
	second, err := h.panel.ReadRecordHistoryCursor(ctx, "products", "1", first.Next)
	if err != nil || len(second.Entries) != 1 || second.Next != "" || second.Entries[0].ID != "1" {
		t.Fatalf("last page: %+v, %v", second, err)
	}
	if _, err := db.Exec(ctx, "UPDATE history_products SET team='south' WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.panel.ReadRecordHistoryCursor(ctx, "products", "1", first.Next); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("out of scope: %v", err)
	}
}

func TestDirectRecordActionChecksRevisionAndAdmission(t *testing.T) {
	cfg := panelConfig()
	revoked := false
	cfg.Authorize = func(context.Context, flint.Principal) error {
		if revoked {
			return resource.ErrForbidden
		}
		return nil
	}
	calls := 0
	action := flint.Action[historyProduct]("raise", "Raise price").
		Authorize(func(context.Context, historyProduct) error { return nil }).
		Writes("price").Handle(func(_ context.Context, row historyProduct) (map[string]any, error) {
		calls++
		return map[string]any{"price": row.Price + 1}, nil
	})
	p := flint.New(cfg, flint.CRUD(flint.Model(flint.Resource[historyProduct]{
		Key: "products", Title: "Products", Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{fields.Integer("price", "Price", fields.Editable())},
	}, flint.ModelOptions[historyProduct]{
		Scope:         func(_ context.Context, q *model.Builder[historyProduct]) *model.Builder[historyProduct] { return q },
		Authorize:     func(context.Context, resource.Operation, *historyProduct) error { return nil },
		RecordActions: []flint.RecordAction[historyProduct]{action},
	})))
	client := laraveltest.New(t, appearanceAppOptions(t, p, "direct_"))
	ctx := flint.WithPrincipal(client.Context(), flint.Principal{Namespace: "staff", Subject: "staff"})
	for _, sql := range []string{
		"CREATE TABLE history_products (id INTEGER PRIMARY KEY, price INTEGER, revision INTEGER, name TEXT, secret TEXT, team TEXT)",
		"INSERT INTO history_products VALUES (1, 10, 1, 'First', 'private', 'north')",
	} {
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	run := func(rev string) error { return p.RunRecordAction(ctx, "products", "1", "raise", rev) }
	if err := run("1"); err != nil {
		t.Fatal(err)
	}
	if err := run("1"); !errors.As(err, new(*resource.ConflictError)) {
		t.Fatalf("stale revision: %v", err)
	}
	slot := resource.UploadTarget{Resource: "products", RecordID: "1", Field: "price"}
	if _, err := p.CompleteRichTextUpload(ctx, slot, "invalid"); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("unregistered attachment target: %v", err)
	}
	revoked = true
	if err := run("2"); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("revoked action: %v", err)
	}
	if _, err := p.CompleteRichTextUpload(ctx, slot, "invalid"); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("revoked upload: %v", err)
	}
	row, err := model.Query[historyProduct]().Find(ctx, 1)
	if err != nil || row.Price != 11 || row.Revision != 2 || calls != 1 {
		t.Fatalf("row %+v, calls %d, error %v", row, calls, err)
	}
}
