package rbacsql

import (
	"context"
	"database/sql"
	"errors"
	"strconv"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/rbac"
)

var errAlreadyManager = errors.New("flint: bootstrap participant already manages access")

// Bootstrap grants global catalog management to an explicit administrator from either
// identity source. It is an operator action and does not create login credentials.
func (store *Store) Bootstrap(ctx context.Context, principal panel.Principal) (uint64, error) {
	if !principal.Valid() {
		return 0, rbac.ErrInvalid
	}

	var previous uint64
	generation, err := store.mutate(ctx, func(tx *sql.Tx, generation uint64) error {
		previous = generation - 1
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
	prefix  string
	publish func(context.Context, uint64) error
}

// BootstrapCommand returns the operator command for provisioning or restoring an access manager.
func BootstrapCommand(prefix string, publish func(context.Context, uint64) error) laravel.Command {
	return &bootstrapCommand{prefix: prefix, publish: publish}
}

func (*bootstrapCommand) Name() string { return "flint:access:bootstrap" }

func (*bootstrapCommand) Description() string {
	return "Grant global catalog management to a panel identity."
}

func (*bootstrapCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{
		{Name: "NAMESPACE", Description: "The Flint principal namespace", Required: true},
		{Name: "SUBJECT", Description: "The exact account ID within that namespace", Required: true},
	}
}

func (cmd *bootstrapCommand) Run(ctx context.Context, output *console.Console) error {
	principal := panel.Principal{Namespace: output.Args[0], Subject: output.Args[1]}
	store := New(cmd.prefix, db.From(ctx).Writer())
	generation, err := store.Bootstrap(ctx, principal)
	if err != nil {
		return err
	}
	output.Line("Flint access management granted.")
	if cmd.publish != nil && cmd.publish(context.WithoutCancel(ctx), generation) != nil {
		output.Warn("Access was saved. Other instances can pick it up on their next scheduled refresh.")
	}
	return nil
}
