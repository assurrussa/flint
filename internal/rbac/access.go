// Package rbac defines transport-independent panel membership and access decisions.
package rbac

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/assurrussa/flint/internal/panel"
)

// AccessManage grants access to the authoritative role and membership catalog.
const AccessManage = "access.manage"

// Mutations of the role and membership catalog.
const (
	AddMember    = "add_member"
	RemoveMember = "remove_member"
	CreateRole   = "create_role"
	PutRole      = "put_role"
	DeleteRole   = "delete_role"
	AssignRole   = "assign_role"
	RevokeRole   = "revoke_role"
)

// Typed access failures are independent of protocol.
var (
	ErrDenied        = errors.New("flint: access denied")
	ErrRoleExists    = errors.New("flint: role ID already exists")
	ErrConflict      = errors.New("flint: access catalog changed")
	ErrInvalid       = errors.New("flint: invalid access catalog data")
	ErrLastManager   = errors.New("flint: an active global access manager is required")
	ErrLastSuperuser = errors.New("flint: an active superuser is required")
	ErrUnavailable   = errors.New("flint: access decisions unavailable")
	ErrReadOnly      = errors.New("flint: access source is read-only")
)

// ScopeRef identifies one area in a host domain. Its zero value grants access across the panel.
type ScopeRef struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

// Global indicates a panel-wide scope.
func (s ScopeRef) Global() bool { return s == ScopeRef{} }

// Valid reports whether the scope is global or has a complete kind and identifier.
func (s ScopeRef) Valid() bool {
	return s.Global() || (validID(s.Kind) && len(s.ID) <= 4096 && utf8.ValidString(s.ID) && strings.TrimSpace(s.ID) != "")
}

// Role groups reusable permission keys.
type Role struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Permissions []string `json:"permissions"`
}

// Assignment grants a role to an active panel participant in one scope.
type Assignment struct {
	Principal panel.Principal `json:"principal"`
	RoleID    string          `json:"roleId"`
	Scope     ScopeRef        `json:"scope"`
}

// Snapshot describes one complete committed version of the access catalog.
// Generation must increase on each authoritative change within an installation.
type Snapshot struct {
	Generation  uint64            `json:"generation,string"`
	Members     []panel.Principal `json:"members"`
	Superusers  []panel.Principal `json:"superusers,omitempty"`
	Roles       []Role            `json:"roles"`
	Assignments []Assignment      `json:"assignments"`
}

// Source supplies authoritative, transactionally consistent snapshots.
// The returned data is owned by the caller after Load returns.
type Source interface {
	Load(ctx context.Context) (Snapshot, error)
}

// Manager supplies atomic catalog mutations. Apply must check the actor against
// the current catalog, check ExpectedGeneration and preserve a global access
// manager in the same commit. It returns only a durably committed generation.
type Manager interface {
	Source
	Apply(ctx context.Context, actor panel.Principal, change Change) (uint64, error)
}

// Change replaces or removes the named entity at an expected, committed generation.
type Change struct {
	ExpectedGeneration uint64          `json:"expectedGeneration,string"`
	Operation          string          `json:"operation"`
	Principal          panel.Principal `json:"principal"`
	Role               Role            `json:"role"`
	Assignment         Assignment      `json:"assignment"`
	// RemoveDormantPermissions explicitly drops unregistered keys already stored on this role.
	// Panel.ChangeAccess consumes it for PutRole, then passes the complete role to the manager.
	RemoveDormantPermissions []string `json:"removeDormantPermissions,omitempty"`
}

var (
	idPattern         = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`)
	roleIDPattern     = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
	permissionPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._:-]*$`)
)

func validID(key string) bool { return len(key) <= 128 && idPattern.MatchString(key) }

func validRoleID(id string) bool { return len(id) <= 128 && roleIDPattern.MatchString(id) }

// ValidPermission reports whether a permission is a valid capability key.
func ValidPermission(key string) bool { return len(key) <= 128 && permissionPattern.MatchString(key) }

// Validate checks the fields consumed by the selected mutation.
func (change Change) Validate() error {
	if len(change.RemoveDormantPermissions) != 0 && change.Operation != PutRole {
		return ErrInvalid
	}
	switch change.Operation {
	case AddMember, RemoveMember:
		if change.Principal.Valid() {
			return nil
		}
	case CreateRole, PutRole:
		return change.validateRole()
	case DeleteRole:
		if validRoleID(change.Role.ID) {
			return nil
		}
	case AssignRole, RevokeRole:
		if validAssignment(change.Assignment) {
			return nil
		}
	}
	return ErrInvalid
}

func (change Change) validateRole() error {
	keys, err := roleKeys(change.Role)
	if err != nil {
		return err
	}
	for _, key := range change.RemoveDormantPermissions {
		if _, duplicate := keys[key]; !ValidPermission(key) || duplicate {
			return fmt.Errorf("%w: duplicate or invalid inactive permission removal", ErrInvalid)
		}
		keys[key] = struct{}{}
	}
	return nil
}

func roleKeys(role Role) (map[string]struct{}, error) {
	if !validRoleID(role.ID) || len(role.Name) > 255 || !utf8.ValidString(role.Name) || strings.ContainsRune(role.Name, 0) ||
		strings.TrimSpace(role.Name) == "" {
		return nil, fmt.Errorf("%w: role", ErrInvalid)
	}
	keys := make(map[string]struct{}, len(role.Permissions))
	for _, key := range role.Permissions {
		if _, duplicate := keys[key]; !ValidPermission(key) || duplicate {
			return nil, fmt.Errorf("%w: role permission", ErrInvalid)
		}
		keys[key] = struct{}{}
	}
	return keys, nil
}

func validAssignment(assignment Assignment) bool {
	return assignment.Principal.Valid() && validRoleID(assignment.RoleID) && assignment.Scope.Valid()
}
