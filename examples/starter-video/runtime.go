package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/assurrussa/gouploads/backends/sqluploads"
	"github.com/assurrussa/gouploads/host"
	pg "github.com/assurrussa/outbox/backends/pgsql"
	pgmigrate "github.com/assurrussa/outbox/backends/pgsql/migrator"
	pgruntime "github.com/assurrussa/outbox/backends/pgsql/runtime"
	"github.com/assurrussa/outbox/outbox"
	outboxlogger "github.com/assurrussa/outbox/outbox/logger"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/storage"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/bootstrap"
	bridge "github.com/assurrussa/flint/integrations/gouploads"
)

const (
	videoJobs  = "gouploads_jobs"
	videoFiles = "gouploads_files"
)

func (v *videoRuntime) starterOptions(env *config.Env) laravel.Options {
	options := bootstrap.OptionsWithDemoVideo(env, v.options(), flint.QueueSnapshotSource{
		Backend: "Outbox", Title: "Upload finalization", Read: v.readQueueSnapshot,
	})
	configure := options.Configure
	options.Configure = func(cfg *config.Config, env *config.Env) {
		if configure != nil {
			configure(cfg, env)
		}
		// GoUploads and its transactional outbox require READ COMMITTED on
		// MySQL. Scope the setting to this example's Laravel connection,
		// rather than asking the operator to change the server default.
		if cfg.Database.Default == "" {
			cfg.Database.Connection = configureVideoConnection(cfg.Database.Connection)
			return
		}
		if conn, ok := cfg.Database.Connections[cfg.Database.Default]; ok {
			cfg.Database.Connections[cfg.Database.Default] = configureVideoConnection(conn)
		}
	}
	if v.live != nil {
		v.live.wire(&options)
	}
	return options
}

func configureVideoConnection(conn config.Connection) config.Connection {
	const isolation = "SET SESSION TRANSACTION ISOLATION LEVEL READ COMMITTED"
	if strings.HasPrefix(strings.ToLower(cmp.Or(conn.WriteURL, conn.URL)), "mysql:") &&
		(len(conn.Init) == 0 || conn.Init[len(conn.Init)-1] != isolation) {
		conn.Init = append(slices.Clone(conn.Init), isolation)
	}
	return conn
}

func (v *videoRuntime) start(ctx context.Context) (*outbox.Service, func() error, error) {
	if err := v.loadFields(); err != nil {
		return nil, nil, err
	}
	writer := db.From(ctx).Writer()
	stageRoot := filepath.Join(config.From(ctx).App.BasePath, "storage", "app", "video-spool")
	cfg := host.StorageConfig{
		Driver: host.StorageDriverLocal, ProcessingMode: host.ProcessingOriginalOnly,
		Local: host.StorageLocalConfig{Root: stageRoot}, Public: host.StoragePublicConfig{Prefix: videoPrefix},
	}
	persistence, err := bridge.NewLaravelPersistence(writer, cfg, storage.From(ctx), videoJobs)
	if err != nil {
		return nil, nil, err
	}
	final, err := v.finalStorage(ctx, persistence.Storage)
	if err != nil {
		return nil, nil, err
	}
	persistence.Storage = final
	var events host.EventPublisher
	if v.live != nil {
		events = v.live
	}
	runtime, worker, closeRuntime, err := openBackend(ctx, writer, cfg, persistence, events)
	if err != nil {
		return nil, nil, err
	}
	if v.processing != nil {
		if err := v.processing.register(runtime, worker, final, v.live); err != nil {
			return nil, nil, errors.Join(err, closeRuntime())
		}
	}
	if err := v.startTransport(runtime); err != nil {
		return nil, nil, errors.Join(err, closeRuntime())
	}
	v.writer, v.final = writer, final
	v.queueSnapshot = func(ctx context.Context) (flint.QueueSnapshot, error) { return readOutboxStats(ctx, worker) }
	return worker, closeRuntime, nil
}

func readOutboxStats(ctx context.Context, stats outbox.Stats) (flint.QueueSnapshot, error) {
	snapshot, err := stats.QueueStats(ctx)
	if err != nil {
		return flint.QueueSnapshot{}, err
	}
	var oldest time.Time
	for _, group := range snapshot.ByCapability {
		if group.Available == 0 {
			continue
		}
		if group.OldestAvailableAt.IsZero() {
			oldest = time.Time{}
			break
		}
		if oldest.IsZero() || group.OldestAvailableAt.Before(oldest) {
			oldest = group.OldestAvailableAt
		}
	}
	return flint.QueueSnapshot{Ready: &snapshot.Available, Active: &snapshot.Processing, OldestEligibleAt: oldest}, nil
}

func (v *videoRuntime) startTransport(runtime *host.PersistentOriginalRuntime) error {
	guard := host.NewUploadHandlerWithPolicy(runtime.Uploader, runtime.Files, runtime.TusStore, host.NewSlogLogger(slog.Default()),
		v.uploadActor, func(key string) string { return key }, host.UploadHandlerPolicy{
			Authorize: v.authorizeVideo,
			ResolveActor: func(_ context.Context, actor host.UploadContext) (int64, int64, error) {
				return 0, actor.UserID, nil
			},
		})
	guard.RegisterStrategy(videoStrategy, mp4Strategy{runtime: v})
	if v.processing != nil {
		name, err := v.processing.strategy()
		if err != nil {
			return err
		}
		guard.RegisterStrategy(name, mp4Strategy{runtime: v, processing: name})
	}
	handler, err := host.NewStandardUploadHandler(guard, strings.TrimSuffix(v.endpoint, "/tus"),
		host.StandardUploadHandlerConfig{BodyLimit: int(videoChunk)})
	if err != nil {
		return err
	}
	v.files, v.handler = runtime.Files, v.bridge.Transport(handler)
	return nil
}

func openBackend(
	ctx context.Context, writer *db.DB, cfg host.StorageConfig, persistence bridge.LaravelPersistence, events host.EventPublisher,
) (*host.PersistentOriginalRuntime, *outbox.Service, func() error, error) {
	switch writer.Dialect() {
	case db.Postgres:
		return openPostgres(ctx, writer, cfg, persistence, events)
	case db.SQLite, db.MySQL:
		dialect := writer.Dialect().String()
		if err := sqluploads.Migrate(ctx, dialect, writer.Pool()); err != nil {
			return nil, nil, nil, err
		}
		r, err := sqluploads.NewWithHostTransaction(sqluploads.Options{
			Dialect: dialect, Pool: writer.Pool(), Storage: cfg, LocalStorage: persistence.Storage,
			Logger: host.NewSlogLogger(slog.Default()), Events: events,
		}, persistence.Reader, persistence.Transaction, persistence.Outbox)
		if err != nil {
			return nil, nil, nil, err
		}
		return r.PersistentOriginalRuntime, r.Worker, func() error { return nil }, nil
	default:
		return nil, nil, nil, fmt.Errorf("starter video does not support database dialect %q", writer.Dialect())
	}
}

func openPostgres(
	ctx context.Context, writer *db.DB, cfg host.StorageConfig, persistence bridge.LaravelPersistence, events host.EventPublisher,
) (*host.PersistentOriginalRuntime, *outbox.Service, func() error, error) {
	database := config.From(ctx).Database
	conn := database.Connection
	if database.Default != "" {
		conn = database.Connections[database.Default]
	}
	if len(conn.Init) != 0 {
		return nil, nil, nil, errors.New("starter video requires PostgreSQL session options in the writer DSN")
	}
	tables, err := host.PostgresTablesWithPrefix("gouploads_", host.PostgresTableNames{})
	if err != nil {
		return nil, nil, nil, err
	}
	jobs := pg.TableNames{
		Jobs: tables.Jobs, FailedJobs: tables.FailedJobs,
		Idempotency: "gouploads_outbox_idempotency_keys", Replays: "gouploads_replays",
	}
	if err := pgmigrate.ApplyEmbeddedLayout(ctx, writer.Pool(), jobs, "gouploads_outbox_history"); err != nil {
		return nil, nil, nil, err
	}
	if err := host.MigratePostgresTables(ctx, writer.Pool(), tables, "gouploads_files_history"); err != nil {
		return nil, nil, nil, err
	}
	r, err := host.NewPostgresWithHostTransaction(cfg, persistence.Reader, persistence.Transaction, tables, host.OriginalPersistence{
		Outbox: persistence.Outbox, Storage: persistence.Storage, Logger: host.NewSlogLogger(slog.Default()), Events: events,
	})
	if err != nil {
		return nil, nil, nil, err
	}
	worker, err := pgruntime.Open(ctx, pgruntime.Config{
		DSN: cmp.Or(conn.WriteURL, conn.URL), Tables: jobs, Workers: 1, IdleTime: 250 * time.Millisecond,
		MinConnectionsCount: 1, MaxConnectionsCount: 2, Logger: outboxlogger.Discard(),
	})
	if err != nil {
		return nil, nil, nil, err
	}
	if err := worker.Service().RegisterJobs(r.Jobs...); err != nil {
		_ = worker.Close()
		return nil, nil, nil, err
	}
	return r, worker.Service(), worker.Close, nil
}
