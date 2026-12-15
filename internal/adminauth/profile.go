package adminauth

import (
	"context"

	"go.laravel.com/db"
)

// UpdateProfile serializes the write with account changes. The host writes
// additional fields on the same connection using the transaction context.
func UpdateProfile(ctx context.Context, account Account, name string, save func(context.Context) error) error {
	return db.Transaction(ctx, func(tx context.Context) error {
		if err := lockAccount(tx, account); err != nil {
			if db.IsNotFound(err) {
				return ErrInvalid
			}
			return err
		}
		if err := UpdateDisplayName(tx, account, name); err != nil {
			return err
		}
		return save(tx)
	})
}
