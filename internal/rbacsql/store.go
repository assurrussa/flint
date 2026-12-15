// Package rbacsql provides the primary database implementation of the access catalog.
package rbacsql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"

	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/rbac"
)

const (
	generationTable  = panelstore.AccessGeneration
	membersTable     = "rbac_members"
	rolesTable       = "rbac_roles"
	permissionsTable = "rbac_perms"
	assignmentsTable = "rbac_grants"
)

// Store reads and changes one installation's access catalog.
type Store struct {
	prefix            string
	writer            *db.DB
	independentOwners bool
}

var _ rbac.Manager = (*Store)(nil)

// New uses the application database and Flint table prefix for the installation.
func New(prefix string, writer *db.DB) *Store {
	return &Store{prefix: prefix, writer: writer}
}

// NewWithIndependentOwners includes the system owner role of independent Flint accounts.
func NewWithIndependentOwners(prefix string, writer *db.DB) *Store {
	return &Store{prefix: prefix, writer: writer, independentOwners: true}
}

func (store *Store) table(suffix string) string {
	return store.prefix + suffix
}

func (store *Store) begin(ctx context.Context, readOnly bool) (*sql.Tx, error) {
	if err := panelstore.ValidatePrefix(store.prefix); err != nil {
		return nil, err
	}
	if store.writer == nil || store.writer.Pool() == nil {
		return nil, rbac.ErrUnavailable
	}
	if !readOnly && (db.InTransaction(ctx) || store.writer.InTransaction()) {
		return nil, fmt.Errorf("%w: access changes require their own transaction", rbac.ErrInvalid)
	}

	options := &sql.TxOptions{ReadOnly: readOnly}
	if readOnly && store.writer.Dialect() != db.SQLite {
		options.Isolation = sql.LevelRepeatableRead
	}
	return store.writer.Pool().BeginTx(ctx, options)
}

func (store *Store) bind(query string) string {
	if store.writer.Dialect() != db.Postgres || !strings.Contains(query, "?") {
		return query
	}
	var result strings.Builder
	for i := 1; ; i++ {
		before, after, found := strings.Cut(query, "?")
		_, _ = result.WriteString(before)
		if !found {
			return result.String()
		}
		_ = result.WriteByte('$')
		_, _ = result.WriteString(strconv.Itoa(i))
		query = after
	}
}

func (store *Store) execute(ctx context.Context, tx *sql.Tx, query string, args ...any) error {
	_, err := tx.ExecContext(ctx, store.bind(query), args...)
	return err
}

type snapshotReader interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func (store *Store) generation(ctx context.Context, tx snapshotReader) (uint64, error) {
	var generation uint64
	query := "SELECT generation FROM " + store.table(generationTable) + " WHERE singleton_id = 1"
	err := tx.QueryRowContext(ctx, query).Scan(&generation)
	return generation, err
}

// Load reads every relation and the generation through one read-only transaction on primary.
func (store *Store) Load(ctx context.Context) (rbac.Snapshot, error) {
	tx, err := store.begin(ctx, true)
	if err != nil {
		return rbac.Snapshot{}, fmt.Errorf("flint: begin access snapshot: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	snapshot, err := store.load(ctx, tx)
	if err != nil {
		return rbac.Snapshot{}, fmt.Errorf("flint: read access snapshot: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return rbac.Snapshot{}, fmt.Errorf("flint: commit access snapshot: %w", err)
	}
	return snapshot, nil
}

// LoadInTransaction uses the active Laravel transaction on the catalogue's
// writer pool. A delivery must not wait for another connection to become free.
func (store *Store) LoadInTransaction(ctx context.Context) (rbac.Snapshot, error) {
	if err := panelstore.ValidatePrefix(store.prefix); err != nil {
		return rbac.Snapshot{}, err
	}
	tx := db.From(ctx)
	if !tx.InTransaction() || store.writer == nil || store.writer.Pool() != tx.Pool() {
		return rbac.Snapshot{}, rbac.ErrDenied
	}
	// A host transaction can run at READ COMMITTED. Keep catalogue changes
	// out until all relations have been read, and reject an older consistent
	// read view if the host opened one before acquiring the lock on MySQL.
	head, err := db.Table(store.table(generationTable)).WhereEq("singleton_id", 1).
		SharedLock().First[struct{ Generation uint64 }](ctx)
	if err != nil {
		return rbac.Snapshot{}, err
	}
	snapshot, err := store.load(ctx, tx)
	if err != nil {
		return rbac.Snapshot{}, err
	}
	if snapshot.Generation != head.Generation {
		return rbac.Snapshot{}, rbac.ErrConflict
	}
	return snapshot, nil
}

func (store *Store) load(ctx context.Context, tx snapshotReader) (rbac.Snapshot, error) {
	generation, err := store.generation(ctx, tx)
	if err != nil {
		return rbac.Snapshot{}, err
	}
	members, err := store.readMembers(ctx, tx)
	if err != nil {
		return rbac.Snapshot{}, err
	}
	roles, err := store.readRoles(ctx, tx)
	if err != nil {
		return rbac.Snapshot{}, err
	}
	assignments, err := store.readAssignments(ctx, tx)
	if err != nil {
		return rbac.Snapshot{}, err
	}

	snapshot := rbac.Snapshot{Generation: generation, Members: members, Roles: roles, Assignments: assignments}
	if store.independentOwners {
		if err := store.includeOwners(ctx, tx, &snapshot); err != nil {
			return rbac.Snapshot{}, err
		}
	}
	return snapshot, nil
}

func collect[T any](ctx context.Context, tx snapshotReader, query string, scan func(*sql.Rows) (T, error)) ([]T, error) {
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	values := make([]T, 0)
	for rows.Next() {
		value, err := scan(rows)
		if err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

func (store *Store) catalogFailure(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	// SQLite's writer waits for a concurrent catalog mutation. A finite
	// database lock timeout is a conflict callers can resolve by reloading.
	if failure := store.driverFailure(err); failure == db.LockTimeout || failure == db.Deadlock {
		return fmt.Errorf("%w: %w", rbac.ErrConflict, err)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: catalog requires migration", rbac.ErrUnavailable)
	}
	return err
}

func (store *Store) driverFailure(err error) db.Failure {
	if store.writer == nil {
		return db.OtherFailure
	}
	switch store.writer.Dialect() {
	case db.Postgres:
		return postgres.Driver.Failure(err)
	case db.MySQL, db.MariaDB:
		return mysql.Driver.Failure(err)
	case db.SQLite:
		return sqlite.Driver.Failure(err)
	default:
		return db.OtherFailure
	}
}
