package rbac

import (
	"fmt"
	"slices"
)

// PrepareRoleChange validates new permissions and retains dormant grants when
// replacing a role. Only PutRole requires the current authorized snapshot.
func PrepareRoleChange(change Change, registered map[string]bool, snapshot Snapshot) (Change, error) {
	switch change.Operation {
	case CreateRole:
		return change, validateRolePermissions(change.Role.Permissions, registered, nil)
	case PutRole:
		// Apply checks this generation under the writer lock. A concurrent
		// revocation cannot be reintroduced from an older snapshot.
		if snapshot.Generation != change.ExpectedGeneration {
			return Change{}, ErrConflict
		}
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

func preserveDormantPermissions(change Change, registered map[string]bool, previous []string) (Change, error) {
	dormant := make(map[string]bool)
	for _, key := range previous {
		if !registered[key] {
			dormant[key] = true
		}
	}
	for _, key := range change.RemoveDormantPermissions {
		if !dormant[key] {
			return Change{}, fmt.Errorf("%w: %q is not an inactive permission on this role", ErrInvalid, key)
		}
		delete(dormant, key)
	}
	if err := validateRolePermissions(change.Role.Permissions, registered, dormant); err != nil {
		return Change{}, err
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
			return fmt.Errorf("%w: unknown permission %q", ErrInvalid, key)
		}
	}
	return nil
}
