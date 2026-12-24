package gouploads //nolint:testpackage // Reuses the private Products and TUS fixtures.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/assurrussa/gouploads/backends/sqluploads"
	"github.com/assurrussa/gouploads/host"
	pg "github.com/assurrussa/outbox/backends/pgsql"
	pgmigrate "github.com/assurrussa/outbox/backends/pgsql/migrator"
	pgruntime "github.com/assurrussa/outbox/backends/pgsql/runtime"
	"github.com/assurrussa/outbox/outbox"
	outboxlogger "github.com/assurrussa/outbox/outbox/logger"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/storage"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

const nativeJobs = "gouploads_jobs"

func TestBrowserResumesLaravelUploads(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	playwright := os.Getenv("FLINT_PLAYWRIGHT_PACKAGE")
	if playwright == "" {
		t.Skip("set FLINT_PLAYWRIGHT_PACKAGE to Playwright index.mjs")
	}

	for _, engine := range []string{"sqlite", "postgres", "mysql"} {
		for _, disk := range []string{"local", "s3"} {
			for _, client := range []flint.Client{flint.React, flint.Vue} {
				t.Run(engine+"/"+disk+"/"+string(client), func(t *testing.T) {
					testNativeBrowser(t, playwright, engine, disk, client)
				})
			}
		}
	}
}

func testNativeBrowser(t *testing.T, playwright, engine, disk string, client flint.Client) {
	t.Helper()
	dir := t.TempDir()
	dsn := nativeBrowserDSN(t, engine, dir)
	cfg := db.Config{URL: dsn}
	if engine == "mysql" {
		cfg.Init = []string{"SET SESSION TRANSACTION ISOLATION LEVEL READ COMMITTED"}
	}
	conn, err := db.Open(cfg, postgres.Driver, mysql.Driver, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	// The Laravel app closes this same writer; also handle early setup failures.
	t.Cleanup(func() { _ = conn.Close() })
	root := filepath.Join(dir, "staging")
	prefix := "flint-photos"
	if disk == "s3" {
		prefix += "/" + host.NewUserID().String()
	}
	final := nativeBrowserDisk(t, dir, disk, prefix)
	ctx := conn.Context(t.Context())
	runtime, worker := nativeBrowserRuntime(t, ctx, conn, dsn, engine, root, prefix)

	chunk := int64(32)
	if disk == "s3" {
		chunk = s3Part
	}
	var workerCtx context.Context
	startWorker, stopWorker := browserWorkerStarter(t, worker, func() context.Context { return workerCtx })
	bridge, transport := nativeBrowserTransport(t, runtime, startWorker, prefix, chunk, final.maxBytes)
	app := startBrowserAppOnDB(t, dir, client, bridge, transport, final, conn)
	t.Cleanup(func() { _ = app.Close() })
	t.Cleanup(stopWorker)
	ctx = app.Context(t.Context())
	workerCtx = app.Context(context.Background())
	if err := schema.Create(ctx, "browser_products", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.BigInteger("revision")
		table.Text("photo").Nullable()
	}); err != nil {
		t.Fatal(err)
	}
	row := browserProduct{Name: "Existing item", Revision: 1}
	if err := model.Create(ctx, &row); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(app)
	t.Cleanup(server.Close)
	run, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	//nolint:gosec // Fixed executable and script; no shell, only a fixture path, loopback URL and enumerated modes.
	cmd := exec.CommandContext(run, "node", "browser.mjs", playwright, server.URL, string(client), "native-"+disk)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("browser acceptance: %s (%v)", output, err)
	}
	t.Log(string(output))
	actual, err := model.Query[browserProduct]().Find(ctx, row.ID)
	if err != nil || actual.Photo == nil || !strings.HasPrefix(*actual.Photo, prefix+"/") || actual.Revision != 2 {
		t.Fatalf("attachment not persisted: %+v (%v)", actual, err)
	}
	// Laravel's configured disk owns the final key, never GoUploads' staging disk.
	if _, err := os.Stat(filepath.Join(root, *actual.Photo)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("staging disk has final file: %v", err)
	}
}

func nativeBrowserDSN(t *testing.T, engine, dir string) string {
	t.Helper()
	if engine == "sqlite" {
		return "sqlite://" + filepath.Join(dir, "products.sqlite")
	}
	dsn := os.Getenv("FLINT_TUS_NATIVE_" + strings.ToUpper(engine))
	if dsn == "" {
		t.Skipf("requires a fresh disposable %s database for each browser invocation", engine)
	}
	return isolateBrowserDB(t, engine, dsn)
}

func nativeBrowserDisk(t *testing.T, dir, kind, prefix string) browserDisk {
	t.Helper()
	if kind == "local" {
		return browserDisk{directory: prefix, maxBytes: 1024, disk: config.LocalDisk{Root: filepath.Join(dir, "media")}}
	}
	endpoint := os.Getenv("FLINT_TUS_S3_TEST_ENDPOINT")
	if endpoint == "" {
		t.Skip("set the disposable private FLINT_TUS_S3_TEST_* fixture")
	}
	fixture, err := url.Parse(endpoint)
	if err != nil || fixture.Hostname() != "127.0.0.1" || (fixture.Scheme != "http" && fixture.Scheme != "https") {
		t.Fatal("require a disposable loopback S3 fixture")
	}
	bucket := os.Getenv("FLINT_TUS_S3_TEST_BUCKET")
	key, secret := os.Getenv("FLINT_TUS_S3_TEST_KEY"), os.Getenv("FLINT_TUS_S3_TEST_SECRET")
	if bucket == "" || key == "" || secret == "" {
		t.Fatal("set the disposable S3 fixture bucket, key and secret")
	}
	return browserDisk{directory: prefix, maxBytes: 3 * s3Part, disk: config.S3Disk{
		Bucket: bucket, Endpoint: endpoint, PathStyle: true, Region: "us-east-1",
		Credentials: config.AWSCredentials{AccessKeyID: key, SecretAccessKey: secret},
	}}
}

func nativeBrowserRuntime(
	t *testing.T, ctx context.Context, conn *db.DB, dsn, engine, root, prefix string,
) (*host.PersistentOriginalRuntime, *outbox.Service) {
	t.Helper()
	cfg := host.StorageConfig{
		Driver: host.StorageDriverLocal, ProcessingMode: host.ProcessingOriginalOnly,
		Local: host.StorageLocalConfig{Root: root}, Public: host.StoragePublicConfig{Prefix: prefix},
	}
	persistence, err := NewLaravelPersistence(conn, cfg, storage.Use("local"), nativeJobs)
	if err != nil {
		t.Fatal(err)
	}
	logger := host.NewSlogLogger(slog.Default())
	if engine != "postgres" {
		if err := sqluploads.Migrate(ctx, engine, conn.Pool()); err != nil {
			t.Fatal(err)
		}
		r, err := sqluploads.NewWithHostTransaction(sqluploads.Options{
			Dialect: engine, Pool: conn.Pool(), Storage: cfg, LocalStorage: persistence.Storage, Logger: logger,
		}, persistence.Reader, persistence.Transaction, persistence.Outbox)
		if err != nil {
			t.Fatal(err)
		}
		return r.PersistentOriginalRuntime, r.Worker
	}
	tables, err := host.PostgresTablesWithPrefix("gouploads_", host.PostgresTableNames{})
	if err != nil {
		t.Fatal(err)
	}
	jobs := pg.TableNames{
		Jobs: tables.Jobs, FailedJobs: tables.FailedJobs,
		Idempotency: "gouploads_outbox_idempotency_keys", Replays: "gouploads_replays",
	}
	if err := pgmigrate.ApplyEmbeddedLayout(ctx, conn.Pool(), jobs, "gouploads_outbox_history"); err != nil {
		t.Fatal(err)
	}
	if err := host.MigratePostgresTables(ctx, conn.Pool(), tables, "gouploads_files_history"); err != nil {
		t.Fatal(err)
	}
	r, err := host.NewPostgresWithHostTransaction(cfg, persistence.Reader, persistence.Transaction, tables, host.OriginalPersistence{
		Outbox: persistence.Outbox, Storage: persistence.Storage, Logger: logger,
	})
	if err != nil {
		t.Fatal(err)
	}
	worker, err := pgruntime.Open(ctx, pgruntime.Config{
		DSN: dsn, Tables: jobs, Workers: 1, IdleTime: 100 * time.Millisecond, Logger: outboxlogger.Discard(),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = worker.Close() })
	if err := worker.Service().RegisterJobs(r.Jobs...); err != nil {
		t.Fatal(err)
	}
	return r, worker.Service()
}

func nativeBrowserTransport(
	t *testing.T, r *host.PersistentOriginalRuntime, startWorker func(), prefix string, chunk, maxBytes int64,
) (*Bridge, http.Handler) {
	t.Helper()
	const actor, id = int64(42), int64(1)
	const entity = host.ObjectType("browser_products_photo")
	exists := func(ctx context.Context) bool {
		p, err := model.Query[browserProduct]().Find(ctx, id)
		return err == nil && p.ID == id
	}
	bridge, err := New(Config{
		Endpoint: "/uploads/tus", Strategy: "flint", ChunkSize: chunk, FileType: host.FileTypeImage,
		ResolveSlot: func(ctx context.Context, target resource.UploadTarget) (Binding, error) {
			if target.Resource != "products" || target.RecordID != "1" || target.Field != "photo" || !exists(ctx) {
				return Binding{}, resource.ErrForbidden
			}
			return Binding{ObjectType: entity, ObjectID: id, UserID: actor}, nil
		},
		LookupFile: func(ctx context.Context, id int64) (host.File, error) {
			file, err := r.Files.GetByID(ctx, id)
			if err == nil && file.ID == id {
				// Return a durable pending state before letting the worker run.
				startWorker()
			}
			return file, err
		},
		MatchStorage: func(file host.File) bool {
			return strings.HasPrefix(file.GetData().Presets["main"].RelativePath, prefix+"/")
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	user := host.NewUserID()
	handler := host.NewUploadHandlerWithPolicy(r.Uploader, r.Files, r.TusStore, host.NewSlogLogger(nil),
		func(context.Context, map[string]string) (host.UploadContext, error) {
			// Test app authenticates the dedicated loopback fixture before this handler.
			return host.UploadContext{UserID: actor, UserUUID: user}, nil
		}, func(path string) string { return path }, host.UploadHandlerPolicy{
			Authorize: func(ctx context.Context, actorContext host.UploadContext, _ string, file host.File) error {
				if actorContext.UserID != actor || file.ObjectType != entity || file.ObjectID.Int64() != id || !exists(ctx) {
					return resource.ErrForbidden
				}
				return nil
			},
			ResolveActor: func(_ context.Context, actor host.UploadContext) (int64, int64, error) {
				return 0, actor.UserID, nil
			},
		})
	handler.RegisterStrategy("flint", imageStrategy{limit: maxBytes})
	transport, err := host.NewStandardUploadHandler(handler, "/uploads", host.StandardUploadHandlerConfig{BodyLimit: int(chunk)})
	if err != nil {
		t.Fatal(err)
	}
	return bridge, bridge.Transport(transport)
}

func browserWorkerStarter(
	t *testing.T, worker *outbox.Service, appContext func() context.Context,
) (startWorker, stopWorker func()) {
	t.Helper()
	var cancel context.CancelFunc

	var once sync.Once
	var started atomic.Bool
	done := make(chan error, 1)
	stop := func() {
		if started.Load() {
			cancel()
			select {
			case err := <-done:
				if err != nil && !errors.Is(err, context.Canceled) {
					t.Error(fmt.Errorf("stop Outbox: %w", err))
				}
			case <-time.After(5 * time.Second):
				t.Error("Outbox did not stop")
			}
		}
	}
	return func() {
		once.Do(func() {
			ctx, stopContext := context.WithCancel(appContext())
			cancel = stopContext
			started.Store(true)
			go func() {
				defer stopContext()
				done <- worker.Run(ctx)
			}()
		})
	}, stop
}
