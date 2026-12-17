package importing

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/panelstore"
)

const (
	confirmationLifetime = 15 * time.Minute
	resultLifetime       = 24 * time.Hour
	expiryColumn         = "expires_at"
	resultColumn         = "payload"
)

// Migration creates one shared receipt table for all writable imports in a panel.
func Migration() db.Migration {
	return db.Migration{Name: "2026_12_13_150000_create_flint_import_results", Run: func(ctx context.Context) error {
		table := panelstore.Table(ctx, panelstore.ImportResults)
		index := panelstore.Table(ctx, panelstore.ImportExpiryIndex)
		if exists, err := schema.HasTable(ctx, table); err != nil {
			return err
		} else if !exists {
			return schema.Create(ctx, table, func(t *schema.Blueprint) {
				t.String("id").Length(64).Primary()
				t.LongText(resultColumn)
				t.BigInteger(expiryColumn)
				t.Index(expiryColumn).Name(index)
			})
		}
		// A failed MySQL migration may already have created the table.
		if exists, err := schema.HasIndex(ctx, table, index); exists || err != nil {
			return err
		}
		return schema.Alter(ctx, table, func(t *schema.Blueprint) { t.Index(expiryColumn).Name(index) })
	}}
}

func results(ctx context.Context) *db.Query {
	return db.Table(panelstore.Table(ctx, panelstore.ImportResults))
}

// CanStartWrite checks the original preview deadline, independently of receipt replay.
func (c Confirmation) CanStartWrite(ctx context.Context) bool {
	return c.id != "" && date.Now(ctx).Before(c.issued.Add(confirmationLifetime))
}

// Claim must run before catalogue reads in the write transaction. An insertion
// serializes concurrent confirmations. A nil result requires Finish in the
// same transaction, or the caller must roll back the entire import.
func Claim(ctx context.Context, c Confirmation) ([]byte, error) {
	if !db.InTransaction(ctx) || c.id == "" {
		return nil, ErrInvalid
	}
	if run, ok := ctx.Value(executionKey{}).(executionAttempt); ok {
		if err := run.lock(ctx, c); err != nil {
			return nil, err
		}
	}
	if c.CanStartWrite(ctx) {
		created, err := results(ctx).InsertOrIgnore(ctx, db.Values{
			"id": c.id, resultColumn: "", expiryColumn: c.issued.Add(confirmationLifetime).Unix(),
		})
		if err != nil {
			return nil, err
		}
		if created == 1 {
			// Waiting on another transaction's rollback can exhaust this proof.
			if !c.CanStartWrite(ctx) {
				return nil, ErrStale
			}
			return nil, nil
		}
	}
	return ReadReceipt(ctx, c)
}

// ReadReceipt returns only a committed, unexpired receipt. It never claims a new write.
func ReadReceipt(ctx context.Context, c Confirmation) ([]byte, error) {
	if !db.InTransaction(ctx) || c.id == "" {
		return nil, ErrInvalid
	}
	// A locking read sees the winning transaction's committed payload even
	// when an earlier consistent read used a MySQL repeatable-read snapshot.
	row, err := results(ctx).WhereEq("id", c.id).SharedLock().First[struct {
		Payload   string
		ExpiresAt int64
	}](ctx)
	if db.IsNotFound(err) {
		return nil, ErrStale
	}
	if err != nil {
		return nil, err
	}
	if row.Payload == "" || row.ExpiresAt <= date.Now(ctx).Unix() {
		return nil, ErrStale
	}
	return []byte(row.Payload), nil
}

// Finish stores only the caller's replay data and prunes old receipts even
// when the optional background worker is disabled.
func Finish(ctx context.Context, c Confirmation, data []byte) error {
	if !db.InTransaction(ctx) || c.id == "" || len(data) == 0 {
		return ErrInvalid
	}
	now := date.Now(ctx)
	count, err := results(ctx).WhereEq("id", c.id).WhereEq(resultColumn, "").Update(ctx, db.Values{
		resultColumn: string(data), expiryColumn: now.Add(resultLifetime).Unix(),
	})
	if err != nil {
		return err
	}
	if count != 1 {
		return errors.New("flint: import result has no pending claim")
	}
	return PruneReceipts(ctx)
}

// PruneReceipts removes one bounded batch, rechecking expiry at deletion.
func PruneReceipts(ctx context.Context) error {
	now := date.Now(ctx)
	rows, err := results(ctx).Select("id").WhereLe(expiryColumn, now.Unix()).
		OrderBy(expiryColumn).OrderBy("id").Limit(100).Get[struct{ ID string }](ctx)
	if err != nil || len(rows) == 0 {
		return err
	}
	ids := make([]string, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	_, err = results(ctx).WhereIn("id", ids).WhereLe(expiryColumn, now.Unix()).Delete(ctx)
	return err
}
