package access

import (
	"context"

	"github.com/assurrussa/flint/internal/rbac"
)

func (p *Service) prepareAccessRoleChange(
	ctx context.Context, actor Principal, source Source, change Change,
) (Change, error) {
	registered := p.State.permissions
	var snapshot Snapshot
	if change.Operation == rbac.PutRole {
		var err error
		snapshot, _, err = loadManagedAccess(ctx, actor, source)
		if err != nil {
			return Change{}, err
		}
	}
	return rbac.PrepareRoleChange(change, registered, snapshot)
}

// CreateRole inserts a new role at expectedGeneration. An existing ID is an
// error, not an update. Like ChangeAccess, it requires a verified manager.
func (p *Service) CreateRole(ctx context.Context, expectedGeneration uint64, role Role) (uint64, error) {
	return p.ChangeAccess(ctx, Change{
		ExpectedGeneration: expectedGeneration,
		Operation:          CreateRole,
		Role:               role,
	})
}

// AssignRole grants a role to an existing participant at expectedGeneration.
// It retains the assignment's scope and the checks performed by ChangeAccess.
func (p *Service) AssignRole(ctx context.Context, expectedGeneration uint64, assignment Assignment) (uint64, error) {
	return p.ChangeAccess(ctx, Change{
		ExpectedGeneration: expectedGeneration,
		Operation:          AssignRole,
		Assignment:         assignment,
	})
}
