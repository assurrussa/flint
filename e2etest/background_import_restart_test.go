package e2etest_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	audit "github.com/assurrussa/laravel-go-audit"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/history"
	"github.com/assurrussa/flint/operations"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

const (
	importWorkerMode  = "FLINT_TEST_IMPORT_WORKER_MODE"
	importWorkerRoot  = "FLINT_TEST_IMPORT_WORKER_ROOT"
	importWorkerKey   = "FLINT_TEST_IMPORT_WORKER_KEY"
	beforeCommit      = "before_commit"
	afterCommit       = "after_commit"
	interruptedImport = 87
)

// This listener is installed only in the disposable worker process. At this
// statement the rows, versions and receipt have all been staged. Stop either
// before the commit or in an after-commit callback, before publication.
func stopImportWorker(mode string) db.Listener {
	return func(ctx context.Context, query db.ExecutedQuery) {
		sql := strings.ToLower(query.SQL)
		if !db.InTransaction(ctx) || !strings.HasPrefix(sql, "update") ||
			!strings.Contains(sql, "restart_import_executions") || !strings.Contains(sql, "decided_at") {
			return
		}
		if mode == beforeCommit {
			interruptImportWorker()
		}
		if err := db.AfterCommit(ctx, func(context.Context) error {
			interruptImportWorker()
			return nil
		}); err != nil {
			panic(err)
		}
	}
}

func interruptImportWorker() {
	os.Exit(interruptedImport) //nolint:revive // Simulate process loss without running deferred rollback or cleanup.
}

func restartImportFixture(t *testing.T, root, key, mode string) (*queuedImportFixture, *db.DB) {
	t.Helper()
	cfg := db.Config{URL: "sqlite:" + filepath.Join(root, "catalog.sqlite")}
	if mode == beforeCommit || mode == afterCommit {
		cfg.Listener = stopImportWorker(mode)
	}
	catalog, err := db.Open(cfg, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = catalog.Close() })
	journal := audit.New(audit.Config{Authorize: func(context.Context, audit.Entry) error { return nil }})
	def := flint.Resource[historyProduct]{
		Key: applyKey, Title: "Products", Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.Text("name", "Name", fields.Editable(), fields.Required()),
			fields.Integer("price", "Price", fields.Editable()),
		},
	}
	opts := modelOptions[historyProduct]{
		Connection: catalog,
		Scope: func(_ context.Context, q *model.Builder[historyProduct]) *model.Builder[historyProduct] {
			return q.On(catalog.Writer())
		},
		Authorize: func(context.Context, resource.Operation, *historyProduct) error { return nil },
		History:   history.For[historyProduct]().Fields("name", "price").TrackActions().BatchVersions(),
		Import: operations.Import[historyProduct]().Fields("name", "price").MatchBy("name").Unique("name").
			AllowCreate().AllowUpdate().AllowApply().AllowQueue().Authorize(func(context.Context) error { return nil }),
	}
	panel := flint.New(flint.Config{Journal: journal, Authorize: func(context.Context, flint.Principal) error { return nil }},
		flint.Dashboard(), flint.CRUD(flint.Model(withOptions(def, opts))),
		operations.Module(operations.Config{Connection: "database"}))
	app := appearanceAppOptions(t, panel, "restart_")
	app.Env = app.Env.With(map[string]string{
		"APP_KEY": key, "DATABASE_URL": "sqlite:" + filepath.Join(root, "jobs.sqlite"), "QUEUE_CONNECTION": "database",
	})
	app.Configure = func(c *config.Config, _ *config.Env) {
		c.Filesystems.Disks["local"] = config.LocalDisk{Root: filepath.Join(root, "private")}
	}
	jobs := db.Migration{Name: "0001_01_01_000002_create_jobs_table", Run: queue.CreateTables}
	app.Migrations = append(journal.Migrations(), jobs)
	client := laraveltest.New(t, app).FreezeSecond()
	client.Travel(time.Minute)
	return &queuedImportFixture{historyFixture: historyFixture{client: client, panel: panel, journal: journal}}, catalog
}

func runImportWorker(t *testing.T, root, key, mode string) {
	t.Helper()
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "-test.run=^TestBackgroundImportWorkerRestart$")
	// The parent also owns cleanup of the interrupted worker's testing.T.TempDir.
	cmd.Env = append(os.Environ(), importWorkerRoot+"="+root, importWorkerKey+"="+key, importWorkerMode+"="+mode,
		"TMPDIR="+root, "GOTMPDIR="+root)
	output, err := cmd.CombinedOutput()
	if mode == "recover" {
		if err != nil {
			t.Fatalf("replacement worker failed: %v\n%s", err, output)
		}
		return
	}
	if exit, ok := errors.AsType[*exec.ExitError](err); !ok || exit.ExitCode() != interruptedImport {
		t.Fatalf("worker failed to exit at %s: %v\n%s", mode, err, output)
	}
}

func TestBackgroundImportWorkerRestart(t *testing.T) {
	if mode := os.Getenv(importWorkerMode); mode != "" {
		f, _ := restartImportFixture(t, os.Getenv(importWorkerRoot), os.Getenv(importWorkerKey), mode)
		f.client.Command("queue:work --stop-when-empty").AssertSuccessful()
		return
	}
	for _, mode := range []string{beforeCommit, afterCommit} {
		t.Run(mode, func(t *testing.T) {
			root, key := t.TempDir(), crypt.GenerateKey(crypt.AES256CBC)
			f, catalog := restartImportFixture(t, root, key, "")
			f.client.Command("migrate --force").AssertSuccessful()
			ctx, business := f.actor(), catalog.Context(f.actor())
			migrations := append(f.journal.Migrations(), operations.ImportMigrations("restart_")...)
			migrator := db.Migrator{DB: catalog, Migrations: migrations}
			if _, err := migrator.Migrate(business); err != nil {
				t.Fatal(err)
			}
			seedQueuedProducts(t, business)
			id := f.submit(t, f.preview(t))
			runImportWorker(t, root, key, mode)
			checkRestartCatalog(t, business, mode == afterCommit)
			if _, err := f.panel.Operations().ReadImportReport(ctx, id); !errors.Is(err, operations.ErrPending) {
				t.Fatalf("unpublished report: %v", err)
			}
			// Expire only the operation lease. Leave the original job reserved.
			n, err := db.Table("restart_operations").WhereEq("id", id).WhereEq("status", operations.Running).
				Update(ctx, db.Values{"next_at": 0})
			if err != nil || n != 1 {
				t.Fatalf("missing running lease: %d, %v", n, err)
			}
			if err := f.client.Tick("flint.operations"); err != nil {
				t.Fatal(err)
			}
			runImportWorker(t, root, key, "recover")
			if err := (operations.BackgroundJob{ID: id}).Handle(f.client.Context()); err != nil {
				t.Fatal(err)
			}
			checkRestartCatalog(t, business, true)
			checkRestartResult(t, f, id, mode)
			acked, err := db.Table("restart_import_executions").WhereEq("state", "committed").
				WhereGt("ack_at", 0).Count(business)
			if err != nil || acked != 1 {
				t.Fatalf("expected a single acknowledged business result: %d, %v", acked, err)
			}
		})
	}
}

func checkRestartCatalog(t *testing.T, ctx context.Context, committed bool) {
	t.Helper()
	var receipts, versions int
	price, revision, state := 10, 1, "open"
	if committed {
		receipts, versions = 1, 2
		price, revision, state = 99, 2, "committed"
	}
	for table, want := range map[string]int{
		"history_products": 3 + receipts, "audit_events": versions, "audit_versions": versions,
		"restart_import_results": receipts, "restart_import_executions": 1,
	} {
		if got, err := db.Table(table).Count(ctx); err != nil || got != want {
			t.Fatalf("%s count=%d, want %d: %v", table, got, want, err)
		}
	}
	if ok, err := db.Table("history_products").WhereEq("name", "One").WhereEq("price", price).WhereEq("revision", revision).
		Exists(ctx); err != nil || !ok {
		t.Fatalf("expected price %d at revision %d: %v", price, revision, err)
	}
	if ok, err := db.Table("restart_import_executions").WhereEq("state", state).Exists(ctx); err != nil || !ok {
		t.Fatalf("expected %s business marker: %v", state, err)
	}
}

func checkRestartResult(t *testing.T, f *queuedImportFixture, id, mode string) {
	t.Helper()
	ctx := f.actor()
	op, err := f.panel.Operations().Read(ctx, id)
	if err != nil || op.Status != operations.Ready || op.Attempt != 2 {
		t.Fatalf("recovered operation: %+v %v", op, err)
	}
	report, err := f.panel.Operations().ReadImportReport(ctx, id)
	if err != nil || report.Updated != 1 || report.Created != 1 || report.Unchanged != 1 {
		t.Fatalf("wrong recovered report: %+v %v", report, err)
	}
	writes := 1
	if mode == beforeCommit {
		writes = 2
	}
	if ok, err := db.Table("restart_operations").WhereEq("id", id).WhereEq("exec_writes", writes).
		WhereEq("exec_ack", 0).Exists(ctx); err != nil || !ok {
		t.Fatalf("expected %d write attempts and no outstanding acknowledgement: %v", writes, err)
	}
}
