package rbac

import (
	"cmp"
	"fmt"
	"maps"
	"slices"

	"github.com/assurrussa/flint/internal/panel"
)

type grant struct {
	roleID string
	scope  ScopeRef
}

// Index owns an immutable view of one validated generation.
type Index struct {
	generation uint64
	members    map[panel.Principal][]grant
	superusers map[panel.Principal]struct{}
	roles      map[string]map[string]struct{}
	roleNames  map[string]string
}

// NewIndex validates and indexes a complete snapshot before publication.
func NewIndex(snapshot Snapshot) (*Index, error) {
	index := &Index{
		generation: snapshot.Generation,
		members:    make(map[panel.Principal][]grant, len(snapshot.Members)),
		superusers: make(map[panel.Principal]struct{}, len(snapshot.Superusers)),
		roles:      make(map[string]map[string]struct{}, len(snapshot.Roles)),
		roleNames:  make(map[string]string, len(snapshot.Roles)),
	}
	for _, member := range snapshot.Members {
		if index.Member(member) || !member.Valid() {
			return nil, fmt.Errorf("%w: member", ErrInvalid)
		}
		index.members[member] = nil
	}
	for _, role := range snapshot.Roles {
		if err := index.addRole(role); err != nil {
			return nil, err
		}
	}
	for _, principal := range snapshot.Superusers {
		if !index.Member(principal) || index.Superuser(principal) {
			return nil, fmt.Errorf("%w: superuser must be a distinct active member", ErrInvalid)
		}
		index.superusers[principal] = struct{}{}
	}
	if err := index.addAssignments(snapshot.Assignments); err != nil {
		return nil, err
	}
	return index, nil
}

func (index *Index) addRole(role Role) error {
	if _, exists := index.roles[role.ID]; exists {
		return fmt.Errorf("%w: duplicate role", ErrInvalid)
	}
	keys, err := roleKeys(role)
	if err != nil {
		return err
	}
	index.roles[role.ID] = keys
	index.roleNames[role.ID] = role.Name
	return nil
}

func (index *Index) addAssignments(assignments []Assignment) error {
	seen := make(map[Assignment]struct{}, len(assignments))
	for _, assignment := range assignments {
		_, roleExists := index.roles[assignment.RoleID]
		_, duplicate := seen[assignment]
		if !validAssignment(assignment) || !roleExists || duplicate || !index.Member(assignment.Principal) {
			return fmt.Errorf("%w: role assignment", ErrInvalid)
		}
		seen[assignment] = struct{}{}
		index.members[assignment.Principal] = append(index.members[assignment.Principal], grant{
			roleID: assignment.RoleID, scope: assignment.Scope,
		})
	}
	return nil
}

// Generation returns the committed version of the indexed catalog.
func (index *Index) Generation() uint64 { return index.generation }

// ChangedPrincipals returns addresses for a consecutive change in membership or
// assignments. An empty result requests reconciliation of the whole installation.
func (index *Index) ChangedPrincipals(previous *Index) []panel.Principal {
	if previous == nil || index.generation <= previous.generation || index.generation-previous.generation != 1 ||
		!maps.EqualFunc(index.roles, previous.roles, maps.Equal[map[string]struct{}]) {
		return nil
	}
	var changed []panel.Principal
	for principal, grants := range index.members {
		if old, exists := previous.members[principal]; !exists || !slices.Equal(grants, old) ||
			index.Superuser(principal) != previous.Superuser(principal) {
			changed = append(changed, principal)
		}
	}
	for principal := range previous.members {
		if !index.Member(principal) {
			changed = append(changed, principal)
		}
	}
	slices.SortFunc(changed, func(a, b panel.Principal) int {
		return cmp.Or(cmp.Compare(a.Namespace, b.Namespace), cmp.Compare(a.Subject, b.Subject))
	})
	return changed
}

// Superuser reports the system role separately from ordinary role assignments.
func (index *Index) Superuser(principal panel.Principal) bool {
	_, allowed := index.superusers[principal]
	return allowed
}

// Member reports whether the principal has active panel membership.
func (index *Index) Member(principal panel.Principal) bool {
	_, active := index.members[principal]
	return active
}

// Allows reports whether any assignment covers the operation's target. Pass
// each trusted ancestor alongside the target. An empty list requires a global grant.
func (index *Index) Allows(principal panel.Principal, key string, scopes ...ScopeRef) bool {
	if key == AccessManage && index.Superuser(principal) {
		return true
	}
	for _, grant := range index.members[principal] {
		if _, allowed := index.roles[grant.roleID][key]; allowed && (grant.scope.Global() || slices.Contains(scopes, grant.scope)) {
			return true
		}
	}
	return false
}

// Grants returns the distinct assigned scopes for a permission. A single
// zero-value scope represents a global grant.
func (index *Index) Grants(principal panel.Principal, key string) []ScopeRef {
	if key == AccessManage && index.Superuser(principal) {
		return []ScopeRef{{}}
	}
	var scopes []ScopeRef
	var seen map[ScopeRef]struct{}
	for _, grant := range index.members[principal] {
		if _, allowed := index.roles[grant.roleID][key]; !allowed {
			continue
		}
		if grant.scope.Global() {
			return []ScopeRef{{}}
		}
		if _, duplicate := seen[grant.scope]; duplicate {
			continue
		}
		if seen == nil {
			seen = make(map[ScopeRef]struct{})
		}
		seen[grant.scope] = struct{}{}
		scopes = append(scopes, grant.scope)
	}
	return scopes
}

// HasManager reports whether any active member has global catalog management rights.
func (index *Index) HasManager() bool {
	for principal := range index.members {
		if index.Allows(principal, AccessManage) {
			return true
		}
	}
	return false
}

type RoleAssignment struct {
	Name  string
	Scope ScopeRef
}

// ProfileRoles returns the principal's role names and assignment scopes.
func (index *Index) ProfileRoles(principal panel.Principal) []RoleAssignment {
	grants := index.members[principal]
	roles := make([]RoleAssignment, 0, len(grants))
	for _, grant := range grants {
		roles = append(roles, RoleAssignment{Name: index.roleNames[grant.roleID], Scope: grant.scope})
	}
	slices.SortFunc(roles, func(a, b RoleAssignment) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Scope.Kind, b.Scope.Kind), cmp.Compare(a.Scope.ID, b.Scope.ID))
	})
	return roles
}

// RoleRef is a role identity without the permission map owned by the index.
type RoleRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Role looks up a role without exposing its mutable backing map.
func (index *Index) Role(id string) (RoleRef, bool) {
	name, ok := index.roleNames[id]
	return RoleRef{ID: id, Name: name}, ok
}

// Roles lists roles from this generation in stable order.
func (index *Index) Roles() []RoleRef {
	roles := make([]RoleRef, 0, len(index.roleNames))
	for _, id := range slices.Sorted(maps.Keys(index.roleNames)) {
		roles = append(roles, RoleRef{ID: id, Name: index.roleNames[id]})
	}
	return roles
}

// RoleAllows reports a declared role grant, independently of user assignments.
func (index *Index) RoleAllows(id, key string) bool {
	_, allowed := index.roles[id][key]
	return allowed
}

// Catalogue projects a detached copy of the published index for a catalogue
// screen. Ordinary permission checks never reconstruct the catalogue.
func (index *Index) Catalogue() Snapshot {
	out := Snapshot{Generation: index.generation}
	for _, role := range index.Roles() {
		out.Roles = append(out.Roles, Role{ID: role.ID, Name: role.Name, Permissions: slices.Sorted(maps.Keys(index.roles[role.ID]))})
	}
	for principal := range index.members {
		out.Members = append(out.Members, principal)
	}
	slices.SortFunc(out.Members, func(a, b panel.Principal) int {
		return cmp.Or(cmp.Compare(a.Namespace, b.Namespace), cmp.Compare(a.Subject, b.Subject))
	})
	for _, principal := range out.Members {
		if index.Superuser(principal) {
			out.Superusers = append(out.Superusers, principal)
		}
		for _, grant := range index.members[principal] {
			out.Assignments = append(out.Assignments, Assignment{Principal: principal, RoleID: grant.roleID, Scope: grant.scope})
		}
	}
	return out
}
