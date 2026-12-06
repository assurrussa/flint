package rbacsql

import (
	"context"
	"time"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/rbac"
)

// ChangeAdminTrash changes admission, not identity or role assignments. Owner
// changes and account transitions share the same catalog lock; owner removal
// must be a separate, explicit operator action before discarding an account.
func ChangeAdminTrash(ctx context.Context, actorID, targetID, expectedVersion int64, restore bool) error {
	if db.InTransaction(ctx) || targetID <= 0 || expectedVersion < 0 {
		return rbac.ErrInvalid
	}
	return db.Transaction(ctx, func(tx context.Context) error {
		if err := lockCurrentOwner(tx, actorID, true); err != nil {
			return err
		}
		owner, err := db.Table(panelstore.Table(tx, adminOwnerTable)).On(db.From(tx).Writer()).
			WhereEq("account_id", targetID).Exists(tx)
		if err != nil {
			return err
		}
		if owner {
			return rbac.ErrDenied
		}
		q := adminAccounts(tx).WhereEq("id", targetID).WhereEq("security_version", expectedVersion)
		var deletedAt any
		if restore {
			q = q.WhereNotNull("deleted_at")
		} else {
			q = q.WhereNull("deleted_at")
			deletedAt = time.Now().UTC()
		}
		n, err := q.Update(tx, db.Values{"deleted_at": deletedAt, "security_version": db.Raw("security_version + 1")})
		if err != nil {
			return err
		}
		if n != 1 {
			return rbac.ErrConflict
		}
		return nil
	})
}
