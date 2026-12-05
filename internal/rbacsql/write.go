package rbacsql

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/rbac"
)

// Apply authorizes and commits one optimistic catalog change on primary.
func (store *Store) Apply(ctx context.Context, actor panel.Principal, change rbac.Change) (uint64, error) {
	if !actor.Valid() {
		return 0, rbac.ErrDenied
	}
	if err := change.Validate(); err != nil {
		return 0, err
	}

	return store.mutate(ctx, func(tx *sql.Tx, generation uint64) error {
		allowed, err := store.managerExists(ctx, tx, principalKey(actor))
		if err != nil {
			return err
		}
		if !allowed {
			return rbac.ErrDenied
		}
		if change.ExpectedGeneration != generation-1 {
			return rbac.ErrConflict
		}
		if store.independentOwners && change.Operation == rbac.RemoveMember {
			if err := store.removeOwnerMembership(ctx, tx, actor, change.Principal); err != nil {
				return err
			}
		}
		if err := store.apply(ctx, tx, change); err != nil {
			return err
		}
		managerRemains, err := store.managerExists(ctx, tx, "")
		if err != nil {
			return err
		}
		if !managerRemains {
			return rbac.ErrLastManager
		}
		return nil
	})
}

func (store *Store) mutate(ctx context.Context, mutate func(*sql.Tx, uint64) error) (uint64, error) {
	tx, err := store.begin(ctx, false)
	if err != nil {
		return 0, store.catalogFailure(ctx, err)
	}
	defer func() { _ = tx.Rollback() }()

	// The first statement reserves the writer slot on SQLite and acquires the
	// installation's row lock on PostgreSQL and MySQL before any authorization read.
	query := "UPDATE " + store.table(generationTable) + " SET generation = generation + 1 WHERE singleton_id = 1"
	if err := store.execute(ctx, tx, query); err != nil {
		return 0, store.catalogFailure(ctx, err)
	}
	generation, err := store.generation(ctx, tx)
	if err != nil {
		return 0, store.catalogFailure(ctx, err)
	}
	if err := mutate(tx, generation); err != nil {
		return 0, store.catalogFailure(ctx, err)
	}
	if err := tx.Commit(); err != nil {
		return 0, store.catalogFailure(ctx, err)
	}
	return generation, nil
}

func (store *Store) managerExists(ctx context.Context, tx *sql.Tx, memberKey string) (bool, error) {
	if store.independentOwners {
		if owner, err := store.ownerExists(ctx, tx, memberKey); err != nil || owner {
			return owner, err
		}
	}
	query := "SELECT EXISTS (SELECT 1 FROM " + store.table(assignmentsTable) + " a JOIN " +
		store.table(membersTable) + " m ON m.member_key = a.member_key JOIN " +
		store.table(rolesTable) + " r ON r.role_id = a.role_id JOIN " + store.table(permissionsTable) +
		" p ON p.role_id = r.role_id WHERE a.scope_kind = '' AND a.scope_id = '' AND p.permission_key = ?"
	args := []any{rbac.AccessManage}
	if memberKey != "" {
		query += " AND m.member_key = ?"
		args = append(args, memberKey)
	}
	var exists bool
	err := tx.QueryRowContext(ctx, store.bind(query+")"), args...).Scan(&exists)
	return exists, err
}

func (store *Store) apply(ctx context.Context, tx *sql.Tx, change rbac.Change) error {
	switch change.Operation {
	case rbac.AddMember:
		return store.addMember(ctx, tx, change.Principal)
	case rbac.RemoveMember:
		key := principalKey(change.Principal)
		if err := store.deleteBy(ctx, tx, assignmentsTable, "member_key", key); err != nil {
			return err
		}
		return store.deleteBy(ctx, tx, membersTable, "member_key", key)
	case rbac.CreateRole:
		return store.insertRole(ctx, tx, change.Role)
	case rbac.PutRole:
		return store.putRole(ctx, tx, change.Role)
	case rbac.DeleteRole:
		return store.deleteRole(ctx, tx, change.Role.ID)
	case rbac.AssignRole:
		return store.assign(ctx, tx, change.Assignment)
	case rbac.RevokeRole:
		return store.deleteBy(ctx, tx, assignmentsTable, "assignment_key", assignmentKey(change.Assignment))
	}
	return rbac.ErrInvalid
}

func (store *Store) deleteBy(ctx context.Context, tx *sql.Tx, table, column, value string) error {
	return store.execute(ctx, tx, "DELETE FROM "+store.table(table)+" WHERE "+column+" = ?", value)
}

func (store *Store) addMember(ctx context.Context, tx *sql.Tx, principal panel.Principal) error {
	table := store.table(membersTable)
	key := principalKey(principal)
	query := "INSERT INTO " + table + " (member_key, member_namespace, member_subject)" +
		" SELECT ?, ?, ? WHERE NOT EXISTS (SELECT 1 FROM " + table + " WHERE member_key = ?)"
	return store.execute(ctx, tx, query, key, principal.Namespace, encodeText(principal.Subject), key)
}

func (store *Store) putRole(ctx context.Context, tx *sql.Tx, role rbac.Role) error {
	if err := store.deleteBy(ctx, tx, permissionsTable, "role_id", role.ID); err != nil {
		return err
	}
	if err := store.deleteBy(ctx, tx, rolesTable, "role_id", role.ID); err != nil {
		return err
	}
	return store.insertRole(ctx, tx, role)
}

func (store *Store) insertRole(ctx context.Context, tx *sql.Tx, role rbac.Role) error {
	if err := store.execute(ctx, tx, "INSERT INTO "+store.table(rolesTable)+
		" (role_id, display_name) VALUES (?, ?)", role.ID, role.Name); err != nil {
		if store.driverFailure(err) == db.UniqueViolation {
			return rbac.ErrRoleExists
		}
		return err
	}
	for _, key := range role.Permissions {
		query := "INSERT INTO " + store.table(permissionsTable) + " (permission_id, role_id, permission_key) VALUES (?, ?, ?)"
		if err := store.execute(ctx, tx, query, digest(role.ID, key), role.ID, key); err != nil {
			return err
		}
	}
	return nil
}

func (store *Store) deleteRole(ctx context.Context, tx *sql.Tx, roleID string) error {
	if err := store.deleteBy(ctx, tx, assignmentsTable, "role_id", roleID); err != nil {
		return err
	}
	if err := store.deleteBy(ctx, tx, permissionsTable, "role_id", roleID); err != nil {
		return err
	}
	return store.deleteBy(ctx, tx, rolesTable, "role_id", roleID)
}

func (store *Store) assign(ctx context.Context, tx *sql.Tx, assignment rbac.Assignment) error {
	member := principalKey(assignment.Principal)
	if store.independentOwners {
		owner, err := store.ownerExists(ctx, tx, member)
		if err != nil {
			return err
		}
		if owner {
			if err := store.addMember(ctx, tx, assignment.Principal); err != nil {
				return err
			}
		}
	}
	query := "SELECT EXISTS (SELECT 1 FROM " + store.table(membersTable) +
		" WHERE member_key = ?) AND EXISTS (SELECT 1 FROM " + store.table(rolesTable) + " WHERE role_id = ?)"
	var valid bool
	if err := tx.QueryRowContext(ctx, store.bind(query), member, assignment.RoleID).Scan(&valid); err != nil {
		return err
	}
	if !valid {
		return fmt.Errorf("%w: unknown participant or role", rbac.ErrInvalid)
	}
	table := store.table(assignmentsTable)
	key := assignmentKey(assignment)
	query = "INSERT INTO " + table + " (assignment_key, member_key, role_id, scope_kind, scope_id)" +
		" SELECT ?, ?, ?, ?, ? WHERE NOT EXISTS (SELECT 1 FROM " + table + " WHERE assignment_key = ?)"
	return store.execute(ctx, tx, query, key, member, assignment.RoleID, assignment.Scope.Kind, encodeText(assignment.Scope.ID), key)
}

func principalKey(principal panel.Principal) string {
	return digest(principal.Namespace, principal.Subject)
}

func assignmentKey(assignment rbac.Assignment) string {
	return digest(principalKey(assignment.Principal), assignment.RoleID, assignment.Scope.Kind, assignment.Scope.ID)
}

// The final value is opaque. The earlier values are validated identifiers.
func digest(parts ...string) string {
	hash := sha256.New()
	for i, part := range parts {
		if i > 0 {
			_, _ = hash.Write([]byte{0})
		}
		_, _ = hash.Write([]byte(part))
	}
	return hex.EncodeToString(hash.Sum(nil))
}
