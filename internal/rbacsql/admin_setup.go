package rbacsql

import (
	"context"
	"database/sql"
	"errors"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/rbac"
)

const (
	adminSetupTable = "admin_setup"
	adminOwnerTable = "admin_owners"
)

var (
	ErrAdminSetupClosed  = errors.New("flint: first administrator setup is closed")
	ErrAdminOwnerMissing = errors.New("flint: no administrator uses that email address")
	errAdminEmailInUse   = errors.New("flint: an administrator already uses this email address")
)

type adminSetupState struct {
	Complete bool
}

// AdminSetupMigrations installs the one-time setup fence and owner membership
// for independent administration, including installations without Access.
func AdminSetupMigrations() []db.Migration {
	return []db.Migration{{Name: "2026_12_04_000011_create_flint_admin_setup", Run: migrateAdminSetup}}
}

func migrateAdminSetup(ctx context.Context) error {
	dialect := db.From(ctx).Writer().Dialect()
	setup := panelstore.Table(ctx, adminSetupTable)
	if err := ensureTable(ctx, dialect, setup, func(table *schema.Blueprint) {
		table.Integer(singletonColumn).Primary()
		table.BigInteger("revision")
		table.Boolean(setupCompleteColumn)
	}); err != nil {
		return err
	}
	owners := panelstore.Table(ctx, adminOwnerTable)
	if err := ensureTable(ctx, dialect, owners, func(table *schema.Blueprint) {
		table.BigInteger("account_id").Primary()
		table.String(memberKeyColumn).Length(64)
	}); err != nil {
		return err
	}

	state := db.Table(setup).On(db.From(ctx).Writer()).WhereEq(singletonColumn, 1)
	exists, err := state.Exists(ctx)
	if err != nil || exists {
		return err
	}
	existingAdmins, err := adminAccounts(ctx).Exists(ctx)
	if err != nil {
		return err
	}
	return state.Insert(ctx, db.Values{singletonColumn: 1, "revision": 0, setupCompleteColumn: existingAdmins})
}

func adminAccounts(ctx context.Context) *db.Query {
	return db.Table(panelstore.Table(ctx, panelstore.AdminAccounts)).On(db.From(ctx).Writer())
}

func adminSetupRow(ctx context.Context) *db.Query {
	return db.Table(panelstore.Table(ctx, adminSetupTable)).On(db.From(ctx).Writer()).WhereEq(singletonColumn, 1)
}

// AdminSetupAvailable reports whether a web bootstrap can still be attempted.
// The final check is repeated under the write lock during provisioning.
func AdminSetupAvailable(ctx context.Context) (bool, error) {
	state, err := adminSetupRow(ctx).First[adminSetupState](ctx)
	if err != nil || state.Complete {
		return false, err
	}
	exists, err := adminAccounts(ctx).Exists(ctx)
	return !exists && err == nil, err
}

// ProvisionAdmin creates the first account and its system role atomically.
// The console is also allowed to repair a previously configured empty catalog.
func ProvisionAdmin(
	ctx context.Context, builtInAccess, browser bool, email, passwordHash string,
	audit func(context.Context, int64) error,
) (uint64, error) {
	return changeAdminOwner(ctx, builtInAccess, func(ctx context.Context, state adminSetupState) (int64, error) {
		if browser && state.Complete {
			return 0, ErrAdminSetupClosed
		}
		accounts := adminAccounts(ctx)
		exists, err := accounts.Exists(ctx)
		if err != nil {
			return 0, err
		}
		if exists {
			return 0, ErrAdminSetupClosed
		}
		return insertAdmin(ctx, email, passwordHash, audit)
	})
}

// ProvisionAdditionalAdmin creates a regular account only in an existing
// installation. An empty catalog must still use the atomic owner bootstrap.
func ProvisionAdditionalAdmin(
	ctx context.Context, email, passwordHash string, audit func(context.Context, int64) error,
) (bool, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (bool, error) {
		state, err := lockAdminSetup(ctx)
		if err != nil || !state.Complete {
			return false, err
		}
		exists, err := adminAccounts(ctx).Exists(ctx)
		if err != nil || !exists {
			return false, err
		}
		_, err = insertAdmin(ctx, email, passwordHash, audit)
		return err == nil, err
	})
}

func insertAdmin(ctx context.Context, email, passwordHash string, audit func(context.Context, int64) error) (int64, error) {
	id, err := adminAccounts(ctx).InsertGetID(ctx, db.Values{"email": email, "password_hash": passwordHash})
	if db.IsUniqueViolation(err) {
		return 0, errAdminEmailInUse
	}
	if err == nil && audit != nil {
		err = audit(ctx, id)
	}
	return id, err
}

// DesignateAdminOwner explicitly grants the system role to an existing account.
func DesignateAdminOwner(
	ctx context.Context, builtInAccess bool, email string,
	audit func(context.Context, int64) error,
) (uint64, error) {
	return changeAdminOwner(ctx, builtInAccess, func(ctx context.Context, _ adminSetupState) (int64, error) {
		account, err := adminAccounts(ctx).Select("id", "email").WhereNull("deleted_at").WhereEq("email", email).First[struct {
			ID    int64
			Email string
		}](ctx)
		if db.IsNotFound(err) || err == nil && account.Email != email {
			return 0, ErrAdminOwnerMissing
		}
		if err != nil {
			return 0, err
		}
		if audit != nil {
			if err := audit(ctx, account.ID); err != nil {
				return 0, err
			}
		}
		return account.ID, nil
	})
}

func changeAdminOwner(
	ctx context.Context, builtInAccess bool, selectAccount func(context.Context, adminSetupState) (int64, error),
) (uint64, error) {
	if db.InTransaction(ctx) {
		return 0, rbac.ErrInvalid
	}
	return db.TransactionValue(ctx, func(ctx context.Context) (uint64, error) {
		writer := db.From(ctx).Writer()
		var generation uint64
		if builtInAccess {
			table := panelstore.Table(ctx, generationTable)
			// Catalog mutations take this same lock before looking up owners.
			if _, err := writer.Exec(ctx, "UPDATE "+table+" SET generation = generation + 1 WHERE singleton_id = 1"); err != nil {
				return 0, err
			}
			row, err := db.Table(table).On(writer).WhereEq(singletonColumn, 1).First[struct{ Generation uint64 }](ctx)
			if err != nil {
				return 0, err
			}
			generation = row.Generation
		}
		state, err := lockAdminSetup(ctx)
		if err != nil {
			return 0, err
		}
		id, err := selectAccount(ctx, state)
		if err != nil {
			return 0, err
		}
		if id <= 0 {
			return 0, ErrAdminOwnerMissing
		}
		if err := addAdminOwner(ctx, id); err != nil {
			return 0, err
		}
		_, err = adminSetupRow(ctx).Update(ctx, db.Values{setupCompleteColumn: true})
		return generation, err
	})
}

func lockAdminSetup(ctx context.Context) (adminSetupState, error) {
	setup := panelstore.Table(ctx, adminSetupTable)
	if _, err := db.Exec(db.Writer(ctx), "UPDATE "+setup+" SET revision = revision + 1 WHERE singleton_id = 1"); err != nil {
		return adminSetupState{}, err
	}
	return adminSetupRow(ctx).First[adminSetupState](ctx)
}

func addAdminOwner(ctx context.Context, id int64) error {
	owners := db.Table(panelstore.Table(ctx, adminOwnerTable)).On(db.From(ctx).Writer())
	exists, err := owners.WhereEq("account_id", id).Exists(ctx)
	if err != nil || exists {
		return err
	}
	return owners.Insert(ctx, db.Values{"account_id": id, memberKeyColumn: principalKey(adminPrincipal(id))})
}

func adminPrincipal(id int64) panel.Principal {
	return panel.Principal{Namespace: panel.AdminNamespace, Subject: strconv.FormatInt(id, 10)}
}

func (store *Store) activeOwners() string {
	return store.table(adminOwnerTable) + " o JOIN " + store.table(panelstore.AdminAccounts) +
		" a ON a.id = o.account_id AND a.deleted_at IS NULL"
}

func (store *Store) ownerExists(ctx context.Context, tx *sql.Tx, memberKey string) (bool, error) {
	query := "SELECT EXISTS (SELECT 1 FROM " + store.activeOwners()
	var args []any
	if memberKey != "" {
		query += " WHERE o.member_key = ?"
		args = append(args, memberKey)
	}
	var found bool
	err := tx.QueryRowContext(ctx, store.bind(query+")"), args...).Scan(&found)
	return found, err
}

// Removing a participant is the only public catalog operation that can remove
// the system role. The generation lock is held by the outer mutation.
func (store *Store) removeOwnerMembership(ctx context.Context, tx *sql.Tx, actor, target panel.Principal) error {
	targetKey := principalKey(target)
	owner, err := store.ownerExists(ctx, tx, targetKey)
	if err != nil || !owner {
		return err
	}
	actingOwner, err := store.ownerExists(ctx, tx, principalKey(actor))
	if err != nil {
		return err
	}
	if !actingOwner {
		return rbac.ErrDenied
	}
	if err := store.deleteBy(ctx, tx, adminOwnerTable, memberKeyColumn, targetKey); err != nil {
		return err
	}
	remaining, err := store.ownerExists(ctx, tx, "")
	if err != nil {
		return err
	}
	if !remaining {
		return rbac.ErrLastSuperuser
	}
	return nil
}
