package gouploads //nolint:testpackage // Keeps the S3 checks on the shared private bridge browser fixture.

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/assurrussa/gouploads/host"
	outboxmigrations "github.com/assurrussa/outbox/backends/pgsql/migrations"
	"github.com/assurrussa/outbox/backends/pgsql/repositories/jobsfailedrepo"
	"github.com/assurrussa/outbox/backends/pgsql/repositories/jobsrepo"
	outboxstorage "github.com/assurrussa/outbox/backends/pgsql/storage"
	"github.com/assurrussa/outbox/backends/pgsql/storage/pgsqlinit"
	"github.com/assurrussa/outbox/backends/pgsql/storage/transaction"
	"github.com/assurrussa/outbox/outbox"
	outboxlogger "github.com/assurrussa/outbox/outbox/logger"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"go.laravel.com/config"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

const s3Part = 5 * 1024 * 1024

// The caller must provide a disposable PostgreSQL database and dedicated
// private bucket. Never run this fixture against a production installation.
func TestBrowserResumesTUSOnS3(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	playwright := os.Getenv("FLINT_PLAYWRIGHT_PACKAGE")
	dsn := os.Getenv("FLINT_TUS_S3_TEST_POSTGRES")
	endpoint := os.Getenv("FLINT_TUS_S3_TEST_ENDPOINT")
	if playwright == "" || dsn == "" || endpoint == "" {
		t.Skip("requires Playwright, a disposable GoUploads PostgreSQL database and a private S3-compatible bucket")
	}
	bucket := os.Getenv("FLINT_TUS_S3_TEST_BUCKET")
	key := os.Getenv("FLINT_TUS_S3_TEST_KEY")
	secret := os.Getenv("FLINT_TUS_S3_TEST_SECRET")
	if bucket == "" || key == "" || secret == "" {
		t.Fatal("set the disposable S3 fixture bucket, key and secret")
	}
	cfg := host.StorageConfig{
		Driver: host.StorageDriverS3, ProcessingMode: host.ProcessingOriginalOnly,
		Public: host.StoragePublicConfig{BaseURL: endpoint + "/" + bucket, Prefix: "flint-test"},
		S3: host.StorageS3Config{
			Endpoint: endpoint, Region: "us-east-1", Bucket: bucket, AccessKey: key, SecretKey: secret, ForcePathStyle: true,
		},
		Tus: host.StorageTusConfig{PartSize: host.ParseSize("5242880"), StagingPrefix: "flint-test-staging"},
	}
	files := browserDisk{directory: "flint-test", maxBytes: 3 * s3Part, disk: config.S3Disk{
		Bucket: bucket, Endpoint: endpoint, PathStyle: true, Region: "us-east-1",
		Credentials: config.AWSCredentials{AccessKeyID: key, SecretAccessKey: secret},
	}}
	for _, variant := range []flint.Client{flint.React, flint.Vue} {
		t.Run(string(variant), func(t *testing.T) {
			bridge, transport := newS3BrowserTransport(t, dsn, cfg)
			app := startBrowserApp(t, t.TempDir(), variant, bridge, transport, files)
			t.Cleanup(func() { _ = app.Close() })
			ctx := app.Context(t.Context())
			err := schema.Create(ctx, "browser_products", func(table *schema.Blueprint) {
				table.ID()
				table.String("name")
				table.BigInteger("revision")
				table.Text("photo").Nullable()
			})
			if err != nil {
				t.Fatal(err)
			}
			row := browserProduct{Name: "Existing item", Revision: 1}
			if err := model.Create(ctx, &row); err != nil {
				t.Fatal(err)
			}
			server := httptest.NewServer(app)
			t.Cleanup(server.Close)
			run, stop := context.WithTimeout(t.Context(), 90*time.Second)
			defer stop()
			//nolint:gosec // Fixed executable and repository script; fixtures are arguments, not shell source.
			output, err := exec.CommandContext(run, "node", "browser.mjs", playwright, server.URL, string(variant), "s3").CombinedOutput()
			if err != nil {
				t.Fatalf("browser acceptance: %s (%v)", output, err)
			}
			t.Log(string(output))
			actual, err := model.Query[browserProduct]().Find(ctx, row.ID)
			if err != nil || actual.Photo == nil || !strings.HasPrefix(*actual.Photo, "flint-test/") || actual.Revision != 2 {
				t.Fatalf("S3 attachment not persisted: %+v (%v)", actual, err)
			}
		})
	}
}

func newS3BrowserTransport(t *testing.T, dsn string, cfg host.StorageConfig) (*Bridge, http.Handler) {
	t.Helper()
	ctx, stop := context.WithCancel(context.Background())
	t.Cleanup(stop)
	db, err := pgsqlinit.Create(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	migrateS3BrowserFixture(t, ctx, db.DB())

	tx := transaction.New(db.DB())
	jobs := jobsrepo.Must(jobsrepo.NewOptions(db))
	worker, err := outbox.New(
		outbox.WithJobsRepo(jobs), outbox.WithJobsStatRepo(jobs),
		outbox.WithJobsFailedRepo(jobsfailedrepo.Must(jobsfailedrepo.NewOptions(db))),
		outbox.WithTransactor(tx), outbox.WithWorkers(1), outbox.WithIdleTime(200*time.Millisecond),
		outbox.WithReserveFor(time.Minute), outbox.WithLogger(outboxlogger.Discard()),
	)
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := host.NewOriginalRuntime(cfg, host.OriginalRuntimeDeps{
		Database: db, Transaction: tx, Outbox: worker, Logger: host.NewSlogLogger(slog.Default()),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := worker.RegisterJobs(runtime.Jobs...); err != nil {
		t.Fatal(err)
	}
	const actor, id = int64(42), int64(1)
	const entity = host.ObjectType("browser_products_photo")
	var once sync.Once
	done := make(chan error, 1)
	var started atomic.Bool
	t.Cleanup(func() {
		stop()
		if started.Load() {
			select {
			case err := <-done:
				if err != nil && !errors.Is(err, context.Canceled) {
					t.Errorf("outbox worker: %v", err)
				}
			case <-time.After(5 * time.Second):
				t.Error("outbox worker did not stop")
			}
		}
	})
	bridge, err := New(Config{
		Endpoint: "/uploads/tus", Strategy: "flint", ChunkSize: s3Part, FileType: host.FileTypeImage,
		ResolveSlot: func(_ context.Context, target resource.UploadTarget) (Binding, error) {
			if target.Resource != "products" || target.RecordID != "1" || target.Field != "photo" {
				return Binding{}, resource.ErrForbidden
			}
			return Binding{ObjectType: entity, ObjectID: id, UserID: actor}, nil
		},
		LookupFile: func(rctx context.Context, fileID int64) (host.File, error) {
			file, err := runtime.Files.GetByID(rctx, fileID)
			if err == nil && file.ID == fileID {
				once.Do(func() {
					started.Store(true)
					go func() { done <- worker.Run(ctx) }()
				})
			}
			return file, err
		},
		MatchStorage: func(host.File) bool { return true }, // One provider and one private bucket in this fixture.
	})
	if err != nil {
		t.Fatal(err)
	}
	user := host.NewUserID()
	handler := host.NewUploadHandlerWithPolicy(runtime.Uploader, runtime.Files, runtime.TusStore, host.NewSlogLogger(slog.Default()),
		func(context.Context, map[string]string) (host.UploadContext, error) {
			return host.UploadContext{UserID: actor, UserUUID: user}, nil
		}, func(path string) string { return path }, host.UploadHandlerPolicy{
			Authorize: func(_ context.Context, context host.UploadContext, _ string, file host.File) error {
				if context.UserID != actor || file.ObjectType != entity || file.ObjectID.Int64() != id {
					return errors.New("upload fixture target denied")
				}
				return nil
			},
			ResolveActor: func(_ context.Context, user host.UploadContext) (int64, int64, error) {
				return 0, user.UserID, nil
			},
		})
	handler.RegisterStrategy("flint", imageStrategy{limit: 3 * s3Part})
	transport, err := host.NewStandardUploadHandler(handler, "/uploads")
	if err != nil {
		t.Fatal(err)
	}
	return bridge, bridge.Transport(transport)
}

func migrateS3BrowserFixture(t *testing.T, ctx context.Context, engine outboxstorage.DBEngine) {
	t.Helper()
	pool, ok := engine.(outboxstorage.DBPgxEnginePool)
	if !ok {
		t.Fatal("S3 browser fixture requires the PostgreSQL pool")
	}
	sqlDB := stdlib.OpenDBFromPool(pool.Pool())
	defer func() { _ = sqlDB.Close() }()
	filesMigrations, err := host.MigrationsFS()
	if err != nil {
		t.Fatal(err)
	}
	for table, migrations := range map[string]fs.FS{
		"flint_outbox_fixture_migrations": outboxmigrations.FS, "flint_upload_fixture_migrations": filesMigrations,
	} {
		provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations, goose.WithTableName(table))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := provider.Up(ctx); err != nil {
			t.Fatal(err)
		}
	}
}
