package e2etest_test

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	audit "github.com/assurrussa/laravel-go-audit"
	excel "github.com/assurrussa/laravel-go-excel"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/laraveltest"
	"go.laravel.com/log"
	"go.laravel.com/queue"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/operations"
	"github.com/assurrussa/flint/resource"
)

type (
	tenantContextKey struct{}
	reportTenant     struct{ current string }
)

func (s *reportTenant) Current(ctx context.Context, _ flint.Principal) (string, error) {
	if key, ok := ctx.Value(tenantContextKey{}).(string); ok {
		return key, nil
	}
	return s.current, nil
}

func (s *reportTenant) Restore(ctx context.Context, _ flint.Principal, partition string) (context.Context, error) {
	if partition != s.current {
		return nil, resource.ErrForbidden
	}
	return context.WithValue(ctx, tenantContextKey{}, partition), nil
}

func operationFixture(t *testing.T, driver db.Driver, dsn string, scope operations.Scope) historyFixture {
	t.Helper()
	return operationFixtureWithPolicy(t, driver, dsn, scope, nil)
}

func operationFixtureWithPolicy(t *testing.T, driver db.Driver, dsn string, scope operations.Scope,
	authorize func(context.Context, resource.Operation, *historyProduct) error,
) historyFixture {
	t.Helper()
	j := audit.New(audit.Config{Authorize: func(context.Context, audit.Entry) error { return nil }})
	def, opts := reportDefinition(10000, nil, func(context.Context) error { return nil })
	if authorize != nil {
		opts.Authorize = authorize
	}
	opts.Export.AllowQueue().Limits(500, 10000)
	cfg := flint.Config{
		BasePath: "/backoffice", Journal: j,
		Authorize: func(context.Context, flint.Principal) error { return nil },
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) {
			return flint.Principal{Namespace: "staff", Subject: "staff"}, true, nil
		},
	}
	p := flint.New(cfg, flint.Dashboard(), flint.CRUD(flint.Model(withOptions(def, opts))),
		operations.Module(operations.Config{Connection: "database", Scope: scope}))
	app := appearanceAppOptions(t, p, "ops_")
	app.Env = app.Env.With(map[string]string{"QUEUE_CONNECTION": "database"})
	app.Configure = func(c *config.Config, _ *config.Env) {
		c.Filesystems.Disks["local"] = config.LocalDisk{Root: t.TempDir()}
	}
	app.Migrations = append(j.Migrations(), db.Migration{Name: "2026_12_01_120000_queue_tables", Run: queue.CreateTables})
	if dsn != "" {
		app.Drivers = []db.Driver{driver}
		app.Env = app.Env.With(map[string]string{"DATABASE_URL": dsn})
	}
	client := laraveltest.New(t, app)
	client.Command("migrate --force").AssertSuccessful()
	seedReports(t, client.Context())
	if dsn != "" {
		t.Cleanup(func() {
			if _, err := db.Exec(context.WithoutCancel(client.Context()), "DROP TABLE history_products"); err != nil {
				t.Error(err)
			}
		})
	}
	return historyFixture{panel: p, client: client, journal: j}
}

func TestBackgroundOperations(t *testing.T) {
	t.Parallel()
	for _, engine := range []struct {
		name, env string
		driver    db.Driver
	}{
		{"sqlite", "", nil},
		{"postgres", "FLINT_TEST_OPERATIONS_POSTGRES_URL", postgres.Driver},
		{"mysql", "FLINT_TEST_OPERATIONS_MYSQL_URL", mysql.Driver},
	} {
		t.Run(engine.name, func(t *testing.T) {
			t.Parallel()
			dsn := os.Getenv(engine.env)
			if engine.env != "" && dsn == "" {
				t.Skip("requires a dedicated disposable operations database")
			}
			scope := &reportTenant{current: "north"}
			h := operationFixture(t, engine.driver, dsn, scope)
			if engine.env == "" {
				db.From(h.actor()).Pool().SetMaxOpenConns(1)
			}
			checkQueuedExport(t, h, scope)
		})
	}
}

func checkQueuedExport(t *testing.T, h historyFixture, scope *reportTenant) {
	t.Helper()
	ctx := h.actor()
	req := operations.QueueExportRequest{IdempotencyKey: time.Now().String(), Request: operations.ExportRequest{
		Format: excel.CSV, Fields: []string{"name", "price"}, RecordIDs: []string{"1", "2"},
	}}
	first, err := h.panel.Operations().QueueExport(ctx, exportKey, req)
	if err != nil || first.Status != operations.Queued || first.Total == nil || *first.Total != 2 {
		t.Fatalf("queue: %+v %v", first, err)
	}
	if err := h.panel.Operations().Dismiss(ctx, first.ID); !errors.Is(err, operations.ErrPending) {
		t.Fatalf("queued operation dismissal: %v", err)
	}
	req.Request.RecordIDs = []string{"2", "1"}
	if op, err := h.panel.Operations().QueueExport(ctx, exportKey, req); err != nil || op.ID != first.ID {
		t.Fatalf("retry: %+v %v", op, err)
	}
	req.Request.Fields = []string{"price"}
	if _, err := h.panel.Operations().QueueExport(ctx, exportKey, req); !errors.Is(err, operations.ErrConflict) {
		t.Fatalf("changed: %v", err)
	}
	scope.current = "another"
	if _, err := h.panel.Operations().Read(ctx, first.ID); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("other tenant: %v", err)
	}
	if err := h.panel.Operations().Dismiss(ctx, first.ID); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("other tenant dismissal: %v", err)
	}
	scope.current = "north"
	before, err := h.journal.List(ctx, audit.Filter{Resource: exportKey})
	if err != nil {
		t.Fatal(err)
	}
	deliverConcurrently(t, h, first.ID)
	h.client.Command("queue:work --stop-when-empty").AssertSuccessful()
	after, err := h.journal.List(ctx, audit.Filter{Resource: exportKey})
	if err != nil || len(after.Entries) != len(before.Entries)+1 {
		t.Fatalf("audit: %+v %v", after, err)
	}
	checkReadyExport(t, h, first.ID)
}

func deliverConcurrently(t *testing.T, h historyFixture, id string) {
	t.Helper()
	var wg sync.WaitGroup
	ctx := h.client.Context()
	for range 2 {
		wg.Go(func() {
			if err := (operations.BackgroundJob{ID: id}).Handle(ctx); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
}

func checkReadyExport(t *testing.T, h historyFixture, id string) {
	t.Helper()
	ctx := h.actor()
	op, err := h.panel.Operations().Read(ctx, id)
	if err != nil || op.Status != operations.Ready || op.Attempt != 1 || op.Processed != 1 || op.Skipped != 1 || !op.Unread {
		t.Fatalf("result: %+v %v", op, err)
	}
	foreign := flint.WithPrincipal(ctx, flint.Principal{Namespace: "staff", Subject: "reader"})
	if _, err := h.panel.Operations().OpenExport(foreign, id); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("other user: %v", err)
	}
	if err := h.panel.Operations().Dismiss(foreign, id); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("foreign owner dismissal: %v", err)
	}
	for range 2 {
		if err := h.panel.Operations().Dismiss(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	hidden, err := h.panel.Operations().List(ctx, operations.Query{})
	if err != nil || len(hidden.Items) != 0 || hidden.Active != 0 || hidden.Unread != 0 {
		t.Fatalf("dismissed result still listed: %+v, %v", hidden, err)
	}
	for range 2 {
		file, err := h.panel.Operations().OpenExport(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(file)
		if closeErr := file.Close(); err != nil || closeErr != nil ||
			!strings.Contains(string(b), "One,10") || strings.Contains(string(b), "Two") {
			t.Fatalf("download: %q %v %v", b, err, closeErr)
		}
	}
	if _, err := db.Exec(ctx, "UPDATE history_products SET price=11 WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.panel.Operations().OpenExport(ctx, id); !errors.Is(err, operations.ErrExportStale) {
		t.Fatalf("changed projection: %v", err)
	}
	if _, err := db.Exec(ctx, "UPDATE history_products SET price=10 WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.panel.Operations().OpenExport(ctx, id); !errors.Is(err, operations.ErrExportStale) {
		t.Fatalf("stale file revived: %v", err)
	}
}

func TestBackgroundExpiryAndRecovery(t *testing.T) {
	h := operationFixture(t, nil, "", nil)
	req := operations.QueueExportRequest{IdempotencyKey: "lost", Request: operations.ExportRequest{Format: excel.XLSX}}
	op, err := h.panel.Operations().QueueExport(h.actor(), exportKey, req)
	if err != nil {
		t.Fatal(err)
	}
	if op.Total != nil {
		t.Fatal("an unbounded filter should not issue a count")
	}
	if _, err := db.Table("jobs").Delete(h.actor()); err != nil {
		t.Fatal(err)
	}
	h.client.Travel(3 * time.Minute)
	tickOperations(t, h)
	h.client.Command("queue:work --stop-when-empty").AssertSuccessful()
	result, err := h.panel.Operations().Read(h.actor(), op.ID)
	if err != nil || result.Status != operations.Ready || result.Rows != 2 {
		t.Fatalf("recovered result: %+v %v", result, err)
	}
	h.client.Travel(25 * time.Hour)
	if _, err := h.panel.Operations().OpenExport(h.actor(), op.ID); !errors.Is(err, operations.ErrExpired) {
		t.Fatalf("ttl: %v", err)
	}
	tickOperations(t, h)
	if n, err := db.Table("ops_op_objects").Count(h.actor()); err != nil || n != 0 {
		t.Fatalf("expired files: %d %v", n, err)
	}
	h.client.Travel(7 * 24 * time.Hour)
	tickOperations(t, h)
	if _, err := h.panel.Operations().Read(h.actor(), op.ID); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("purge: %v", err)
	}
}

func tickOperations(t *testing.T, h historyFixture) {
	t.Helper()
	if err := h.client.Tick("flint.operations"); err != nil {
		t.Fatal(err)
	}
}

func TestBackgroundDispatchDoesNotForwardHostContext(t *testing.T) {
	h := operationFixture(t, nil, "", nil)
	ctx := log.With(h.actor(), "staff_note", "private-logged-value")
	ctx = log.WithHidden(ctx, "tenant", "private-hidden-value")
	op, err := h.panel.Operations().QueueExport(ctx, exportKey, operations.QueueExportRequest{
		IdempotencyKey: "private-command-key", Request: operations.ExportRequest{Format: excel.CSV},
	})
	if err != nil {
		t.Fatal(err)
	}
	row, err := db.Table("jobs").Select("payload").First[struct{ Payload string }](ctx)
	if err != nil || !strings.Contains(row.Payload, op.ID) || strings.Contains(row.Payload, "private-") {
		t.Fatalf("queue must carry the ID without request metadata: %v", err)
	}
}

func TestBackgroundCorruptedFileInvalidatesResult(t *testing.T) {
	h := operationFixture(t, nil, "", nil)
	ctx := h.actor()
	op, err := h.panel.Operations().QueueExport(ctx, exportKey, operations.QueueExportRequest{
		IdempotencyKey: "corrupt", Request: operations.ExportRequest{Format: excel.CSV, RecordIDs: []string{"1"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	h.client.Command("queue:work --stop-when-empty").AssertSuccessful()
	object, err := db.Table("ops_op_objects").Select("id").First[struct{ ID string }](ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Same length as the original file.
	if err := storage.From(ctx).Disk("local").Put(ctx, "flint-operations/ops_operations/"+object.ID+"/data",
		[]byte("id,name,price\n1,One,99\n")); err != nil {
		t.Fatal(err)
	}
	if file, err := h.panel.Operations().OpenExport(ctx, op.ID); file != nil || !errors.Is(err, operations.ErrExportStale) {
		t.Fatalf("damaged file: %v, %v", file, err)
	}
	if result, err := h.panel.Operations().Read(ctx, op.ID); err != nil || result.Status != operations.Expired {
		t.Fatalf("damaged file still available: %+v, %v", result, err)
	}
}

type publicationBarrier struct {
	reportTenant
	restores int
	resume   chan struct{}
}

func (b *publicationBarrier) Restore(ctx context.Context, actor flint.Principal, key string) (context.Context, error) {
	b.restores++
	if b.restores == 2 {
		select {
		case <-b.resume:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return b.reportTenant.Restore(ctx, actor, key)
}

func TestBackgroundLiveProgress(t *testing.T) {
	scope := &publicationBarrier{reportTenant: reportTenant{current: "north"}, resume: make(chan struct{})}
	h := operationFixture(t, nil, "", scope)
	db.From(h.actor()).Pool().SetMaxOpenConns(1)
	op, err := h.panel.Operations().QueueExport(h.actor(), exportKey, operations.QueueExportRequest{
		IdempotencyKey: "progress", Request: operations.ExportRequest{Format: excel.CSV},
	})
	if err != nil {
		t.Fatal(err)
	}
	worker := make(chan error, 1)
	ctx, cancel := context.WithTimeout(h.client.Context(), 10*time.Second)
	defer cancel()
	go func() { worker <- (operations.BackgroundJob{ID: op.ID}).Handle(ctx) }()
	defer func() {
		close(scope.resume)
		if err := <-worker; err != nil {
			t.Error(err)
		}
	}()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			t.Fatal("no live progress before publication")
		case <-ticker.C:
			page, err := h.panel.Operations().List(h.actor(), operations.Query{})
			if err != nil || page.Active != 1 || page.Unread != 0 || len(page.Items) != 1 {
				t.Fatalf("progress page %+v: %v", page, err)
			}
			row := page.Items[0]
			if row.Status == operations.Running && row.Processed == 2 && row.Total == nil {
				if err := h.panel.Operations().Dismiss(h.actor(), row.ID); !errors.Is(err, operations.ErrPending) {
					t.Fatalf("running operation dismissal: %v", err)
				}
				return
			}
		}
	}
}

func TestBackgroundModuleHooks(t *testing.T) {
	cfg := panelConfig()
	cfg.ClientFS = nil
	mod := operations.Module(operations.Config{Connection: "database"})
	t.Run("missing package", func(t *testing.T) {
		broken := mod
		broken.Package = nil
		assertStartupError(t, flint.New(cfg, broken), "invalid background operations package")
	})
	t.Run("share", func(t *testing.T) {
		called := false
		mod.Share = func(_ *web.Request, state *flint.PanelState) error {
			called = true
			if state.Props["operationCenter"] == nil {
				return errors.New("operation center missing")
			}
			return nil
		}
		opts := appearanceAppOptions(t, flint.New(cfg, flint.Dashboard(), mod), "share_")
		opts.Configure = func(c *config.Config, _ *config.Env) {
			c.Filesystems.Disks["local"] = config.LocalDisk{Root: t.TempDir()}
		}
		client := laraveltest.New(t, opts)
		client.Command("migrate --force").AssertSuccessful()
		client.Get("/admin").AssertOK()
		if !called {
			t.Fatal("host share callback was skipped")
		}
	})
}
