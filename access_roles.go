package flint

import (
	"context"
	"fmt"
	"slices"

	"github.com/assurrussa/flint/internal/rbac"
)

func (p *Panel) prepareAccessRoleChange(
	ctx context.Context, actor Principal, source AccessSource, change AccessChange,
) (AccessChange, error) {
	registered := p.operations.Load().permissions
	switch change.Operation {
	case rbac.CreateRole:
		return change, validateRolePermissions(change.Role.Permissions, registered, nil)
	case rbac.PutRole:
		snapshot, _, err := loadManagedAccess(ctx, actor, source)
		if err != nil {
			return AccessChange{}, err
		}
		if snapshot.Generation != change.ExpectedGeneration {
			return AccessChange{}, ErrAccessConflict
		}
		// Apply checks this same generation under the writer lock. If a competing
		// edit drops an inactive grant after this read, it cannot be reintroduced.
		var previous []string
		for _, role := range snapshot.Roles {
			if role.ID == change.Role.ID {
				previous = role.Permissions
				break
			}
		}
		return preserveDormantPermissions(change, registered, previous)
	default:
		return change, nil
	}
}

func preserveDormantPermissions(change AccessChange, registered map[string]bool, previous []string) (AccessChange, error) {
	dormant := make(map[string]bool)
	for _, key := range previous {
		if !registered[key] {
			dormant[key] = true
		}
	}
	for _, key := range change.RemoveDormantPermissions {
		if !dormant[key] {
			return AccessChange{}, fmt.Errorf("%w: %q is not an inactive permission on this role", ErrAccessInvalid, key)
		}
		delete(dormant, key)
	}
	if err := validateRolePermissions(change.Role.Permissions, registered, dormant); err != nil {
		return AccessChange{}, err
	}
	for _, key := range change.Role.Permissions {
		delete(dormant, key)
	}
	if len(dormant) != 0 {
		permissions := slices.Clone(change.Role.Permissions)
		for _, key := range previous {
			if dormant[key] {
				permissions = append(permissions, key)
			}
		}
		change.Role.Permissions = permissions
	}
	change.RemoveDormantPermissions = nil
	return change, nil
}

func validateRolePermissions(permissions []string, registered, dormant map[string]bool) error {
	for _, key := range permissions {
		if !registered[key] && !dormant[key] {
			return fmt.Errorf("%w: unknown permission %q", ErrAccessInvalid, key)
		}
	}
	return nil
}

// CreateRole inserts a new role at expectedGeneration. An existing ID is an
// error, not an update. Like ChangeAccess, it requires a verified manager.
func (p *Panel) CreateRole(ctx context.Context, expectedGeneration uint64, role AccessRole) (uint64, error) {
	return p.ChangeAccess(ctx, AccessChange{
		ExpectedGeneration: expectedGeneration,
		Operation:          AccessCreateRole,
		Role:               role,
	})
}

// AssignRole grants a role to an existing participant at expectedGeneration.
// It retains the assignment's scope and the checks performed by ChangeAccess.
func (p *Panel) AssignRole(ctx context.Context, expectedGeneration uint64, assignment AccessAssignment) (uint64, error) {
	return p.ChangeAccess(ctx, AccessChange{
		ExpectedGeneration: expectedGeneration,
		Operation:          AccessAssignRole,
		Assignment:         assignment,
	})
}
