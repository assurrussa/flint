//go:build !flintfast

package importing_test

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/panelstore"
)

const markerTable = "import_executions"

func migrateExecution(t *testing.T, ctx context.Context, prefix string) {
	t.Helper()
	for _, migration := range importing.BusinessMigrations(prefix) {
		if err := migration.Run(db.Writer(ctx)); err != nil {
			t.Fatal(err)
		}
	}
	if problem := importing.MissingExecutionSchema(ctx); problem != "" {
		t.Fatal(problem)
	}
}

func executionDatabase(t *testing.T, driver db.Driver, variable string) (*laraveltest.Client, context.Context) {
	t.Helper()
	cfg := db.Config{URL: os.Getenv(variable)}
	if variable == "" {
		cfg.URL = "sqlite://" + filepath.Join(t.TempDir(), "catalog.sqlite")
		cfg.ReadHosts = []string{"sqlite://" + filepath.Join(t.TempDir(), "empty-replica.sqlite")}
	} else if cfg.URL == "" {
		t.Skip("set " + variable + " to a disposable database")
	}
	app, actor := importApp(t, crypt.GenerateKey(crypt.AES256CBC), "")
	business, err := db.Open(cfg, driver)
	if err != nil {
		t.Fatal("opening disposable database failed")
	}
	prefix := "exec_" + strings.ToLower(rand.Text()[:12]) + "_"
	ctx := business.Context(panelstore.WithPrefix(actor, prefix))
	t.Cleanup(func() {
		cleanup := db.Writer(context.WithoutCancel(ctx))
		for _, name := range []string{markerTable, "import_store", panelstore.ImportResults} {
			if err := schema.DropIfExists(cleanup, prefix+name); err != nil {
				t.Error(err)
			}
		}
		_ = business.Close()
	})
	migrateExecution(t, ctx, prefix)
	migrateExecution(t, ctx, prefix)
	return app, ctx
}

type approvedImport struct {
	importing.Execution
	confirmation importing.Confirmation
	deadline     time.Time
}

func approval(t *testing.T, ctx context.Context) approvedImport {
	t.Helper()
	bound, err := importing.BindStore(importing.WithScope(panelstore.WithPartition(ctx, "north"), "north"))
	if err != nil {
		t.Fatal(err)
	}
	var observed string
	token, err := importing.Sign(importing.WithStoreObserver(bound, func(tag string) { observed = tag }),
		resourceKey, confirmedRequest(), [32]byte{1})
	if err != nil {
		t.Fatal(err)
	}
	if tag, err := importing.StoreTag(ctx); err != nil || tag == "" || tag != observed {
		t.Fatalf("wrong preview store: %v", err)
	}
	e, err := importing.NewExecution(ctx, token, observed, "op1", resourceKey, "staff/alice", "north", "digest")
	if err != nil {
		t.Fatal(err)
	}
	other, err := importing.NewExecution(ctx, token, observed, "op2", resourceKey, "staff/alice", "north", "digest")
	if err != nil || other.Ref != e.Ref || other.Binding == e.Binding {
		t.Fatalf("same proof must identify a single outcome with command-specific binding: %v", err)
	}
	c, err := importing.Verify(bound, resourceKey, confirmedRequest(), token)
	if err != nil {
		t.Fatal(err)
	}
	return approvedImport{Execution: e, confirmation: c, deadline: importing.ConfirmationExpires(token)}
}

func (a approvedImport) apply(ctx context.Context, attempt int, beforeCommit func() error) error {
	ctx = importing.WithExecution(ctx, a.Execution, attempt)
	return db.Transaction(ctx, func(tx context.Context) error {
		saved, err := importing.Claim(tx, a.confirmation)
		if err != nil {
			return err
		}
		if len(saved) != 0 {
			return errors.New("duplicate write reached receipt replay")
		}
		if err := importing.Finish(tx, a.confirmation, []byte("private")); err != nil {
			return err
		}
		if err := importing.Complete(tx, importing.Report{Total: 3}, a.confirmation); err != nil {
			return err
		}
		if beforeCommit != nil {
			return beforeCommit()
		}
		return nil
	})
}

func TestExecutionRecovery(t *testing.T) {
	for _, backend := range []struct {
		name, variable string
		driver         db.Driver
	}{
		{"sqlite", "", sqlite.Driver},
		{"postgres", "FLINT_TEST_IMPORT_POSTGRES_URL", postgres.Driver},
		{"mysql", "FLINT_TEST_IMPORT_MYSQL_URL", mysql.Driver},
	} {
		t.Run(backend.name, func(t *testing.T) {
			app, ctx := executionDatabase(t, backend.driver, backend.variable)
			testExecutionFences(t, ctx)
			testConcurrentClose(t, ctx, nil)
			testConcurrentClose(t, ctx, errors.New("abort before commit"))
			testExecutionRetention(t, ctx, app)
		})
	}
}

func testExecutionFences(t *testing.T, ctx context.Context) {
	t.Helper()
	first, second := approval(t, ctx), approval(t, ctx)
	for _, n := range []int{1, 1, 2} {
		if got, err := first.Open(ctx, n, first.deadline); err != nil || got.State != importing.ExecutionOpen {
			t.Fatalf("claim attempt %d: %v, %v", n, got, err)
		}
	}
	if _, err := first.Close(ctx, 1, "failed"); !errors.Is(err, importing.ErrExecutionConflict) {
		t.Fatalf("stale worker closed a newer attempt: %v", err)
	}
	if err := first.apply(ctx, 1, nil); !errors.Is(err, importing.ErrExecutionConflict) {
		t.Fatalf("stale worker wrote: %v", err)
	}
	if err := first.Acknowledge(ctx); !errors.Is(err, importing.ErrExecutionConflict) {
		t.Fatalf("acknowledged incomplete operation: %v", err)
	}
	changed := first
	changed.Binding = second.Binding
	if _, err := changed.Open(ctx, 3, first.deadline); !errors.Is(err, importing.ErrExecutionConflict) {
		t.Fatalf("another command used a reserved reference: %v", err)
	}
	changed = first
	changed.confirmation = second.confirmation
	if err := changed.apply(ctx, 2, nil); !errors.Is(err, importing.ErrExecutionConflict) {
		t.Fatalf("unexpected proof accepted: %v", err)
	}
	if got, err := first.Close(ctx, 2, "forbidden"); err != nil ||
		got.State != importing.ExecutionClosed || got.Code != "forbidden" {
		t.Fatalf("could not close: %v, %v", got, err)
	}
	if err := first.apply(ctx, 2, nil); !errors.Is(err, importing.ErrExecutionConflict) {
		t.Fatalf("closed operation was applied: %v", err)
	}
	if got, err := first.Open(ctx, 3, first.deadline); err != nil || got.Code != "forbidden" {
		t.Fatalf("reopened closed operation: %v, %v", got, err)
	}
	if got, err := second.Open(ctx, 1, date.Now(ctx)); err != nil || got.Code != "import_stale" {
		t.Fatalf("reopened expired preview: %v, %v", got, err)
	}
	invalid := approval(t, ctx)
	if got, err := invalid.Close(ctx, 1, "invalid_import"); err != nil || got.State != importing.ExecutionClosed {
		t.Fatalf("invalid import did not close: %v, %v", got, err)
	}
	if got, err := invalid.Open(ctx, 2, invalid.deadline); err != nil || got.Code != "invalid_import" {
		t.Fatalf("lost validation failure: %v, %v", got, err)
	}
}

func testConcurrentClose(t *testing.T, ctx context.Context, rollback error) {
	t.Helper()
	a := approval(t, ctx)
	if _, err := a.Open(ctx, 1, a.deadline); err != nil {
		t.Fatal(err)
	}
	// Race a terminal refusal from a new worker against an attempt which
	// already owns the lock, before either transaction has committed.
	type decision struct {
		out importing.Outcome
		err error
	}
	closed := make(chan decision, 1)
	started := make(chan struct{})
	err := a.apply(ctx, 1, func() error {
		go func() {
			close(started)
			got, err := a.Close(ctx, 2, "failed")
			closed <- decision{got, err}
		}()
		<-started
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("apply before close: %v", err)
	}
	want := importing.ExecutionCommitted
	if rollback != nil {
		want = importing.ExecutionClosed
	}
	if result := <-closed; result.err != nil || result.out.State != want {
		t.Fatalf("unexpected decision: %v %v", result.out, result.err)
	}
	got, err := a.Open(ctx, 3, a.deadline)
	if err != nil || got.State != want {
		t.Fatalf("lost decision after recovery: %v %v", got, err)
	}
	if err := a.Acknowledge(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestExecutionStoreDrift(t *testing.T) {
	_, ctx := executionDatabase(t, sqlite.Driver, "")
	_, other := executionDatabase(t, sqlite.Driver, "")
	a := approval(t, ctx)
	if _, err := a.Open(other, 1, a.deadline); !errors.Is(err, importing.ErrExecutionConflict) {
		t.Fatalf("accepted new store: %v", err)
	}
	if err := a.Acknowledge(other); !errors.Is(err, importing.ErrExecutionConflict) {
		t.Fatalf("acknowledged on another writer: %v", err)
	}
	if n, err := db.Table(panelstore.Table(other, markerTable)).Count(db.Writer(other)); err != nil || n != 0 {
		t.Fatal("left a marker on a foreign writer")
	}
	if _, err := a.Open(ctx, 1, a.deadline); err != nil {
		t.Fatal(err)
	}
	// Losing the installation identity between the attempt reservation and
	// the business write cannot grant permission to use another store.
	if _, err := db.Table(panelstore.Table(ctx, "import_store")).WhereEq("id", 1).
		Update(ctx, db.Values{"store_id": rand.Text()}); err != nil {
		t.Fatal(err)
	}
	if err := a.apply(ctx, 1, nil); !errors.Is(err, importing.ErrExecutionConflict) {
		t.Fatalf("applied despite changed store: %v", err)
	}
	if _, err := a.Close(ctx, 1, "failed"); !errors.Is(err, importing.ErrExecutionConflict) {
		t.Fatalf("closed on another store: %v", err)
	}
}

func TestExecutionSchemaRecovery(t *testing.T) {
	_, ctx := importApp(t, crypt.GenerateKey(crypt.AES256CBC), "")
	if problem := importing.MissingExecutionSchema(ctx); !strings.Contains(problem, markerTable) {
		t.Fatalf("did not detect missing execution storage: %q", problem)
	}
	migrateExecution(t, ctx, fixturePrefix)
	if _, err := db.Exec(ctx, "DROP INDEX fixture_import_ack_idx"); err != nil {
		t.Fatal(err)
	}
	if problem := importing.MissingExecutionSchema(ctx); !strings.Contains(problem, "index") {
		t.Fatalf("accepted incomplete migration: %q", problem)
	}
	migrateExecution(t, ctx, fixturePrefix)
	if _, err := db.Exec(ctx, "ALTER TABLE fixture_import_executions RENAME TO old_executions"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "CREATE TABLE fixture_import_executions AS SELECT * FROM old_executions"); err != nil {
		t.Fatal(err)
	}
	if problem := importing.MissingExecutionSchema(ctx); !strings.Contains(problem, "primary key") {
		t.Fatalf("accepted marker table without a primary key: %q", problem)
	}
}

func testExecutionRetention(t *testing.T, ctx context.Context, app *laraveltest.Client) {
	t.Helper()
	a := approval(t, ctx)
	if _, err := a.Open(ctx, 1, a.deadline); err != nil {
		t.Fatal(err)
	}
	aborted := errors.New("rollback")
	if err := a.apply(ctx, 1, func() error { return aborted }); !errors.Is(err, aborted) {
		t.Fatalf("lost rollback: %v", err)
	}
	due := date.Now(ctx).Add(24 * time.Hour)
	if err := a.apply(ctx, 1, nil); err != nil {
		t.Fatalf("rollback left a receipt or marker behind: %v", err)
	}
	app.Travel(8 * 24 * time.Hour)
	if err := importing.PruneReceipts(db.Writer(ctx)); err != nil {
		t.Fatal(err)
	}
	if err := importing.PruneExecutions(ctx); err != nil {
		t.Fatal(err)
	}
	got, err := a.Open(ctx, 2, a.deadline)
	if err != nil || got.State != importing.ExecutionCommitted || got.Total != 3 || !got.ExpiresAt.Equal(due) {
		t.Fatalf("private receipt expiry changed the result: %v %v", got, err)
	}
	if err := a.Acknowledge(ctx); err != nil {
		t.Fatal(err)
	}
	app.Travel(7 * 24 * time.Hour)
	if err := a.Acknowledge(ctx); err != nil {
		t.Fatal(err)
	}
	if err := importing.PruneExecutions(ctx); err != nil {
		t.Fatal(err)
	}
	if ok, err := db.Table(panelstore.Table(ctx, markerTable)).WhereEq("ref", a.Ref).Exists(db.Writer(ctx)); err != nil || ok {
		t.Fatalf("acknowledgement retry extended retention: %v", err)
	}
	if err := a.Acknowledge(ctx); err != nil {
		t.Fatalf("lost response to acknowledgement blocked cleanup after pruning: %v", err)
	}
}
