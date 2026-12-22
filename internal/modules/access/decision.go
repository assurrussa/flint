package access

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

type Decision struct {
	owner                 *State
	principal             Principal
	view                  SnapshotView
	admission             Observation
	admissionUsedSnapshot bool
	policies              *Policies
	delegated             map[string]Policy
	socket                *SocketAccess
	limitPermission       func(string) bool
	mutationDenied        bool
	proposal              bool
}

func (d Decision) AllowsMutation() bool { return !d.mutationDenied }

func (d Decision) Grants(ctx context.Context, key string) ([]ScopeRef, error) {
	grants, _, err := d.ObservedGrants(ctx, key)
	return grants, err
}

// ObservedGrants retains the deadline of the scopes used for a read. A
// subsequent decision cannot extend the original authorization retroactively.
func (d Decision) ObservedGrants(ctx context.Context, key string) ([]ScopeRef, Observation, error) {
	if d.limitPermission != nil && !d.limitPermission(key) {
		return nil, d.view.observation, nil
	}
	if policy := d.businessPolicy(key); policy != nil {
		return d.customGrant(ctx, policy, Request{Permission: key, Intent: QueryGrants})
	}
	grants, err := d.legacyGrants(ctx, key)
	observation := combineAccessObservation(d.admission, d.view.observation)
	if d.delegated[key] != nil {
		observation.ObservedAt = time.Time{}
	}
	return grants, observation, err
}

func (d Decision) legacyGrants(ctx context.Context, key string) ([]ScopeRef, error) {
	policy := d.delegated[key]
	if err := d.view.use(); err != nil {
		return nil, err
	}
	if policy == nil {
		return d.view.grants(key), nil
	}
	if !d.view.index.Member(d.principal) {
		return nil, resource.ErrForbidden
	}
	grants, err := policy(ctx, d.principal)
	if isPolicyDenial(err) {
		grants, err = nil, nil
	}
	if err == nil {
		for _, scope := range grants {
			if !scope.Valid() {
				return nil, errors.Join(ErrAccessUnavailable, ErrAccessInvalid)
			}
		}
	}
	if !d.view.fresh() {
		return nil, ErrAccessUnavailable
	}
	if err != nil {
		return nil, errors.Join(ErrAccessUnavailable, err)
	}
	return slices.Clone(grants), nil
}

func isPolicyDenial(err error) bool { return accesscheck.IsPolicyDenial(err) }

func (d Decision) Check(ctx context.Context, key string, scopes ...ScopeRef) error {
	_, err := d.checkObserved(ctx, key, scopes)
	return err
}

func (d Decision) checkObserved(ctx context.Context, key string, scopes []ScopeRef) (Observation, error) {
	if d.limitPermission != nil && !d.limitPermission(key) {
		return d.view.observation, resource.ErrForbidden
	}
	if policy := d.businessPolicy(key); policy != nil {
		grants, observation, err := d.customGrant(ctx, policy, Request{Permission: key, Scopes: scopes})
		if err != nil {
			return observation, err
		}
		return observation, matchAccessScope(grants, scopes)
	}
	observation := combineAccessObservation(d.admission, d.view.observation)
	if d.delegated[key] == nil {
		allowed, err := d.view.Allows(key, scopes...)
		if err != nil {
			return observation, err
		}
		if allowed {
			return observation, nil
		}
		return observation, resource.ErrForbidden
	}
	grants, err := d.legacyGrants(ctx, key)
	observation.ObservedAt = time.Time{} // Legacy delegated policies supply no freshness proof.
	if err != nil {
		return observation, err
	}
	return observation, matchAccessScope(grants, scopes)
}

func matchAccessScope(grants, scopes []ScopeRef) error {
	for _, grant := range grants {
		if grant.Global() || slices.Contains(scopes, grant) {
			return nil
		}
	}
	return resource.ErrForbidden
}

// CheckAccess checks a host operation under the same admission and scope rules as Flint.
func (p *Service) CheckAccess(ctx context.Context, permission string, scopes ...ScopeRef) error {
	_, err := p.EvaluateAccess(ctx, Request{Permission: permission, Scopes: scopes})
	return err
}

// CheckPermission checks a registered RBAC permission against the current
// request's bound RCU access decision without reloading access storage.
// It honors RolePreview narrowing, Policies and Delegated host wrappers.
func CheckPermission(ctx context.Context, permission string, scopes ...ScopeRef) error {
	decision, ok := accesscheck.From(ctx).(Decision)
	if !ok {
		return ErrAccessUnavailable
	}
	if !decision.view.registered[permission] {
		return panel.ErrOperationUnavailable
	}
	return decision.Check(ctx, permission, scopes...)
}

// EvaluateAccess checks a registered operation and returns its authorization
// freshness. The caller supplies the verified principal in the Laravel app
// context. Use Socket only for trusted socket metadata verified by an adapter.
func (p *Service) EvaluateAccess(ctx context.Context, request Request) (Observation, error) {
	if !accesscheck.AllowsMutation(ctx) {
		decision, err := p.BoundAccess(ctx)
		if err != nil || request.Socket != nil {
			return Observation{}, resource.ErrForbidden
		}
		if !decision.view.registered[request.Permission] {
			return decision.view.observation, panel.ErrOperationUnavailable
		}
		return decision.checkObserved(ctx, request.Permission, request.Scopes)
	}
	ctx, observation, err := p.OperationContext(ctx, request.Socket)
	if err != nil {
		return observation, err
	}
	if p.State == nil || !p.State.permissions[request.Permission] || (request.Socket != nil && request.Permission == Manage) {
		return observation, panel.ErrOperationUnavailable
	}
	if decision, ok := accesscheck.From(ctx).(Decision); ok {
		return decision.checkObserved(ctx, request.Permission, request.Scopes)
	}
	return observation, panel.ErrOperationUnavailable
}

// CanManageAccess checks cached eligibility for displaying the access navigation.
func (p *Service) CanManageAccess(ctx context.Context) error {
	if decision, err := p.BoundAccess(ctx); err == nil {
		return decision.Check(ctx, Manage)
	}
	return p.CheckAccess(ctx, Manage)
}

// Superseded checks for a known revocation window without reloading access
// storage or changing a request's original decision.
func (p *Service) Superseded(ctx context.Context) bool {
	if p.Config == nil {
		return false
	}
	d, err := p.BoundAccess(ctx)
	runtime := p.Runtime()
	return err != nil || runtime == nil || runtime.cache.Superseded(d.Generation())
}

// BoundAccess reuses the request's verified decision and RCU generation.
func (p *Service) BoundAccess(ctx context.Context) (Decision, error) {
	decision, ok := accesscheck.From(ctx).(Decision)
	if !ok || decision.owner != p.State || !p.IsVerifiedAccess(ctx, decision.principal) {
		return Decision{}, resource.ErrForbidden
	}
	return decision, nil
}

func (p *Service) IsVerifiedAccess(ctx context.Context, principal Principal) bool {
	actual, err := panelweb.VerifiedPrincipal(ctx)
	return err == nil && actual == principal && p.registered(ctx)
}

func (d Decision) Principal() Principal                    { return d.principal }
func (d Decision) Admission() Observation                  { return d.admission }
func (d Decision) Generation() uint64                      { return d.view.observation.Generation }
func (d Decision) AllowsSnapshot(key string) (bool, error) { return d.view.Allows(key) }
func (d Decision) Superuser() (bool, error)                { return d.view.Superuser() }
func (d Decision) IsMember() bool                          { return d.view.fresh() && d.view.index.Member(d.principal) }

func (d Decision) IsSuperuser() bool { return d.view.fresh() && d.view.index.Superuser(d.principal) }

func (d Decision) ProfileRoles() []rbac.RoleAssignment {
	if !d.view.fresh() {
		return nil
	}
	return d.view.index.ProfileRoles(d.principal)
}
func (d Decision) Roles() []rbac.RoleRef               { return d.view.index.Roles() }
func (d Decision) Role(id string) (rbac.RoleRef, bool) { return d.view.index.Role(id) }
func (d Decision) RoleAllowsStatic(id, key string) bool {
	return d.view.index.RoleAllows(id, key) && d.delegated[key] == nil && d.businessPolicy(key) == nil
}

// Narrow intersects a static permission ceiling with every existing restriction.
func (d Decision) Narrow(allow func(string) bool) Decision {
	previous := d.limitPermission
	d.mutationDenied = true
	d.limitPermission = func(key string) bool { return allow != nil && allow(key) && (previous == nil || previous(key)) }
	return d
}
