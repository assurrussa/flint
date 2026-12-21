package adminauth

import (
	"context"

	"go.laravel.com/date"
)

const proofCleanupBatch = 100

func pruneExpiredProofs(ctx context.Context) error {
	for _, table := range []string{AdminProofs, adminMailBudget} {
		if err := pruneExpiredRows(ctx, table); err != nil {
			return err
		}
	}
	return nil
}

func pruneExpiredRows(ctx context.Context, table string) error {
	now := date.Now(ctx).Unix()
	rows, err := securityTableQuery(ctx, table).Select("id").WhereLe(expiryField, now).
		OrderBy(expiryField).OrderBy("id").Limit(proofCleanupBatch).Get[struct{ ID string }](ctx)
	if err != nil || len(rows) == 0 {
		return err
	}
	ids := make([]string, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	// A stable reset or email challenge ID can be reused after expiry.
	// Check the expiry again before deleting a row selected by another request.
	_, err = securityTableQuery(ctx, table).WhereIn("id", ids).WhereLe(expiryField, now).Delete(ctx)
	return err
}
