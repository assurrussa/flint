package gouploads

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/assurrussa/gouploads/backends/sqloutbox"
	"github.com/assurrussa/gouploads/backends/sqluploads"
	"github.com/assurrussa/gouploads/host"
	pg "github.com/assurrussa/outbox/backends/pgsql"
	pgmigrate "github.com/assurrussa/outbox/backends/pgsql/migrator"
	pgruntime "github.com/assurrussa/outbox/backends/pgsql/runtime"
	"github.com/assurrussa/outbox/outbox"
	outboxlogger "github.com/assurrussa/outbox/outbox/logger"
	"go.laravel.com/config"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/monitor"
)

const (
	uploadJobs  = "gouploads_jobs"
	uploadFiles = "gouploads_files"
)

func readOutboxStats(ctx context.Context, stats outbox.Stats) (monitor.QueueSnapshot, error) {
	snapshot, err := stats.QueueStats(ctx)
	if err != nil {
		return monitor.QueueSnapshot{}, err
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
	return monitor.QueueSnapshot{Ready: &snapshot.Available, Active: &snapshot.Processing, OldestEligibleAt: oldest}, nil
}

func openBackend(
	ctx context.Context, writer *db.DB, cfg host.StorageConfig, persistence LaravelPersistence, events host.EventPublisher,
) (*host.PersistentOriginalRuntime, *outbox.Service, func() error, error) {
	switch writer.Dialect() {
	case db.Postgres:
		return openPostgres(ctx, cfg, persistence, events)
	case db.SQLite, db.MySQL:
		dialect := writer.Dialect().String()
		r, err := sqluploads.NewWithHostTransaction(sqluploads.Options{
			Dialect: dialect, Pool: writer.Pool(), Storage: cfg, LocalStorage: persistence.Storage,
			Logger: host.NewSlogLogger(slog.Default()), Events: events,
		}, persistence.Reader, persistence.Transaction, persistence.Outbox)
		if err != nil {
			return nil, nil, nil, err
		}
		return r.PersistentOriginalRuntime, r.Worker, func() error { return nil }, nil
	default:
		return nil, nil, nil, fmt.Errorf("GoUploads does not support database dialect %q", writer.Dialect())
	}
}

func openPostgres(
	ctx context.Context, cfg host.StorageConfig, persistence LaravelPersistence, events host.EventPublisher,
) (*host.PersistentOriginalRuntime, *outbox.Service, func() error, error) {
	tables, jobs, err := postgresLayout()
	if err != nil {
		return nil, nil, nil, err
	}
	r, err := host.NewPostgresWithHostTransaction(cfg, persistence.Reader, persistence.Transaction, tables, host.OriginalPersistence{
		Outbox: persistence.Outbox, Storage: persistence.Storage, Logger: host.NewSlogLogger(slog.Default()), Events: events,
	})
	if err != nil {
		return nil, nil, nil, err
	}
	worker, closeWorker, err := openPostgresWorker(ctx, jobs)
	if err != nil {
		return nil, nil, nil, err
	}
	if err := worker.RegisterJobs(r.Jobs...); err != nil {
		return nil, nil, nil, errors.Join(err, closeWorker())
	}
	return r, worker, closeWorker, nil
}

func openPostgresWorker(ctx context.Context, jobs pg.TableNames) (*outbox.Service, func() error, error) {
	database := config.From(ctx).Database
	conn := database.Connection
	if database.Default != "" {
		conn = database.Connections[database.Default]
	}
	if len(conn.Init) != 0 {
		return nil, nil, errors.New("GoUploads requires PostgreSQL session options in the writer DSN")
	}
	worker, err := pgruntime.Open(ctx, pgruntime.Config{
		DSN: cmp.Or(conn.WriteURL, conn.URL), Tables: jobs, Workers: 1, IdleTime: 250 * time.Millisecond,
		MinConnectionsCount: 1, MaxConnectionsCount: 2, Logger: outboxlogger.Discard(),
	})
	if err != nil {
		return nil, nil, err
	}
	return worker.Service(), worker.Close, nil
}

func openProcessingWorker(ctx context.Context, writer *db.DB) (*outbox.Service, func() error, error) {
	if writer.Dialect() == db.Postgres {
		_, jobs, err := postgresLayout()
		if err != nil {
			return nil, nil, err
		}
		return openPostgresWorker(ctx, jobs)
	}
	jobs, err := sqloutbox.New(writer.Dialect().String(), writer.Pool())
	if err != nil {
		return nil, nil, err
	}
	return jobs.Worker, func() error { return nil }, nil
}

// ConfigureDatabase applies the MySQL writer isolation required by the
// Laravel GoUploads transaction adapter. Call during host DB configuration.
func ConfigureDatabase(cfg *config.Config) {
	configure := func(conn config.Connection) config.Connection {
		const isolation = "SET SESSION TRANSACTION ISOLATION LEVEL READ COMMITTED"
		if strings.HasPrefix(strings.ToLower(cmp.Or(conn.WriteURL, conn.URL)), "mysql:") &&
			(len(conn.Init) == 0 || conn.Init[len(conn.Init)-1] != isolation) {
			conn.Init = append(slices.Clone(conn.Init), isolation)
		}
		return conn
	}
	if cfg.Database.Default == "" {
		cfg.Database.Connection = configure(cfg.Database.Connection)
		return
	}
	if conn, ok := cfg.Database.Connections[cfg.Database.Default]; ok {
		cfg.Database.Connections[cfg.Database.Default] = configure(conn)
	}
}

func postgresLayout() (host.PostgresTableNames, pg.TableNames, error) {
	tables, err := host.PostgresTablesWithPrefix("gouploads_", host.PostgresTableNames{})
	return tables, pg.TableNames{
		Jobs: tables.Jobs, FailedJobs: tables.FailedJobs,
		Idempotency: "gouploads_outbox_idempotency_keys", Replays: "gouploads_replays",
	}, err
}

// Both modes share the outbox migration ledger. Keep a separate Laravel
// entry so enabling TUS later can still install its file and session schema.
func processingJobsMigration() db.Migration {
	const name = "2026_12_12_100000_flint_processing_jobs"
	return db.Migration{Name: name, NoTransaction: true, Run: func(ctx context.Context) error {
		writer := db.From(ctx).Writer()
		if writer.Dialect() == db.Postgres {
			_, jobs, err := postgresLayout()
			if err != nil {
				return err
			}
			return pgmigrate.ApplyEmbeddedLayout(ctx, writer.Pool(), jobs, "gouploads_outbox_history")
		}
		return sqloutbox.Migrate(ctx, writer.Dialect().String(), writer.Pool())
	}}
}

func backendMigration() db.Migration {
	const name = "2026_12_11_130000_flint_gouploads_backend"
	return db.Migration{Name: name, NoTransaction: true, Run: func(ctx context.Context) error {
		writer := db.From(ctx).Writer()
		switch writer.Dialect() {
		case db.Postgres:
			tables, jobs, err := postgresLayout()
			if err != nil {
				return err
			}
			if err := pgmigrate.ApplyEmbeddedLayout(ctx, writer.Pool(), jobs, "gouploads_outbox_history"); err != nil {
				return err
			}
			return host.MigratePostgresTables(ctx, writer.Pool(), tables, "gouploads_files_history")
		case db.MySQL, db.SQLite:
			return sqluploads.Migrate(ctx, writer.Dialect().String(), writer.Pool())
		default:
			return fmt.Errorf("gouploads: unsupported writer dialect %q", writer.Dialect())
		}
	}}
}
