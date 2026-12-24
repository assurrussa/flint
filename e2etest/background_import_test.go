package e2etest_test

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	audit "github.com/assurrussa/laravel-go-audit"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/history"
	"github.com/assurrussa/flint/operations"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type queuedImportFixture struct {
	historyFixture
	deny resource.Operation
}

func newQueuedImport(t *testing.T) *queuedImportFixture {
	t.Helper()
	return queuedImportOn(t, nil)
}

func queuedImportOn(t *testing.T, conn *db.DB) *queuedImportFixture {
	t.Helper()
	f := new(queuedImportFixture)
	f.journal = audit.New(audit.Config{Authorize: func(context.Context, audit.Entry) error { return nil }})
	cfg := flint.Config{
		BasePath: "/manage", Journal: f.journal,
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) {
			return flint.Principal{Namespace: "staff", Subject: "staff"}, true, nil
		},
		Authorize: func(context.Context, flint.Principal) error { return nil },
	}
	def := flint.Resource[historyProduct]{
		Key: applyKey, Title: "Catalog", Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.Text("name", "Name", fields.Editable(), fields.Required()),
			fields.Integer("price", "Price", fields.Editable()),
		},
	}
	opts := modelOptions[historyProduct]{
		Connection: conn,
		Scope:      func(_ context.Context, q *model.Builder[historyProduct]) *model.Builder[historyProduct] { return q },
		Authorize: func(_ context.Context, op resource.Operation, _ *historyProduct) error {
			if op == f.deny {
				return resource.ErrForbidden
			}
			return nil
		},
		History: history.For[historyProduct]().Fields("name", "price").TrackActions(),
		Import: operations.Import[historyProduct]().Fields("name", "price").MatchBy("name").Unique("name").
			AllowCreate().AllowUpdate().AllowApply().AllowQueue().Authorize(func(context.Context) error { return nil }),
	}
	f.panel = flint.New(cfg, flint.Dashboard(), flint.CRUD(flint.Model(withOptions(def, opts))),
		operations.Module(operations.Config{Connection: "database"}))
	app := appearanceAppOptions(t, f.panel, "fixture_")
	app.Env = app.Env.With(map[string]string{"QUEUE_CONNECTION": "database"})
	app.Configure = func(c *config.Config, _ *config.Env) {
		c.Filesystems.Disks["local"] = config.LocalDisk{Root: t.TempDir()}
	}
	jobs := db.Migration{Name: "0001_01_01_000002_create_jobs_table", Run: queue.CreateTables}
	app.Migrations = append(f.journal.Migrations(), jobs)
	if conn != nil {
		app.DB = conn
		app.Migrations = append(app.Migrations, operations.ImportMigrations("fixture_")...)
	}
	f.client = laraveltest.New(t, app).FreezeSecond()
	// Standalone queue dispatch uses the system clock. Keep the frozen worker
	// clock past the jobs' available_at even across a wall-clock second.
	f.client.Travel(time.Minute)
	f.client.Command("migrate --force").AssertSuccessful()
	seedQueuedProducts(t, f.actor())
	return f
}

func seedQueuedProducts(t *testing.T, ctx context.Context) {
	t.Helper()
	if err := schema.Create(ctx, "history_products", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("price")
		table.BigInteger("revision")
		table.String("name").Unique()
		table.String("secret")
		table.String("team")
	}); err != nil {
		t.Fatal(err)
	}
	execConnectionFixture(t, ctx, "INSERT INTO history_products (price,revision,name,secret,team) VALUES "+
		"(10,1,'One','private','north'),(30,1,'Two','private','south'),(20,1,'Three','secret','north')")
}

func (f *queuedImportFixture) run(t *testing.T, id, status string) operations.Operation {
	t.Helper()
	f.client.Command("queue:work --stop-when-empty").AssertSuccessful()
	op, err := f.panel.Operations().Read(f.actor(), id)
	if err != nil || op.Status != status {
		t.Fatalf("expected %s, got %+v, %v", status, op, err)
	}
	return op
}

func (f *queuedImportFixture) preview(t *testing.T) string {
	t.Helper()
	req := operations.QueueImportPreviewRequest{IdempotencyKey: "preview", Request: importRequest(applyFile)}
	op, err := f.panel.Operations().QueueImportPreview(f.actor(), applyKey, req)
	if err != nil || op.Status != operations.Queued {
		t.Fatalf("preview admission: %+v, %v", op, err)
	}
	f.run(t, op.ID, operations.Ready)
	result, err := f.panel.Operations().ReadImportPreview(f.actor(), op.ID)
	if err != nil || result.Total != 3 || !result.CanApply || result.Confirmation != "" ||
		result.ConfirmBefore == nil || result.ConfirmBefore.Sub(op.CreatedAt) != 15*time.Minute {
		t.Fatalf("preview total %d, eligible %t, deadline %v, %v", result.Total, result.CanApply, result.ConfirmBefore, err)
	}
	return op.ID
}

func (f *queuedImportFixture) submit(t *testing.T, id string) string {
	t.Helper()
	op, err := f.panel.Operations().QueueImportApply(
		f.actor(), id, operations.QueueImportApplyRequest{IdempotencyKey: "apply", Confirmed: true},
	)
	if err != nil || op.Kind != "import.apply" || op.ID == "" {
		t.Fatalf("apply admission: %+v, %v", op, err)
	}
	return op.ID
}

func TestQueuedImportPrivatePreviewAndRemap(t *testing.T) {
	f := newQueuedImport(t)
	ctx := f.actor()
	in := operations.QueueImportPreviewRequest{IdempotencyKey: "input", Request: importRequest("Cost,Label\n21,PrivateItem\n")}
	op, err := f.panel.Operations().QueueImportPreview(ctx, applyKey, in)
	if err != nil {
		t.Fatal(err)
	}
	duplicate, err := f.panel.Operations().QueueImportPreview(ctx, applyKey, in)
	if err != nil || duplicate.ID != op.ID {
		t.Fatalf("duplicate submission: %+v, %v", duplicate, err)
	}
	in.Request = importRequest(applyFile)
	if _, err = f.panel.Operations().QueueImportPreview(ctx, applyKey, in); !errors.Is(err, operations.ErrConflict) {
		t.Fatalf("substituted upload: %v", err)
	}
	jobs, err := db.Table("jobs").Select("payload").Get[struct{ Payload string }](ctx)
	if err != nil || len(jobs) != 1 || strings.Contains(jobs[0].Payload, "PrivateItem") {
		t.Fatalf("expected a single job without input, got %d jobs, %v", len(jobs), err)
	}
	f.run(t, op.ID, operations.Ready)
	result, err := f.panel.Operations().ReadImportPreview(ctx, op.ID)
	if err != nil || result.Ready || result.CanApply || result.Confirmation != "" {
		t.Fatalf("incomplete mapping was eligible for writes: %v", err)
	}
	other := flint.WithPrincipal(f.client.Context(), flint.Principal{Namespace: "staff", Subject: "other"})
	if _, err = f.panel.Operations().ReadImportPreview(other, op.ID); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("foreign preview: %v", err)
	}
	remap := operations.QueueImportPreviewRequest{
		IdempotencyKey: "columns", PreviewID: op.ID,
		Request: operations.ImportRequest{Mapping: map[string]int{"name": 2, "price": 1}},
	}
	mapped, err := f.panel.Operations().QueueImportPreview(ctx, applyKey, remap)
	if err != nil || mapped.ID == op.ID {
		t.Fatalf("stored file remap: %+v, %v", mapped, err)
	}
	f.run(t, mapped.ID, operations.Ready)
	result, err = f.panel.Operations().ReadImportPreview(ctx, mapped.ID)
	if err != nil || !result.CanApply || result.Create != 1 || result.Confirmation != "" ||
		len(result.Rows) != 1 || result.Rows[0].Values["name"] != "PrivateItem" || result.Rows[0].Values["price"] != "21" {
		t.Fatalf("incorrect remapping: %v", err)
	}
	const path = "/manage/operations"
	for _, url := range []string{path, path + "?list=1", path + "/" + mapped.ID} {
		f.client.Get(url).AssertOK().AssertSee(mapped.ID).AssertDontSee("PrivateItem").
			AssertDontSee("confirmation").AssertDontSee("mapping")
	}
	f.client.Get(path + "/" + mapped.ID + "/preview").AssertOK().AssertSee("PrivateItem").AssertDontSee("confirmation")
	f.client.Get(path + "/" + op.ID).AssertOK().AssertSee("previewUrl").AssertDontSee("remapUrl").AssertDontSee("applyUrl")
	f.deny = resource.Import
	if _, err = f.panel.Operations().ReadImportPreview(ctx, mapped.ID); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("preview after revocation: %v", err)
	}
	checkImportRollback(t, f.historyFixture, 1)
}

func TestQueuedImportSourceExpiredDuringDowntime(t *testing.T) {
	f := newQueuedImport(t)
	req := operations.QueueImportPreviewRequest{IdempotencyKey: "delayed", Request: importRequest(applyFile)}
	op, err := f.panel.Operations().QueueImportPreview(f.actor(), applyKey, req)
	if err != nil {
		t.Fatal(err)
	}
	f.client.Travel(8 * 24 * time.Hour)
	tickOperations(t, f.historyFixture)
	f.run(t, op.ID, operations.Failed)
	checkImportRollback(t, f.historyFixture, 1)
}

func TestQueuedImportExplicitEmptyMapping(t *testing.T) {
	f := newQueuedImport(t)
	id := f.preview(t)
	f.client.Travel(time.Minute)
	req := operations.QueueImportPreviewRequest{
		IdempotencyKey: "empty", PreviewID: id, Request: operations.ImportRequest{Mapping: map[string]int{}},
	}
	op, err := f.panel.Operations().QueueImportPreview(f.actor(), applyKey, req)
	if err != nil {
		t.Fatal(err)
	}
	f.run(t, op.ID, operations.Ready)
	preview, err := f.panel.Operations().ReadImportPreview(f.actor(), op.ID)
	if err != nil || preview.CanApply || len(preview.Mapping) != 0 || preview.Ready {
		t.Fatalf("explicitly cleared mapping was replaced: %v, %v", preview.Mapping, err)
	}
	f.client.Travel(7*24*time.Hour - time.Minute)
	tickOperations(t, f.historyFixture)
	if _, err := f.panel.Operations().Read(f.actor(), id); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("original preview was not purged: %v", err)
	}
	f.client.WithHeader("Idempotency-Key", "empty").PostJSON("/manage/operations/"+id+"/remap",
		map[string]any{"mapping": map[string]int{}}).AssertStatus(http.StatusAccepted).AssertJSONPath("id", op.ID)
	if retry, err := f.panel.Operations().QueueImportPreview(f.actor(), applyKey, req); err != nil || retry.ID != op.ID {
		t.Fatalf("remap retry after expiry: %+v, %v", retry, err)
	}
	req.Request.Mapping = nil
	if _, err := f.panel.Operations().QueueImportPreview(f.actor(), applyKey, req); !errors.Is(err, operations.ErrConflict) {
		t.Fatalf("changed mapping: %v", err)
	}
}

func TestQueuedImportConfirmationDeadline(t *testing.T) {
	t.Run("before admission", func(t *testing.T) {
		f := newQueuedImport(t)
		id := f.preview(t)
		f.client.Travel(15 * time.Minute)
		preview, err := f.panel.Operations().ReadImportPreview(f.actor(), id)
		if err != nil || preview.CanApply {
			t.Fatalf("reopening an expired preview renewed confirmation: %v", err)
		}
		req := operations.QueueImportApplyRequest{IdempotencyKey: "too-late", Confirmed: true}
		if _, err = f.panel.Operations().QueueImportApply(f.actor(), id, req); !errors.Is(err, operations.ErrImportStale) {
			t.Fatalf("admitted at deadline: %v", err)
		}
		checkImportRollback(t, f.historyFixture, 1)
	})
	t.Run("while waiting for a worker", func(t *testing.T) {
		f := newQueuedImport(t)
		id := f.preview(t)
		f.client.Travel(15*time.Minute - time.Second)
		apply := f.submit(t, id)
		f.client.Travel(time.Second)
		op := f.run(t, apply, operations.Failed)
		if op.Code != "import_stale" {
			t.Fatalf("late worker: %+v", op)
		}
		checkImportRollback(t, f.historyFixture, 1)
	})
}

func TestQueuedImportConfirmationIsSingleUse(t *testing.T) {
	f := newQueuedImport(t)
	id := f.preview(t)
	req := operations.QueueImportApplyRequest{IdempotencyKey: "other"}
	if _, err := f.panel.Operations().QueueImportApply(f.actor(), id, req); !errors.Is(err, operations.ErrInvalidImport) {
		t.Fatalf("missing confirmation: %v", err)
	}
	apply := f.submit(t, id)
	if f.submit(t, id) != apply {
		t.Fatal("the same command produced a second operation")
	}
	req.Confirmed = true
	if _, err := f.panel.Operations().QueueImportApply(f.actor(), id, req); !errors.Is(err, operations.ErrConflict) {
		t.Fatalf("duplicate confirmation with another key: %v", err)
	}
	remap := operations.QueueImportPreviewRequest{
		IdempotencyKey: "remap", PreviewID: id,
		Request: operations.ImportRequest{Mapping: map[string]int{"name": 1, "price": 2}},
	}
	if _, err := f.panel.Operations().QueueImportPreview(f.actor(), applyKey, remap); !errors.Is(err, operations.ErrConflict) {
		t.Fatalf("remapped an accepted preview: %v", err)
	}
	if _, err := f.panel.Operations().ReadImportReport(f.actor(), apply); !errors.Is(err, operations.ErrPending) {
		t.Fatalf("report before commit: %v", err)
	}
	op := f.run(t, apply, operations.Ready)
	if op.Rows != 3 || op.Processed != 3 || op.Total == nil || *op.Total != 3 || !op.Unread {
		t.Fatalf("unexpected final state: %+v", op)
	}
	f.client.Travel(16 * time.Minute)
	if err := (operations.BackgroundJob{ID: apply}).Handle(f.client.Context()); err != nil || f.submit(t, id) != apply {
		t.Fatalf("duplicate delivery after commit: %v", err)
	}
	f.checkWrites(t)
}

func (f *queuedImportFixture) checkWrites(t *testing.T) {
	t.Helper()
	products, err := model.Query[historyProduct]().OrderBy("id").Get(f.actor())
	if err != nil || len(products) != 4 || products[0].Revision != 2 || products[0].Price != 99 ||
		products[2].Revision != 1 || products[3].Name != "New" {
		t.Fatalf("products: %+v, %v", products, err)
	}
	for table, want := range map[string]int{"audit_events": 2, "audit_versions": 2, "fixture_import_results": 1} {
		if n, err := db.Table(table).Count(f.actor()); err != nil || n != want {
			t.Fatalf("%s: got %d, want %d, %v", table, n, want, err)
		}
	}
}

func TestQueuedImportReceiptLifetimeAndRevocation(t *testing.T) {
	f := newQueuedImport(t)
	preview := f.preview(t)
	f.client.Travel(5 * time.Minute)
	id := f.submit(t, preview)
	f.run(t, id, operations.Ready)
	report, err := f.panel.Operations().ReadImportReport(f.actor(), id)
	if err != nil || report.Total != 3 || report.Created != 1 || report.Updated != 1 || report.Unchanged != 1 {
		t.Fatalf("committed report: %+v, %v", report, err)
	}
	other := flint.WithPrincipal(f.client.Context(), flint.Principal{Namespace: "staff", Subject: "other"})
	if _, err = f.panel.Operations().ReadImportReport(other, id); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("foreign report: %v", err)
	}
	f.client.Travel(24*time.Hour - time.Second)
	if err := f.client.Tick("flint.operations"); err != nil {
		t.Fatal(err)
	}
	if _, err = f.panel.Operations().ReadImportPreview(f.actor(), preview); !errors.Is(err, operations.ErrExpired) {
		t.Fatalf("source preview should already have expired: %v", err)
	}
	if f.submit(t, preview) != id {
		t.Fatal("a retry after preview expiry lost the original operation")
	}
	for _, permission := range []resource.Operation{resource.List, resource.Import, resource.Update, resource.Create} {
		f.deny = permission
		if _, err = f.panel.Operations().ReadImportReport(f.actor(), id); !errors.Is(err, resource.ErrForbidden) {
			t.Fatalf("report without %s: %v", permission, err)
		}
	}
	f.deny = ""
	replay, err := f.panel.Operations().ReadImportReport(f.actor(), id)
	if err != nil || !reflect.DeepEqual(replay, report) {
		t.Fatalf("receipt before deadline: %+v, %v", replay, err)
	}
	f.client.Travel(time.Second)
	if _, err = f.panel.Operations().ReadImportReport(f.actor(), id); !errors.Is(err, operations.ErrExpired) {
		t.Fatalf("receipt at 24 hours before cleanup: %v", err)
	}
	f.checkWrites(t)
	tickOperations(t, f.historyFixture)
	if n, err := db.Table("fixture_import_results").Count(f.actor()); err != nil || n != 0 {
		t.Fatalf("expired receipts left without a subsequent import: %d, %v", n, err)
	}
}

func TestQueuedImportBrowserConfirmsGoPreview(t *testing.T) {
	f := newQueuedImport(t)
	id := f.preview(t)
	f.client.Travel(850 * time.Millisecond)
	f.client.WithHeader("Idempotency-Key", "in-browser").PostJSON("/manage/operations/"+id+"/apply",
		map[string]bool{"confirmed": true}).AssertStatus(http.StatusAccepted)
	page, err := f.panel.Operations().List(f.actor(), operations.Query{})
	if err != nil || len(page.Items) != 2 || page.Items[0].Kind != "import.apply" {
		t.Fatalf("missing browser command: %+v, %v", page, err)
	}
	op := f.run(t, page.Items[0].ID, operations.Ready)
	events, err := db.Table("audit_events").WhereEq("source", audit.Panel).Count(f.actor())
	if err != nil || events != 2 {
		t.Fatalf("expected both writes attributed to the confirming browser: %d, %v", events, err)
	}
	receipt, err := db.Table("fixture_import_results").First[struct{ ExpiresAt int64 }](f.actor())
	if err != nil || op.ExpiresAt == nil || !op.ExpiresAt.Equal(time.Unix(receipt.ExpiresAt, 0)) {
		t.Fatalf("different deadlines for operation %v and receipt %d: %v", op.ExpiresAt, receipt.ExpiresAt, err)
	}
}

func TestQueuedImportStaleOrRevokedBeforeWorker(t *testing.T) {
	t.Run("changed last row", func(t *testing.T) {
		f := newQueuedImport(t)
		apply := f.submit(t, f.preview(t))
		if _, err := db.Exec(f.actor(), "UPDATE history_products SET revision=2 WHERE id=3"); err != nil {
			t.Fatal(err)
		}
		if op := f.run(t, apply, operations.Failed); op.Code != "import_stale" || op.Processed != 0 || op.Rows != 0 {
			t.Fatalf("unexpected stale outcome: %+v", op)
		}
		checkImportRollback(t, f.historyFixture, 2)
	})
	t.Run("access withdrawn", func(t *testing.T) {
		f := newQueuedImport(t)
		apply := f.submit(t, f.preview(t))
		f.deny = resource.Import
		if op := f.run(t, apply, operations.Failed); op.Code != "forbidden" {
			t.Fatalf("unexpected denied outcome: %+v", op)
		}
		checkImportRollback(t, f.historyFixture, 1)
	})
}

func TestQueuedImportRollbackAndRetry(t *testing.T) {
	f := newQueuedImport(t)
	apply := f.submit(t, f.preview(t))
	// Reject the final publication after the writes and the receipt have been staged.
	const trigger = "CREATE TRIGGER reject_ready BEFORE UPDATE OF status ON fixture_operations " +
		"WHEN NEW.kind='import.apply' AND NEW.status='ready' BEGIN SELECT RAISE(ABORT, 'stop'); END"
	if _, err := db.Exec(f.actor(), trigger); err != nil {
		t.Fatal(err)
	}
	op := f.run(t, apply, operations.Queued)
	if op.Attempt != 1 || op.Unread {
		t.Fatalf("unexpected failed publication: %+v", op)
	}
	// An already dispatched duplicate must not consume the remaining retry
	// budget while the failed transaction is waiting for its next attempt.
	for range 2 {
		if err := (operations.BackgroundJob{ID: apply}).Handle(f.client.Context()); err != nil {
			t.Fatal(err)
		}
	}
	page, err := f.panel.Operations().List(f.actor(), operations.Query{})
	if err != nil || page.Active != 1 {
		t.Fatalf("expected one active operation waiting to retry: %+v, %v", page, err)
	}
	op, err = f.panel.Operations().Read(f.actor(), apply)
	if err != nil || op.Status != operations.Queued || op.Attempt != 1 || op.Processed != 0 {
		t.Fatalf("duplicate bypassed retry delay: %+v, %v", op, err)
	}
	checkImportRollback(t, f.historyFixture, 1)
	if _, err := db.Exec(f.actor(), "DROP TRIGGER reject_ready"); err != nil {
		t.Fatal(err)
	}
	f.client.Travel(3 * time.Minute)
	if err := f.client.Tick("flint.operations"); err != nil {
		t.Fatal(err)
	}
	if op = f.run(t, apply, operations.Ready); op.Attempt != 2 {
		t.Fatalf("unexpected retry: %+v", op)
	}
	f.checkWrites(t)
}

func TestQueuedImportConcurrentConfirmations(t *testing.T) {
	f := newQueuedImport(t)
	preview := f.preview(t)
	ctx := f.actor()
	type response struct {
		op  operations.Operation
		err error
	}
	start := make(chan struct{})
	results := make(chan response, 2)
	for _, key := range []string{"tab-one", "tab-two"} {
		go func() {
			<-start
			op, err := f.panel.Operations().QueueImportApply(ctx, preview, operations.QueueImportApplyRequest{
				IdempotencyKey: key, Confirmed: true,
			})
			results <- response{op, err}
		}()
	}
	close(start)
	winner, loser := <-results, <-results
	if winner.err != nil {
		winner, loser = loser, winner
	}
	if winner.err != nil || winner.op.ID == "" || !errors.Is(loser.err, operations.ErrConflict) {
		t.Fatalf("expected a single winner and a conflict: %v, %v", winner.err, loser.err)
	}
	page, err := f.panel.Operations().List(ctx, operations.Query{})
	if err != nil || len(page.Items) != 2 || page.Active != 1 {
		t.Fatalf("expected one preview and one accepted command: %+v, %v", page, err)
	}
	f.run(t, winner.op.ID, operations.Ready)
	f.checkWrites(t)
}

func TestImportValidationPrecedesApplicationLookup(t *testing.T) {
	enabled := newQueuedImport(t).panel
	disabled := flint.New(panelConfig(), flint.Dashboard())
	client := laraveltest.New(t, appearanceAppOptions(t, disabled, "no_queue_"))
	for _, p := range []*flint.Panel{enabled, disabled} {
		_, err := p.Operations().QueueImportPreview(t.Context(), "posts", operations.QueueImportPreviewRequest{})
		if !errors.Is(err, resource.ErrInvalidQuery) {
			t.Fatalf("invalid preview: %v", err)
		}
		_, err = p.Operations().QueueImportApply(t.Context(), "id", operations.QueueImportApplyRequest{})
		if !errors.Is(err, operations.ErrInvalidImport) {
			t.Fatalf("unconfirmed import: %v", err)
		}
	}
	req := operations.QueueImportApplyRequest{IdempotencyKey: "test", Confirmed: true}
	if _, err := disabled.Operations().QueueImportApply(
		client.Context(), "id", req,
	); !errors.Is(err, flint.ErrOperationUnavailable) {
		t.Fatalf("disabled module: %v", err)
	}
	if _, err := enabled.Operations().QueueImportApply(client.Context(), "id", req); !errors.Is(err, flint.ErrPanelNotRegistered) {
		t.Fatalf("foreign app: %v", err)
	}
}

func TestQueuedImportExplicitPanelPool(t *testing.T) {
	t.Parallel()
	for _, backend := range []struct {
		name   string
		driver db.Driver
	}{{"SQLITE", sqlite.Driver}, {"POSTGRES", postgres.Driver}, {"MYSQL", mysql.Driver}} {
		t.Run(backend.name, func(t *testing.T) {
			t.Parallel()
			dsn := os.Getenv("FLINT_TEST_IMPORT_SHARED_" + backend.name + "_URL")
			if backend.driver == sqlite.Driver {
				dsn = "sqlite:" + filepath.Join(t.TempDir(), "panel.sqlite")
			} else if dsn == "" {
				t.Skip("set a disposable shared import database")
			}
			testSharedImport(t, dsn, backend.driver)
		})
	}
}

func testSharedImport(t *testing.T, dsn string, driver db.Driver) {
	t.Helper()
	conn, err := db.Open(db.Config{URL: dsn}, driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	f := queuedImportOn(t, conn)
	id := f.submit(t, f.preview(t))
	ctx := f.actor()
	// On the same pool a publication failure must still roll back the import.
	reject := "ALTER TABLE fixture_operations ADD CONSTRAINT deny_publication CHECK (kind<>'import.apply' OR status<>'ready')"
	restore := "ALTER TABLE fixture_operations DROP CONSTRAINT deny_publication"
	switch conn.Dialect() {
	case db.SQLite:
		reject = "CREATE TRIGGER deny_publication BEFORE UPDATE OF status ON fixture_operations " +
			"WHEN NEW.kind='import.apply' AND NEW.status='ready' BEGIN SELECT RAISE(ABORT, 'stop'); END"
		restore = "DROP TRIGGER deny_publication"
	case db.MySQL, db.MariaDB:
		restore = "ALTER TABLE fixture_operations DROP CHECK deny_publication"
	case db.Postgres:
	}
	execConnectionFixture(t, ctx, reject)
	f.run(t, id, operations.Queued)
	checkImportRollback(t, f.historyFixture, 1)
	execConnectionFixture(t, ctx, restore)
	f.client.Travel(2 * time.Minute)
	if err = f.client.Tick("flint.operations"); err != nil {
		t.Fatal(err)
	}
	f.run(t, id, operations.Ready)
	f.checkWrites(t)
	assertConnectionCount(t, ctx, executionRows, 0)
}
