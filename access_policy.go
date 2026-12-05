package flint

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync/atomic"
	"time"

	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

// AccessPolicies opts in to independent panel admission and business policies.
type AccessPolicies struct {
	// Admission replaces panel membership for ordinary operations. Without it,
	// membership and any configured legacy host admission both apply.
	Admission func(context.Context, AdmissionRequest, SnapshotView) (AdmissionDecision, error)
	// ByPermission is tried before Default. A legacy Delegated entry and a
	// ByPermission entry cannot own the same permission.
	ByPermission map[string]BusinessAccessPolicy
	// Default is used for business permissions with no specific policy.
	Default BusinessAccessPolicy
	// AllowColdStart permits autonomous admission and business policies before
	// the first snapshot. Operations relying on a snapshot still wait for it.
	AllowColdStart bool
}

// BusinessAccessPolicy provides the final grant for one operation.
type BusinessAccessPolicy func(context.Context, AccessRequest, SnapshotView) (AccessDecision, error)

// AdmissionRequest identifies the authenticated participant seeking panel access.
type AdmissionRequest struct {
	Principal Principal
	Socket    *SocketAccess
}

// AdmissionDecision grants panel admission. A policy used for reusable socket
// leases must set ObservedAt to the beginning of its authoritative observation.
type AdmissionDecision struct {
	Allowed    bool
	ObservedAt time.Time
	ValidUntil time.Time
}

// AccessMode identifies the kind of an explicit business grant.
type AccessMode uint8

const (
	// AccessDeny is the default, including a zero-value AccessDecision.
	AccessDeny AccessMode = iota
	// AccessAll permits the entire panel for the requested key.
	AccessAll
	// AccessScopes permits just the named scopes. An empty set grants nothing.
	AccessScopes
)

// AccessDecision provides the grant and its optional freshness metadata. A
// policy used for reusable socket leases must set ObservedAt to the beginning
// of its authoritative observation. ValidUntil optionally shortens the lease.
type AccessDecision struct {
	Mode       AccessMode
	Scopes     []ScopeRef
	ObservedAt time.Time
	ValidUntil time.Time
}

// AccessIntent distinguishes an operation from a request for query grants.
type AccessIntent uint8

const (
	// AccessCheck checks an operation against its supplied scopes.
	AccessCheck AccessIntent = iota
	// AccessQueryGrants asks for all scopes that may be used in a SQL predicate.
	AccessQueryGrants
)

// AccessRequest describes the operation and any verified target scopes. Flint
// obtains Principal from ctx and supplies Intent itself when calling a policy.
type AccessRequest struct {
	Principal  Principal
	Permission string
	Intent     AccessIntent
	Scopes     []ScopeRef
	Socket     *SocketAccess

	snapshot SnapshotView
}

// Superuser reads the system role from the policy's current Flint snapshot.
// Calling it opts the decision into the snapshot availability and freshness rules.
func (r AccessRequest) Superuser() (bool, error) { return r.snapshot.Superuser() }

// SocketAccessAction distinguishes subscription admission from event delivery.
type SocketAccessAction uint8

const (
	// SocketSubscribe covers admission and renewal of a protected subscription.
	SocketSubscribe SocketAccessAction = iota
	// SocketDeliver evaluates a particular event for an authorized subscription.
	SocketDeliver
)

// SocketAccess carries trusted metadata from a socket adapter.
type SocketAccess struct {
	Action     SocketAccessAction
	AppID      string
	SocketID   string
	Channel    string
	SessionRef string
	EventName  string
	EventData  string
}

// AccessObservation is the freshness of the sources used for an authorization.
// A zero ObservedAt is insufficient evidence to grant a reusable socket lease.
type AccessObservation struct {
	Generation uint64
	ObservedAt time.Time
	ValidUntil time.Time
}

// SnapshotView lets a policy read one immutable generation of Flint's usual
// grants. Keep the view within the policy call. An unavailable or expired
// snapshot cannot supply grants. Reads never switch to a different generation.
type SnapshotView struct {
	index            *rbac.Index
	registered       map[string]bool
	ownerPermissions map[string]bool
	principal        Principal
	observation      AccessObservation
	available        bool
	used             *atomic.Bool
}

// Superuser reports the system role from the same generation as other grants.
func (v SnapshotView) Superuser() (bool, error) {
	if err := v.use(); err != nil {
		return false, err
	}
	return v.index.Superuser(v.principal), nil
}

// Member checks admission under Flint's ordinary snapshot policy.
func (v SnapshotView) Member() (bool, error) {
	if err := v.use(); err != nil {
		return false, err
	}
	return v.index.Member(v.principal), nil
}

// Allows checks a registered permission under Flint's ordinary snapshot policy.
func (v SnapshotView) Allows(permission string, scopes ...ScopeRef) (bool, error) {
	if err := v.use(); err != nil {
		return false, err
	}
	return v.registered[permission] && ((v.ownerPermissions[permission] && v.index.Superuser(v.principal)) ||
		v.index.Allows(v.principal, permission, scopes...)), nil
}

// Grants returns an explicit grant for a registered permission under Flint's ordinary snapshot policy.
func (v SnapshotView) Grants(permission string) (AccessDecision, error) {
	if err := v.use(); err != nil {
		return AccessDecision{}, err
	}
	scopes := v.grants(permission)
	result := AccessDecision{ObservedAt: v.observation.ObservedAt, ValidUntil: v.observation.ValidUntil}
	switch {
	case len(scopes) == 0:
		result.Mode = AccessDeny
	case slices.ContainsFunc(scopes, ScopeRef.Global):
		result.Mode = AccessAll
	default:
		result.Mode, result.Scopes = AccessScopes, scopes
	}
	return result, nil
}

func (v SnapshotView) grants(permission string) []ScopeRef {
	if !v.registered[permission] {
		return nil
	}
	if v.ownerPermissions[permission] && v.index.Superuser(v.principal) {
		return []ScopeRef{{}}
	}
	return v.index.Grants(v.principal, permission)
}

// Observation describes the available snapshot's source observation.
func (v SnapshotView) Observation() (AccessObservation, error) {
	if err := v.use(); err != nil {
		return AccessObservation{}, err
	}
	return v.observation, nil
}

func (v SnapshotView) fresh() bool {
	until := v.observation.ValidUntil
	return v.available && (until.IsZero() || time.Now().Before(until))
}

func (v SnapshotView) use() error {
	if !v.fresh() {
		return ErrAccessUnavailable
	}
	if v.used != nil {
		v.used.Store(true)
	}
	return nil
}

func (p *Panel) snapshotView(principal Principal) SnapshotView {
	view := SnapshotView{principal: principal}
	if ops := p.operations.Load(); ops != nil {
		view.registered, view.ownerPermissions = ops.permissions, ops.ownerPermissions
	}
	if runtime := p.accessRuntime(); runtime != nil {
		index, observedAt, validUntil, err := runtime.cache.CurrentObserved()
		if index != nil {
			view.observation = AccessObservation{Generation: index.Generation(), ObservedAt: observedAt, ValidUntil: validUntil}
		}
		view.index, view.available = index, err == nil
	}
	return view
}

func earlierTime(left, right time.Time) time.Time {
	if left.IsZero() || (!right.IsZero() && right.Before(left)) {
		return right
	}
	return left
}

// combine only preserves an observation when every contributing condition
// provided evidence. A consulted Flint view also caps a host decision's age.
func combineAccessObservation(a, b AccessObservation) AccessObservation {
	result := AccessObservation{Generation: max(a.Generation, b.Generation), ValidUntil: earlierTime(a.ValidUntil, b.ValidUntil)}
	if !a.ObservedAt.IsZero() && !b.ObservedAt.IsZero() {
		result.ObservedAt = earlierTime(a.ObservedAt, b.ObservedAt)
	}
	return result
}

func (v SnapshotView) hostObservation(observedAt, until time.Time, used bool) AccessObservation {
	if time.Now().Before(observedAt) {
		observedAt = time.Time{}
	}
	result := AccessObservation{Generation: v.observation.Generation, ObservedAt: observedAt, ValidUntil: until}
	if used {
		return combineAccessObservation(result, v.observation)
	}
	return result
}

type admissionEvidence struct {
	observation  AccessObservation
	usedSnapshot bool
}

func (p *Panel) authorizeAdmission(ctx context.Context, view SnapshotView, socket *SocketAccess) (admissionEvidence, error) {
	evidence := admissionEvidence{observation: view.observation}
	policies := p.config.Access.Policies
	if policies != nil && policies.Admission != nil {
		var used atomic.Bool
		view.used = &used
		result, err := policies.Admission(ctx, AdmissionRequest{Principal: view.principal, Socket: cloneSocketAccess(socket)}, view)
		evidence.usedSnapshot = used.Load()
		if evidence.usedSnapshot && !view.fresh() {
			return evidence, ErrAccessUnavailable
		}
		if err != nil {
			return evidence, err
		}
		if !result.Allowed {
			return evidence, resource.ErrForbidden
		}
		evidence.observation = view.hostObservation(result.ObservedAt, result.ValidUntil, evidence.usedSnapshot)
		return evidence, nil
	}
	member, err := view.Member()
	if err != nil {
		return evidence, err
	}
	if !member {
		return evidence, resource.ErrForbidden
	}
	evidence.usedSnapshot = true
	if socket != nil && p.config.AuthorizePrincipal != nil {
		evidence.observation.ObservedAt = time.Time{}
	}
	return evidence, nil
}

func (p *Panel) hasCustomAdmission() bool {
	cfg := p.config.Access
	return cfg != nil && cfg.Policies != nil && cfg.Policies.Admission != nil
}

func (p *Panel) allowsAutonomousColdStart() bool {
	return p.hasCustomAdmission() && p.config.Access.Policies.AllowColdStart
}

func cloneSocketAccess(socket *SocketAccess) *SocketAccess {
	if socket == nil {
		return nil
	}
	metadata := *socket
	return &metadata
}

func (d accessDecision) businessPolicy(key string) BusinessAccessPolicy {
	if d.policies == nil || key == AccessManage {
		return nil
	}
	if policy := d.policies.ByPermission[key]; policy != nil {
		return policy
	}
	if d.delegated[key] != nil {
		return nil
	}
	return d.policies.Default
}

func (d accessDecision) customGrant(
	ctx context.Context, policy BusinessAccessPolicy, request AccessRequest,
) ([]ScopeRef, AccessObservation, error) {
	var used atomic.Bool
	view := d.view
	if d.admissionUsedSnapshot && !view.fresh() {
		return nil, view.observation, ErrAccessUnavailable
	}
	view.used = &used
	request.Principal = d.principal
	request.Scopes = slices.Clone(request.Scopes)
	request.Socket = cloneSocketAccess(d.socket)
	request.snapshot = view
	result, err := policy(ctx, request, view)
	if isPolicyDenial(err) {
		result, err = AccessDecision{}, nil
	}
	var grant []ScopeRef
	if err == nil {
		grant, err = explicitScopes(result)
		if err != nil {
			return nil, AccessObservation{}, err
		}
	}
	usedSnapshot := used.Load()
	if (usedSnapshot || d.admissionUsedSnapshot) && !view.fresh() {
		return nil, view.observation, ErrAccessUnavailable
	}
	if err != nil {
		return nil, AccessObservation{Generation: view.observation.Generation}, errors.Join(ErrAccessUnavailable, err)
	}
	observation := combineAccessObservation(d.admission, view.hostObservation(result.ObservedAt, result.ValidUntil, usedSnapshot))
	return grant, observation, nil
}

func (cfg *AccessConfig) validatePolicies(keys map[string]bool) error {
	policies := cfg.Policies
	if policies == nil {
		return nil
	}
	if policies.AllowColdStart && (policies.Admission == nil || (policies.Default == nil && len(policies.ByPermission) == 0)) {
		return errors.New("flint: autonomous cold start requires explicit admission and business policies")
	}
	for key, policy := range policies.ByPermission {
		if key == AccessManage || !keys[key] || policy == nil || cfg.Delegated[key] != nil {
			return fmt.Errorf("flint: cannot override permission %q", key)
		}
	}
	return nil
}

func explicitScopes(decision AccessDecision) ([]ScopeRef, error) {
	switch decision.Mode {
	case AccessDeny:
		return nil, nil
	case AccessAll:
		if len(decision.Scopes) == 0 {
			return []ScopeRef{{}}, nil
		}
	case AccessScopes:
		if !slices.ContainsFunc(decision.Scopes, func(scope ScopeRef) bool { return scope.Global() || !scope.Valid() }) {
			return slices.Clone(decision.Scopes), nil
		}
	}
	return nil, fmt.Errorf("%w: %w: invalid explicit policy grant", ErrAccessUnavailable, ErrAccessInvalid)
}
