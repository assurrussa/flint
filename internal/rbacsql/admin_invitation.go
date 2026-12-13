package rbacsql

import (
	"context"
	"errors"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/rbac"
)

// LockInvitationOwner checks the authoritative owner and serializes the
// invitation operation with access catalog writes and ownership changes.
func LockInvitationOwner(ctx context.Context, ownerID int64) error {
	return lockCurrentOwner(ctx, ownerID, false)
}

// LockGeneration takes the catalogue writer lock before an account lock.
func LockGeneration(ctx context.Context) error {
	if !db.InTransaction(ctx) {
		return rbac.ErrDenied
	}
	table := panelstore.Table(ctx, generationTable)
	_, err := db.Exec(db.Writer(ctx), "UPDATE "+table+" SET generation = generation WHERE singleton_id = 1")
	return err
}

func lockCurrentOwner(ctx context.Context, ownerID int64, lockOwnershipChanges bool) error {
	if ownerID <= 0 {
		return rbac.ErrDenied
	}
	if err := LockGeneration(ctx); err != nil {
		return err
	}
	// CLI owner designation also takes the setup lock when Access is disabled.
	if lockOwnershipChanges {
		if _, err := lockAdminSetup(ctx); err != nil {
			return err
		}
	}
	owners := panelstore.Table(ctx, adminOwnerTable)
	accounts := panelstore.Table(ctx, panelstore.AdminAccounts)
	found, err := db.SelectOne[bool](db.Writer(ctx),
		"SELECT EXISTS (SELECT 1 FROM "+owners+" o JOIN "+accounts+
			" a ON a.id = o.account_id WHERE o.account_id = ? AND a.deleted_at IS NULL)", ownerID)
	if err != nil {
		return err
	}
	if !found {
		return rbac.ErrDenied
	}
	return nil
}

func AdminEmailExists(ctx context.Context, email string) (bool, error) {
	return adminAccounts(ctx).WhereEq("email", email).Exists(ctx)
}

func AdminEmailInUse(err error) bool { return errors.Is(err, errAdminEmailInUse) }

// InsertInvitedAdmin must follow LockInvitationOwner in the same transaction.
// It admits one ordinary principal without a role assignment or ownership.
func InsertInvitedAdmin(
	ctx context.Context, email, passwordHash string, audit func(context.Context, int64) error,
) (uint64, error) {
	if !db.InTransaction(ctx) {
		return 0, rbac.ErrInvalid
	}
	id, err := insertAdmin(ctx, email, passwordHash, audit)
	if err != nil {
		return 0, err
	}
	identity := adminPrincipal(id)
	member := db.Table(panelstore.Table(ctx, membersTable)).On(db.From(ctx).Writer())
	err = member.Insert(ctx, db.Values{
		"member_key": principalKey(identity), "member_namespace": identity.Namespace, "member_subject": encodeText(identity.Subject),
	})
	if err != nil {
		return 0, err
	}
	table := panelstore.Table(ctx, generationTable)
	catalog := db.Table(table).On(db.From(ctx).Writer()).WhereEq("singleton_id", 1)
	if _, err := db.Exec(db.Writer(ctx), "UPDATE "+table+" SET generation = generation + 1 WHERE singleton_id = 1"); err != nil {
		return 0, err
	}
	row, err := catalog.First[struct{ Generation uint64 }](ctx)
	return row.Generation, err
}
