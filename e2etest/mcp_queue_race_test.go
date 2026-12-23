package e2etest_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/mcp"
)

// The existing operation scope gives the worker and the account rotation
// a deterministic rendezvous after claim, before entering the batch.
type rotatingAccountScope struct {
	mcpPartition
	claimed  chan struct{}
	rotating chan struct{}
}

func (s *rotatingAccountScope) Restore(ctx context.Context, _ flint.Principal, _ string) (context.Context, error) {
	close(s.claimed)
	select {
	case <-s.rotating:
		return ctx, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestMCPQueueAccountRace(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, env string
		driver    db.Driver
	}{
		{"sqlite", "", nil},
		{"postgres", "FLINT_TEST_MCP_QUEUE_POSTGRES_URL", postgres.Driver},
		{"mysql", "FLINT_TEST_MCP_QUEUE_MYSQL_URL", mysql.Driver},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dsn := os.Getenv(tc.env)
			if tc.env != "" && dsn == "" {
				t.Skip("provide an isolated database: " + tc.env)
			}
			checkBatchRotation(t, dsn, tc.driver)
		})
	}
}

func checkBatchRotation(t *testing.T, dsn string, driver db.Driver) {
	t.Helper()
	scope := &rotatingAccountScope{
		mcpPartition: mcpPartition{current: "north"}, claimed: make(chan struct{}), rotating: make(chan struct{}),
	}
	f := queueTestApp(t, t.TempDir(), crypt.GenerateKey(crypt.AES256CBC), dsn, driver, scope).bootstrapProposal(t, nil)
	ctx := f.app.Context()
	reader := f.commandReader(t, true)
	if err := db.Table("history_products").Insert(ctx, db.Values{
		"id": 1, "name": "old", "price": 1, "revision": 1, "team": "north", "secret": "",
	}); err != nil {
		t.Fatal(err)
	}
	changes := []mcp.Change{f.commandChange(t, reader, "1", "after")}
	p, err := reader.Update(ctx, exportKey, "rotation", changes, true)
	if err != nil || p.OperationID == "" {
		t.Fatal("queue before password change", err)
	}
	race, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- scope.rotate(race, f.member.Subject, dsn != "")
	}()
	f.app.Command("queue:work --stop-when-empty --max-jobs=1").AssertSuccessful()
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	op, err := f.p.Operations().Read(flint.WithPrincipal(ctx, f.member), p.OperationID)
	if err != nil || op.Status != "failed" || op.Processed != 0 {
		t.Fatal("batch ignored changed account version", op, err)
	}
	n, err := db.Table("history_products").WhereEq("name", "old").WhereEq("revision", 1).Count(ctx)
	if err != nil || n != 1 {
		t.Fatal("record written after password change", err)
	}
}

func (s *rotatingAccountScope) rotate(ctx context.Context, id string, rowLocks bool) error {
	select {
	case <-s.claimed:
	case <-ctx.Done():
		close(s.rotating)
		return ctx.Err()
	}
	released := false
	defer func() {
		if !released {
			close(s.rotating)
		}
	}()
	return db.Transaction(ctx, func(tx context.Context) error {
		_, err := db.Exec(tx, "UPDATE guard_admin_accounts SET security_version=security_version+1 WHERE id=?", id)
		if err != nil || !rowLocks {
			// SQLite has one writer. Release the worker only after commit.
			return err
		}
		close(s.rotating)
		released = true
		// The worker holds the generation lock while waiting on this account.
		// Commit only then, so an earlier non-locking read would be stale.
		return waitForBatchLock(ctx)
	})
}

func waitForBatchLock(ctx context.Context) error {
	for {
		err := db.Transaction(ctx, func(probe context.Context) error {
			_, e := db.SelectOne[int64](probe, "SELECT generation FROM guard_rbac_gen WHERE singleton_id=1 FOR UPDATE NOWAIT")
			return e
		})
		if err != nil {
			if strings.Contains(err.Error(), "55P03") || strings.Contains(err.Error(), "3572") ||
				strings.Contains(err.Error(), "could not obtain lock") || strings.Contains(err.Error(), "NOWAIT is set") {
				return nil
			}
			return err
		}
		select {
		case <-ctx.Done():
			return errors.New("worker did not acquire the generation lock")
		case <-time.After(10 * time.Millisecond):
		}
	}
}
