package importing

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/panelstore"
)

const storeTable = "import_store"

// BusinessMigrations belongs to the host's business connection. Neither
// registering a resource nor previewing a file may run DDL on that pool.
func BusinessMigrations(prefix string) []db.Migration {
	return RequiredBusinessMigrations(prefix, true)
}

// RequiredBusinessMigrations selects the storage needed by the installed import policy.
// Synchronous imports can run without an independent execution ledger.
func RequiredBusinessMigrations(prefix string, queued bool) []db.Migration {
	receipts := Migration()
	migrations := []db.Migration{
		{Name: "2026_12_17_100000_create_" + prefix + panelstore.ImportResults, Run: receipts.Run},
		{Name: "2026_12_17_100001_create_" + prefix + storeTable, Run: createStore},
	}
	if queued {
		migrations = append(migrations, db.Migration{
			Name: "2026_12_17_100002_create_" + prefix + executionTable, Run: createExecutions,
		})
	}
	for i, migration := range migrations {
		migrations[i].Run = func(ctx context.Context) error {
			if err := panelstore.ValidatePrefix(prefix); err != nil {
				return err
			}
			return migration.Run(panelstore.WithPrefix(ctx, prefix))
		}
	}
	return migrations
}

// A stable, non-secret ID separates receipts on two databases with the same
// panel prefix and identical rows. Never use a DSN or a process-local pointer.
func createStore(ctx context.Context) error {
	table := panelstore.Table(ctx, storeTable)
	if exists, err := schema.HasTable(ctx, table); err != nil {
		return err
	} else if !exists {
		if err := schema.Create(ctx, table, func(t *schema.Blueprint) {
			t.Integer("id").Primary()
			t.String("store_id").Length(64)
		}); err != nil {
			return err
		}
	}
	// Safe to rerun after interrupted DDL without invalidating existing proofs.
	_, err := db.Table(table).InsertOrIgnore(ctx, db.Values{"id": 1, "store_id": rand.Text()})
	return err
}

// ReceiptTables describes the result storage shared by panel and business imports.
func ReceiptTables() map[string][]string {
	return map[string][]string{panelstore.ImportResults: {"id", resultColumn, expiryColumn}}
}

// RequiredBusinessTables describes the tables on an explicit import connection.
func RequiredBusinessTables(queued bool) map[string][]string {
	tables := ReceiptTables()
	tables[storeTable] = []string{"id", "store_id"}
	if queued {
		tables[executionTable] = executionColumns()
	}
	return tables
}

// MissingBusinessMetadata checks the installation identity and the constraints
// on queued executions independently of the physical table and column checks.
func MissingBusinessMetadata(ctx context.Context, queued bool) string {
	if _, err := BindStore(ctx); err != nil {
		return panelstore.Table(ctx, storeTable) + " (missing or unreadable store_id at id 1)"
	}
	if queued {
		return missingExecutionIndexes(ctx)
	}
	return ""
}

// MissingBusinessSchema reports only public table names and field names. Never
// forward driver errors, SQL parameters or a store identity to the doctor output.
func MissingBusinessSchema(ctx context.Context) string {
	tables := RequiredBusinessTables(false)
	store := panelstore.Table(ctx, storeTable)
	if ok, err := schema.HasColumns(ctx, store, tables[storeTable]...); err != nil || !ok {
		return store + " (id, store_id)"
	}
	if problem := MissingBusinessMetadata(ctx, false); problem != "" {
		return problem
	}
	receipts := panelstore.Table(ctx, panelstore.ImportResults)
	if ok, err := schema.HasColumns(ctx, receipts, tables[panelstore.ImportResults]...); err != nil || !ok {
		return receipts + " (id, payload, expires_at)"
	}
	return ""
}

type storeKey struct{}

// BindStore binds both signing and verification to the same durable writer.
func BindStore(ctx context.Context) (context.Context, error) {
	id, err := readStore(ctx)
	if err != nil {
		return nil, err
	}
	return context.WithValue(ctx, storeKey{}, id), nil
}

func readStore(ctx context.Context) (string, error) {
	q := db.Table(panelstore.Table(ctx, storeTable)).WhereEq("id", 1)
	if db.InTransaction(ctx) {
		q = q.SharedLock()
	}
	row, err := q.First[struct{ StoreID string }](db.Writer(ctx))
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(row.StoreID) == "" {
		return "", errors.New("missing import store identity")
	}
	return row.StoreID, nil
}
