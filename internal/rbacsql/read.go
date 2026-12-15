package rbacsql

import (
	"context"
	"database/sql"
	"encoding/base64"
	"fmt"

	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/rbac"
)

func (store *Store) readMembers(ctx context.Context, tx snapshotReader) ([]panel.Principal, error) {
	query := "SELECT member_namespace, member_subject FROM " + store.table(membersTable) + " ORDER BY member_key"
	return collect(ctx, tx, query, func(row *sql.Rows) (panel.Principal, error) {
		var principal panel.Principal
		var subject string
		if err := row.Scan(&principal.Namespace, &subject); err != nil {
			return panel.Principal{}, err
		}
		var err error
		principal.Subject, err = decodeText(subject)
		return principal, err
	})
}

func (store *Store) includeOwners(ctx context.Context, tx snapshotReader, snapshot *rbac.Snapshot) error {
	query := "SELECT o.account_id FROM " + store.activeOwners() + " ORDER BY o.account_id"
	owners, err := collect(ctx, tx, query, func(row *sql.Rows) (panel.Principal, error) {
		var id int64
		if err := row.Scan(&id); err != nil {
			return panel.Principal{}, err
		}
		return adminPrincipal(id), nil
	})
	if err != nil {
		return err
	}
	snapshot.Superusers = owners
	known := make(map[panel.Principal]struct{}, len(snapshot.Members))
	for _, member := range snapshot.Members {
		known[member] = struct{}{}
	}
	for _, owner := range owners {
		if _, found := known[owner]; !found {
			snapshot.Members = append(snapshot.Members, owner)
		}
	}
	return nil
}

func (store *Store) readRoles(ctx context.Context, tx snapshotReader) ([]rbac.Role, error) {
	query := "SELECT role_id, display_name FROM " + store.table(rolesTable) + " ORDER BY role_id"
	roles, err := collect(ctx, tx, query, func(row *sql.Rows) (rbac.Role, error) {
		role := rbac.Role{Permissions: []string{}}
		err := row.Scan(&role.ID, &role.Name)
		return role, err
	})
	if err != nil {
		return nil, err
	}

	type permission struct{ roleID, key string }
	query = "SELECT role_id, permission_key FROM " + store.table(permissionsTable) + " ORDER BY role_id, permission_key"
	permissions, err := collect(ctx, tx, query, func(row *sql.Rows) (permission, error) {
		var permission permission
		err := row.Scan(&permission.roleID, &permission.key)
		return permission, err
	})
	if err != nil {
		return nil, err
	}

	byID := make(map[string]int, len(roles))
	for i, role := range roles {
		byID[role.ID] = i
	}
	for _, permission := range permissions {
		i, found := byID[permission.roleID]
		if !found {
			return nil, fmt.Errorf("%w: permission has no role", rbac.ErrInvalid)
		}
		roles[i].Permissions = append(roles[i].Permissions, permission.key)
	}
	return roles, nil
}

func (store *Store) readAssignments(ctx context.Context, tx snapshotReader) ([]rbac.Assignment, error) {
	query := "SELECT m.member_namespace, m.member_subject, a.role_id, a.scope_kind, a.scope_id FROM " +
		store.table(assignmentsTable) + " a LEFT JOIN " + store.table(membersTable) +
		" m ON m.member_key = a.member_key ORDER BY a.assignment_key"

	return collect(ctx, tx, query, func(row *sql.Rows) (rbac.Assignment, error) {
		var assignment rbac.Assignment
		var subject, scopeID string
		scanErr := row.Scan(&assignment.Principal.Namespace, &subject, &assignment.RoleID, &assignment.Scope.Kind, &scopeID)
		if scanErr != nil {
			return rbac.Assignment{}, scanErr
		}
		var err error
		assignment.Principal.Subject, err = decodeText(subject)
		if err != nil {
			return rbac.Assignment{}, err
		}
		assignment.Scope.ID, err = decodeText(scopeID)
		return assignment, err
	})
}

// Encode opaque IDs to preserve exact bytes independently of database collation and encoding.
func encodeText(text string) string { return base64.RawStdEncoding.EncodeToString([]byte(text)) }

func decodeText(text string) (string, error) {
	decoded, err := base64.RawStdEncoding.DecodeString(text)
	return string(decoded), err
}
