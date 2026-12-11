package flint

import (
	"context"

	"github.com/assurrussa/flint/internal/rbac"
)

func (p *Panel) prepareAccessRoleChange(
	ctx context.Context, actor Principal, source AccessSource, change AccessChange,
) (AccessChange, error) {
	registered := p.operations.Load().permissions
	var snapshot AccessSnapshot
	if change.Operation == rbac.PutRole {
		var err error
		snapshot, _, err = loadManagedAccess(ctx, actor, source)
		if err != nil {
			return AccessChange{}, err
		}
	}
	return rbac.PrepareRoleChange(change, registered, snapshot)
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
