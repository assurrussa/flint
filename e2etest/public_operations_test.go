package e2etest_test

import (
	"context"
	"errors"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/ext"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func TestHistoryCursorReauthorizesEveryPage(t *testing.T) {
	t.Parallel()
	h := newHistoryFixture(t, true)
	for price := int64(11); price <= 31; price++ {
		externalPrice(t, h, price)
	}
	ctx := h.actor()
	first, err := h.panel.History().Read(ctx, "products", "1", "")
	if err != nil || len(first.Entries) != 20 || first.Next == "" {
		t.Fatalf("first page: %d entries, cursor %q, %v", len(first.Entries), first.Next, err)
	}
	reader := flint.WithPrincipal(h.client.Context(), flint.Principal{Namespace: "staff", Subject: "reader"})
	if _, err := h.panel.History().Read(reader, "products", "1", first.Next); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("another actor used the cursor: %v", err)
	}
	if _, err := h.panel.History().Read(ctx, "products", "1", "broken"); !errors.Is(err, resource.ErrInvalidQuery) {
		t.Fatalf("invalid cursor: %v", err)
	}
	second, err := h.panel.History().Read(ctx, "products", "1", first.Next)
	if err != nil || len(second.Entries) != 1 || second.Next != "" || second.Entries[0].ID != "1" {
		t.Fatalf("last page: %+v, %v", second, err)
	}
	if _, err := db.Exec(ctx, "UPDATE history_products SET team='south' WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.panel.History().Read(ctx, "products", "1", first.Next); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("out of scope: %v", err)
	}
}

func TestDirectRecordActionChecksRevisionAndAdmission(t *testing.T) {
	t.Parallel()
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

		Scope:     func(_ context.Context, q *model.Builder[historyProduct]) *model.Builder[historyProduct] { return q },
		Authorize: func(context.Context, resource.Operation, *historyProduct) error { return nil },
		Actions:   []flint.RecordAction[historyProduct]{action},
	},
	)))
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
	run := func(rev string) error {
		_, err := p.Records().RunAction(ctx, "products", "1", "raise", resource.ActionCommand{Revision: rev})
		return err
	}
	if err := run("1"); err != nil {
		t.Fatal(err)
	}
	if err := run("1"); !errors.As(err, new(*resource.ConflictError)) {
		t.Fatalf("stale revision: %v", err)
	}
	slot := resource.UploadTarget{Resource: "products", RecordID: "1", Field: "price"}
	if _, err := ext.Media(p).CompleteRichTextUpload(ctx, slot, "invalid"); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("unregistered attachment target: %v", err)
	}
	revoked = true
	if err := run("2"); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("revoked action: %v", err)
	}
	if _, err := ext.Media(p).CompleteRichTextUpload(ctx, slot, "invalid"); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("revoked upload: %v", err)
	}
	row, err := model.Query[historyProduct]().Find(ctx, 1)
	if err != nil || row.Price != 11 || row.Revision != 2 || calls != 1 {
		t.Fatalf("row %+v, calls %d, error %v", row, calls, err)
	}
}

func TestRejectedOperationsLeaveRecordAndJournalIntact(t *testing.T) {
	t.Parallel()
	h := newHistoryFixture(t, true)
	p, ctx := h.panel, h.actor()
	intruder := flint.WithPrincipal(ctx, flint.Principal{Namespace: "staff", Subject: "outsider"})
	command := resource.UpdateCommand{Revision: "1", Values: map[string]any{"name": "Rejected change"}}
	_, err := p.Records().Update(intruder, "products", "1", command)
	if !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("outsider: %v", err)
	}
	command.Revision = "0"
	if _, err = p.Records().Update(ctx, "products", "1", command); !errors.As(err, new(*resource.ConflictError)) {
		t.Fatalf("old revision: %v", err)
	}
	_, listErr := p.Records().List(ctx, "unknown", resource.Query{})
	_, createErr := p.Records().Create(ctx, "unknown", resource.Mutation{})
	_, editErr := p.Records().ReadForUpdate(ctx, "unknown", "1")
	_, updateErr := p.Records().Update(ctx, "unknown", "1", command)
	_, actionErr := p.Records().RunAction(ctx, "unknown", "1", "save", resource.ActionCommand{Revision: "1"})
	for _, failure := range []error{
		listErr, createErr, editErr, updateErr, p.Records().Delete(ctx, "unknown", "1", "1"), actionErr,
	} {
		if !errors.Is(failure, flint.ErrOperationUnavailable) {
			t.Errorf("missing resource: %v", failure)
		}
	}
	assertConnectionCount(t, ctx, "history_products", 2)
	row, err := model.Query[historyProduct]().Find(ctx, 1)
	if err != nil || row.Name != "First" || row.Revision != 1 {
		t.Fatalf("record %+v: %v", row, err)
	}
	page, err := p.History().Read(ctx, "products", "1", "")
	if err != nil || len(page.Entries) != 0 {
		t.Fatalf("history %+v: %v", page, err)
	}
}

func TestMediaOperationsRequireRegisteredApplication(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	p := flint.New(panelConfig())
	media := ext.Media(p)
	target := resource.UploadTarget{Resource: "unknown", Field: "photo", RecordID: "1"}
	if len(media.ResumableFields()) != 0 {
		t.Fatal("fields published before registration")
	}
	_, admit := media.AuthorizeUpload(ctx, target)
	_, active := media.ActiveKey(ctx, target)
	_, managed := media.ManagedKey(ctx, target)
	_, promote := media.PromoteFile(ctx, target, "source", "ready")
	for _, err := range []error{admit, active, managed, promote} {
		if !errors.Is(err, flint.ErrPanelNotRegistered) {
			t.Fatalf("unregistered operation: %v", err)
		}
	}
	client := laraveltest.New(t, appearanceAppOptions(t, p, "media_"))
	ctx = flint.WithPrincipal(client.Context(), flint.Principal{Namespace: "staff", Subject: "operator"})
	if _, err := media.AuthorizeUpload(ctx, target); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("unknown field: %v", err)
	}
	if _, err := media.ManagedKey(ctx, target); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("unknown reference: %v", err)
	}
	if _, err := media.ActiveKey(ctx, target); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("unknown active file: %v", err)
	}
	if changed, err := media.PromoteFile(ctx, target, "source", "ready"); err == nil || changed {
		t.Fatalf("outside transaction: %v", err)
	}
	if err := db.Transaction(ctx, func(tx context.Context) error {
		changed, err := media.PromoteFile(tx, target, "source", "ready")
		if changed {
			t.Error("promoted unknown file")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}
