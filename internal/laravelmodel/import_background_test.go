package laravelmodel_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	audit "github.com/assurrussa/laravel-go-audit"
	excel "github.com/assurrussa/laravel-go-excel"
	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type queuedItem struct {
	ID, Revision int64
	Name, Label  string
}

func queuedImport(
	t *testing.T, ctx context.Context, policy func(context.Context, resource.Operation, *queuedItem) error,
) laravelmodel.Importable {
	t.Helper()
	if err := importing.Migration().Run(ctx); err != nil {
		t.Fatal(err)
	}
	if err := schema.Create(ctx, "queued_items", func(table *schema.Blueprint) {
		table.ID()
		table.String("name").Unique()
		table.String("label")
		table.BigInteger("revision")
	}); err != nil {
		t.Fatal(err)
	}
	c, err := laravelmodel.Compile(resource.Definition[queuedItem]{
		Key: "items", Title: "Items", Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{
			fields.Text("name", "Name", fields.Editable()), fields.Text("label", "Label", fields.Editable()),
		},
	}, laravelmodel.Options[queuedItem]{
		Scope:     func(_ context.Context, q *model.Builder[queuedItem]) *model.Builder[queuedItem] { return q },
		Authorize: policy,
		History:   laravelmodel.History[queuedItem]().Fields("name", "label"),
		Import: new(laravelmodel.ImportOptions[queuedItem]).Fields("name", "label").MatchBy("name").
			AllowCreate().AllowUpdate().AllowApply().AllowQueue().Authorize(func(context.Context) error { return nil }),
	})
	if err != nil {
		t.Fatal(err)
	}
	return asCap[laravelmodel.Importable](t, c)
}

func TestImportExpiresDuringPlanLocks(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}}, laraveltest.Env(map[string]string{
		"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "deadline.sqlite"), "APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
	})).FreezeSecond()
	ctx, journal := journalFixture(t, panel.WithPrincipal(client.Context(), panel.Principal{Namespace: "staff", Subject: "2"}))
	ctx = importing.WithScope(ctx, "team/2")
	checks := 0
	c := queuedImport(t, ctx, func(tx context.Context, op resource.Operation, row *queuedItem) error {
		if db.InTransaction(tx) && op == resource.Update && row != nil {
			checks++
			// The first check sees the candidate. The second sees the locked record.
			if checks == 2 {
				client.Travel(time.Second)
			}
		}
		return nil
	})
	if err := model.Create(ctx, &queuedItem{Name: "Existing", Label: "old", Revision: 1}); err != nil {
		t.Fatal(err)
	}
	const csv = "name,label\nNew,new\nExisting,old\n"
	req := importing.Request{Format: excel.CSV, Reader: strings.NewReader(csv), Size: int64(len(csv))}
	preview, err := c.PrepareImport(ctx)
	if err != nil {
		t.Fatal(err)
	}
	result, err := preview(req)
	if err != nil || result.Confirmation == "" || result.Create != 1 || result.Update != 1 {
		t.Fatalf("preview: %+v, %v", result, err)
	}
	client.Travel(15*time.Minute - time.Second)
	apply, err := c.PrepareImportApply(ctx)
	if err != nil {
		t.Fatal(err)
	}
	req.Mapping = result.Mapping
	report, err := apply(importing.ApplyRequest{Request: req, Confirmation: result.Confirmation})
	if checks < 2 || !errors.Is(err, importing.ErrStale) || report.Created != 0 {
		t.Fatalf("expired under lock: %d checks, %+v, %v", checks, report, err)
	}
	if count, err := db.Table("queued_items").Count(ctx); err != nil || count != 1 {
		t.Fatalf("rows after expired confirmation: %d, %v", count, err)
	}
	if count, err := db.Table("flint_import_results").Count(ctx); err != nil || count != 0 {
		t.Fatalf("receipt survived rollback: %d, %v", count, err)
	}
	historyEvents(t, ctx, journal, 0)
}

func TestImportFirstWriteDeadline(t *testing.T) {
	for _, tc := range []struct {
		name, rows string
		started    bool
	}{
		{"unchanged before create", "A,old\nNew,new\n", false},
		{"unchanged before update", "A,old\nB,updated\n", false},
		{"create before update", "New,new\nB,updated\n", true},
		{"update before create", "B,updated\nNew,new\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkImportFirstWrite(t, tc.rows, tc.started)
		})
	}
}

func checkImportFirstWrite(t *testing.T, rows string, started bool) {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}}, laraveltest.Env(map[string]string{
		"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "first.sqlite"), "APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
	})).FreezeSecond()
	ctx, journal := journalFixture(t, panel.WithPrincipal(client.Context(), panel.Principal{Namespace: "staff", Subject: "2"}))
	ctx = importing.WithScope(ctx, "team/2")
	c := queuedImport(t, ctx, func(context.Context, resource.Operation, *queuedItem) error { return nil })
	for _, name := range []string{"A", "B"} {
		if err := model.Create(ctx, &queuedItem{Name: name, Label: "old", Revision: 1}); err != nil {
			t.Fatal(err)
		}
	}
	csv := "name,label\n" + rows
	req := importing.Request{Format: excel.CSV, Reader: strings.NewReader(csv), Size: int64(len(csv))}
	preview, err := c.PrepareImport(ctx)
	if err != nil {
		t.Fatal(err)
	}
	result, err := preview(req)
	if err != nil || result.Confirmation == "" {
		t.Fatalf("preview: %+v, %v", result, err)
	}
	client.Travel(15*time.Minute - time.Second)
	apply, err := c.PrepareImportApply(importing.WithProgress(ctx, func(n int) {
		if n == 1 {
			client.Travel(time.Second)
		}
	}))
	if err != nil {
		t.Fatal(err)
	}
	req.Mapping = result.Mapping
	report, err := apply(importing.ApplyRequest{Request: req, Confirmation: result.Confirmation})
	if started {
		if err != nil || report.Created != 1 || report.Updated != 1 {
			t.Fatalf("stopped after starting in time: %+v, %v", report, err)
		}
		historyEvents(t, ctx, journal, 2)
		return
	}
	if !errors.Is(err, importing.ErrStale) || report.Created != 0 || report.Updated != 0 {
		t.Fatalf("wrote after expiry: %+v, %v", report, err)
	}
	if n, err := db.Table("flint_import_results").Count(ctx); err != nil || n != 0 {
		t.Fatalf("receipts after expiry: %d, %v", n, err)
	}
	historyEvents(t, ctx, journal, 0)
}

func TestBackgroundImportCompletionAndReadOnlyReport(t *testing.T) {
	resourceDatabases(t, checkBackgroundImport)
}

func checkBackgroundImport(t *testing.T, dsn string, driver db.Driver) {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{driver}}, laraveltest.Env(map[string]string{
		"DATABASE_URL": dsn, "APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
	})).FreezeSecond()
	j := audit.New(audit.Config{Prefix: "queued_audit_", Authorize: func(context.Context, audit.Entry) error { return nil }})
	ctx := panel.WithPrincipal(client.Context(), panel.Principal{Namespace: "staff", Subject: "2"})
	for _, m := range j.Migrations() {
		if err := m.Run(ctx); err != nil {
			t.Fatal(err)
		}
	}
	ctx = laravelmodel.WithJournal(ctx, j, audit.Actor{Namespace: "staff", Subject: "2", Kind: "admin"}, audit.Panel)
	ctx = importing.WithScope(ctx, "team/2")
	allow := true
	c := queuedImport(t, ctx, func(_ context.Context, op resource.Operation, _ *queuedItem) error {
		if !allow && op == resource.Create {
			return resource.ErrForbidden
		}
		return nil
	})
	processed := 0
	check, err := c.PrepareImport(importing.WithProgress(ctx, func(n int) { processed = n }))
	if err != nil {
		t.Fatal(err)
	}
	const csv = "name,label\nFirst,first\nSecond,second\n"
	req := importing.Request{Format: excel.CSV, Reader: strings.NewReader(csv), Size: int64(len(csv))}
	preview, err := check(req)
	if err != nil || preview.Confirmation == "" || processed != 2 {
		t.Fatalf("preview: %+v, progress %d: %v", preview, processed, err)
	}
	req.Mapping = preview.Mapping
	in := importing.ApplyRequest{Request: req, Confirmation: preview.Confirmation}
	if _, err := c.ReadImportReport(ctx, in); !errors.Is(err, importing.ErrStale) {
		t.Fatalf("reading an unapplied preview must not claim a receipt: %v", err)
	}
	checkImportCompletion(t, ctx, c, in, client)
	historyEvents(t, ctx, j, 2)
	if report, err := c.ReadImportReport(ctx, in); err != nil || report.Created != 2 {
		t.Fatalf("missing report after confirmation expiration: %+v, %v", report, err)
	}
	allow = false
	if _, err := c.ReadImportReport(ctx, in); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("report after revocation: %v", err)
	}
	allow = true
	client.Travel(24*time.Hour - 15*time.Minute)
	if _, err := c.ReadImportReport(ctx, in); !errors.Is(err, importing.ErrStale) {
		t.Fatalf("expired report: %v", err)
	}
}

func checkImportCompletion(
	t *testing.T, ctx context.Context, c laravelmodel.Importable, in importing.ApplyRequest, client *laraveltest.Client,
) {
	t.Helper()
	abort := errors.New("lost operation lease")
	completions, processed := 0, 0
	ctx = importing.WithProgress(ctx, func(n int) { processed = n })
	var originalExpiry time.Time
	ctx = importing.WithCompletion(ctx, func(tx context.Context, report importing.Report, expires time.Time) error {
		completions++
		if !db.InTransaction(tx) || report.Created != 2 || processed != 2 {
			t.Fatalf("expected two rows before commit, got %+v, processed %d", report, processed)
		}
		if completions == 1 {
			return abort
		}
		if originalExpiry.IsZero() {
			originalExpiry = expires
		} else if !originalExpiry.Equal(expires) {
			t.Fatalf("replay changed the receipt deadline from %v to %v", originalExpiry, expires)
		}
		return nil
	})
	apply, err := c.PrepareImportApply(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if report, err := apply(in); !errors.Is(err, abort) || report.Created != 0 {
		t.Fatalf("expected rollback: %+v, %v", report, err)
	}
	if count, err := db.Table("queued_items").Count(ctx); err != nil || count != 0 {
		t.Fatalf("rows after lost lease: %d, %v", count, err)
	}
	for i := range 2 {
		if i == 1 {
			client.Travel(15 * time.Minute)
		}
		if report, err := apply(in); err != nil || report.Created != 2 || completions != i+2 {
			t.Fatalf("apply or replay: %+v, completions %d, %v", report, completions, err)
		}
	}
	if _, err := c.ReadImportReport(ctx, in); err != nil || completions != 3 {
		t.Fatalf("reading a report must not complete a second time: %v", err)
	}
}
