package rbacsql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/rbac"
)

var errAlreadyManager = errors.New("flint: bootstrap participant already manages access")

// Bootstrap grants global catalog management to an explicit administrator from either
// identity source. It is an operator action and does not create login credentials.
func (store *Store) Bootstrap(ctx context.Context, principal panel.Principal) (uint64, error) {
	return store.bootstrapManager(ctx, principal, false, false)
}

func (store *Store) bootstrapManager(
	ctx context.Context, principal panel.Principal, independent, requireMember bool,
) (uint64, error) {
	if !principal.Valid() {
		return 0, rbac.ErrInvalid
	}

	var previous uint64
	generation, err := store.mutate(ctx, func(tx *sql.Tx, generation uint64) error {
		previous = generation - 1
		if independent {
			if err := store.checkIndependentBootstrapTarget(ctx, tx, principal); err != nil {
				return err
			}
		} else if requireMember {
			if err := store.checkBootstrapMembership(ctx, tx, principal); err != nil {
				return err
			}
		}
		allowed, err := store.managerExists(ctx, tx, principalKey(principal))
		if err != nil {
			return err
		}
		if allowed {
			return errAlreadyManager
		}
		return store.bootstrap(ctx, tx, principal)
	})
	if errors.Is(err, errAlreadyManager) {
		return previous, nil
	}
	return generation, err
}

// The catalogue lock is held, so trash and membership removal cannot race
// this eligibility check and the grant. This command never admits a new
// independent account to the panel.
func (store *Store) checkIndependentBootstrapTarget(ctx context.Context, tx *sql.Tx, principal panel.Principal) error {
	id, err := strconv.ParseInt(principal.Subject, 10, 64)
	if principal.Namespace != panel.AdminNamespace || err != nil || id <= 0 || strconv.FormatInt(id, 10) != principal.Subject {
		return rbac.ErrDenied
	}
	// The owner gets membership from the owner catalogue, not a row in
	// rbac_members. ownerExists already checks that the account is active.
	if owner, err := store.ownerExists(ctx, tx, principalKey(principal)); err != nil || owner {
		return err
	}
	query := "SELECT EXISTS (SELECT 1 FROM " + store.table(panelstore.AdminAccounts) + " WHERE id = ? AND deleted_at IS NULL)" +
		" AND EXISTS (SELECT 1 FROM " + store.table(membersTable) + " WHERE member_key = ?)"
	var allowed bool
	if err := tx.QueryRowContext(ctx, store.bind(query), id, principalKey(principal)).Scan(&allowed); err != nil {
		return err
	}
	if !allowed {
		return rbac.ErrDenied
	}
	return nil
}

func (store *Store) checkBootstrapMembership(ctx context.Context, tx *sql.Tx, principal panel.Principal) error {
	query := "SELECT EXISTS (SELECT 1 FROM " + store.table(membersTable) + " WHERE member_key = ?)"
	var allowed bool
	if err := tx.QueryRowContext(ctx, store.bind(query), principalKey(principal)).Scan(&allowed); err != nil {
		return err
	}
	if !allowed {
		return rbac.ErrDenied
	}
	return nil
}

func (store *Store) bootstrap(ctx context.Context, tx *sql.Tx, principal panel.Principal) error {
	if err := store.addMember(ctx, tx, principal); err != nil {
		return err
	}
	roleID, err := store.bootstrapRole(ctx, tx)
	if err != nil {
		return err
	}
	return store.assign(ctx, tx, rbac.Assignment{Principal: principal, RoleID: roleID})
}

func (store *Store) bootstrapRole(ctx context.Context, tx *sql.Tx) (string, error) {
	const preferredID = "flint.access-manager"
	roles, err := store.readRoles(ctx, tx)
	if err != nil {
		return "", err
	}
	ids := make(map[string]struct{}, len(roles))
	for _, role := range roles {
		if len(role.Permissions) == 1 && role.Permissions[0] == rbac.AccessManage {
			return role.ID, nil
		}
		ids[role.ID] = struct{}{}
	}

	id := preferredID
	for suffix := 2; ; suffix++ {
		if _, occupied := ids[id]; !occupied {
			break
		}
		id = preferredID + "-" + strconv.Itoa(suffix)
	}
	err = store.putRole(ctx, tx, rbac.Role{ID: id, Name: "Access manager", Permissions: []string{rbac.AccessManage}})
	return id, err
}

type bootstrapCommand struct {
	prefix        string
	independent   bool
	requireMember bool
	verify        func(context.Context, panel.Principal) error
	publish       func(context.Context, uint64) error
}

// BootstrapCommand returns the operator command for provisioning or restoring an access manager.
func BootstrapCommand(
	prefix string, independent, requireMember bool, verify func(context.Context, panel.Principal) error,
	publish func(context.Context, uint64) error,
) laravel.Command {
	return &bootstrapCommand{
		prefix: prefix, independent: independent, requireMember: requireMember,
		verify: verify, publish: publish,
	}
}

func (*bootstrapCommand) Name() string { return "flint:admin:access:bootstrap" }

func (*bootstrapCommand) Aliases() []string { return []string{"flint:access:bootstrap"} }

func (*bootstrapCommand) Description() string {
	return "Grant global access management to a verified administrator."
}

func (*bootstrapCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{
		{Name: "NAMESPACE", Description: "The Flint principal namespace", Required: true},
		{Name: "SUBJECT", Description: "The exact account ID within that namespace", Required: true},
	}
}

func (cmd *bootstrapCommand) Run(ctx context.Context, output *console.Console) error {
	principal := panel.Principal{Namespace: output.Args[0], Subject: output.Args[1]}
	if !principal.Valid() {
		return rbac.ErrInvalid
	}
	if !cmd.independent && cmd.verify == nil {
		return errors.New("flint: configure Access.VerifyBootstrapTarget to verify the target administrator")
	}
	if cmd.verify != nil {
		if err := cmd.verify(ctx, principal); err != nil {
			return fmt.Errorf("flint: verify bootstrap target: %w", err)
		}
	}
	store := New(cmd.prefix, db.From(ctx).Writer())
	if cmd.independent {
		store = NewWithIndependentOwners(cmd.prefix, db.From(ctx).Writer())
	}
	generation, err := store.bootstrapManager(ctx, principal, cmd.independent, cmd.requireMember)
	if err != nil {
		return err
	}
	output.Line("Flint access management granted.")
	if cmd.publish != nil && cmd.publish(context.WithoutCancel(ctx), generation) != nil {
		output.Warn("Access was saved. Other instances can pick it up on their next scheduled refresh.")
	}
	return nil
}
