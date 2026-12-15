package flint

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/redis"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/internal/rbaccache"
	"github.com/assurrussa/flint/internal/rbacredis"
	"github.com/assurrussa/flint/internal/rbacsql"
	"github.com/assurrussa/flint/resource"
)

type (
	// ScopeRef identifies an application scope. Its zero value is panel-wide.
	ScopeRef = rbac.ScopeRef
	// AccessRole groups permission keys, including stored inactive grants.
	AccessRole = rbac.Role
	// AccessAssignment gives a participant a role in a scope.
	AccessAssignment = rbac.Assignment
	// AccessSnapshot is a complete, consistent generation from an access source.
	AccessSnapshot = rbac.Snapshot
	// AccessChange describes one change at an expected generation.
	AccessChange = rbac.Change
	// AccessSource returns consistent generations for one panel installation.
	AccessSource = rbac.Source
	// AccessManager applies authoritative changes atomically, including the last-manager check.
	AccessManager = rbac.Manager
	// AccessBus broadcasts committed generations to every subscribing process.
	AccessBus = rbaccache.Bus
	// AccessStatus reports the local authorization runtime to host operations code.
	AccessStatus = rbaccache.Status
)

const (
	// AccessManage grants global administration of the access catalogue.
	AccessManage = rbac.AccessManage
	// AppearanceUpdate grants edits to project-wide appearance.
	AppearanceUpdate = accesscheck.AppearanceUpdate
	// AccessAddMember adds a participant to the panel.
	AccessAddMember = rbac.AddMember
	// AccessRemoveMember removes panel membership.
	AccessRemoveMember = rbac.RemoveMember
	// AccessCreateRole creates a role only when its ID does not already exist.
	AccessCreateRole = rbac.CreateRole
	// AccessPutRole creates or edits a role, preserving inactive grants unless explicitly removed.
	AccessPutRole = rbac.PutRole
	// AccessDeleteRole deletes a role.
	AccessDeleteRole = rbac.DeleteRole
	// AccessAssignRole grants a role to a participant.
	AccessAssignRole = rbac.AssignRole
	// AccessRevokeRole removes a role assignment.
	AccessRevokeRole = rbac.RevokeRole
)

var (
	// ErrAccessUnavailable means an access decision could not be made.
	ErrAccessUnavailable = rbac.ErrUnavailable
	// ErrAccessDenied means the participant lacks the requested access.
	ErrAccessDenied = rbac.ErrDenied
	// ErrAccessReadOnly means the authoritative source does not support writes.
	ErrAccessReadOnly = rbac.ErrReadOnly
	// ErrAccessConflict means the catalogue changed since it was read.
	ErrAccessConflict = rbac.ErrConflict
	// ErrAccessRoleExists means a create-only operation found the same role ID.
	ErrAccessRoleExists = rbac.ErrRoleExists
	// ErrAccessInvalid means the change is invalid.
	ErrAccessInvalid = rbac.ErrInvalid
	// ErrAccessLastManager means a change would remove the final manager.
	ErrAccessLastManager = rbac.ErrLastManager
	// ErrAccessLastSuperuser means a change would remove the final active superuser.
	ErrAccessLastSuperuser = rbac.ErrLastSuperuser
)

// AccessPolicy returns the host's authoritative scopes for a delegated key.
// An empty result denies the permission. A zero ScopeRef grants the whole panel.
type AccessPolicy func(ctx context.Context, principal Principal) ([]ScopeRef, error)

// AccessConfig configures Flint RBAC, optional headless mode and the local
// administrator directory. Pass it to [Access].
type AccessConfig struct {
	// Headless installs RBAC storage, runtime and permission checks without the
	// Access management UI pages. Cannot be combined with Administrators.
	Headless bool
	// Administrators adds the local administrator directory to the Access UI.
	// Requires IndependentAuth and the built-in Access database store.
	Administrators bool
	// VerifyBootstrapTarget verifies that an operator-supplied identity names a
	// current account the host already admits to the panel, independently of this grant.
	// A custom admission policy must be reflected in this check. Return an
	// error to deny the grant. Required for host identities and custom admission;
	// default independent Flint accounts are checked by the access store.
	VerifyBootstrapTarget func(context.Context, Principal) error
	// Source defaults to Flint's database store.
	Source AccessSource
	// Permissions declares additional permission keys for host operations.
	Permissions []string
	// Delegated binds registered business keys to host policies.
	Delegated map[string]AccessPolicy
	// Policies optionally replaces admission and business decisions.
	Policies *AccessPolicies
	// RefreshInterval defaults to 30 seconds. A zero MaxAge retains the last successful snapshot.
	RefreshInterval time.Duration
	MaxAge          time.Duration
	// Bus is an optional host broadcast adapter. RedisConnection instead uses a named Laravel connection.
	Bus             AccessBus
	RedisConnection string
	// InstallationID namespaces a Redis channel. Set the same ID on replicas and distinct IDs
	// for installations sharing a Redis server. By default it uses environment and table prefix.
	InstallationID string
}

// ResourcePermission returns the stable key for a registered resource operation.
func ResourcePermission(key string, operation resource.Operation) string {
	return accesscheck.ResourcePermission(key, string(operation))
}

type accessRuntime struct {
	source   AccessSource
	cache    *rbaccache.Cache
	lifetime <-chan struct{}
}

func (p *Panel) newAccessSource(ctx context.Context, ops *panelOperations) AccessSource {
	if p.config.access.Source != nil {
		return p.config.access.Source
	}
	if p.config.independentAuth {
		return rbacsql.NewWithIndependentOwners(ops.prefix, db.From(ctx))
	}
	return rbacsql.New(ops.prefix, db.From(ctx))
}

func (p *Panel) accessBus(ctx context.Context, prefix string) (AccessBus, error) {
	cfg := p.config.access
	if cfg.RedisConnection == "" {
		return cfg.Bus, nil
	}
	client, err := redis.Manager(ctx).Client(cfg.RedisConnection)
	if err != nil {
		return nil, err
	}
	id := cfg.InstallationID
	if id == "" {
		id = string(config.From(ctx).App.Env) + ":" + prefix
	}
	return rbacredis.New(client, id)
}

func (p *Panel) startAccess(ctx context.Context, ops *panelOperations) (*accessRuntime, error) {
	cfg := p.config.access
	bus, err := p.accessBus(ctx, ops.prefix)
	if err != nil {
		return nil, err
	}
	source := p.newAccessSource(ctx, ops)
	cache, err := rbaccache.Start(ctx, source, rbaccache.Options{
		RefreshInterval: cfg.RefreshInterval, MaxAge: cfg.MaxAge, Bus: bus,
	})
	if err != nil {
		return nil, err
	}
	return &accessRuntime{source: source, cache: cache, lifetime: ctx.Done()}, nil
}

// StartAccess starts the local snapshot and subscription using the application's
// context. Pass a context canceled at shutdown and call StopAccess before app.Close.
func (p *Panel) StartAccess(ctx context.Context) error {
	ops := p.operations.Load()
	if ops == nil || ops.app != config.From(ctx) {
		return ErrPanelNotRegistered
	}
	if p.config.access == nil {
		return ErrOperationUnavailable
	}
	if db.InTransaction(ctx) {
		return ErrAccessInvalid
	}
	p.accessMu.Lock()
	defer p.accessMu.Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if running := ops.access.Load(); running != nil {
		select {
		case <-running.lifetime:
			running.cache.Close()
			if ctx.Err() != nil {
				return ctx.Err()
			}
		default:
			return nil
		}
	}
	runtime, err := p.startAccess(ctx, ops)
	if err != nil {
		return err
	}
	ops.access.Store(runtime)
	return nil
}

// StopAccess cancels and joins Flint's background work.
func (p *Panel) StopAccess() {
	p.accessMu.Lock()
	defer p.accessMu.Unlock()
	if ops := p.operations.Load(); ops != nil {
		if runtime := ops.access.Swap(nil); runtime != nil {
			runtime.cache.Close()
		}
	}
}

// AccessReady reports whether this registered panel can authorize ordinary operations.
// A panel with RBAC disabled requires no access snapshot.
func (p *Panel) AccessReady() bool {
	ops := p.operations.Load()
	if ops == nil {
		return false
	}
	if p.config.access == nil {
		return true
	}
	_, err := p.accessIndex()
	return err == nil
}

// WaitAccessReady waits for a usable access snapshot after StartAccess.
// Temporary load failures are retried by the background runtime. Waiting ends
// at cancellation or shutdown, and works without a worker when RBAC is disabled.
func (p *Panel) WaitAccessReady(ctx context.Context) error {
	ops := p.operations.Load()
	if ops == nil {
		return ErrPanelNotRegistered
	}
	if p.config.access == nil {
		return nil
	}
	if runtime := ops.access.Load(); runtime != nil {
		return runtime.cache.WaitReady(ctx)
	}
	return ErrAccessUnavailable
}

// AccessStatus gives the host diagnostics independently of RBAC admission.
func (p *Panel) AccessStatus() AccessStatus {
	if runtime := p.accessRuntime(); runtime != nil {
		return runtime.cache.Status()
	}
	return AccessStatus{}
}

// WatchAccess observes coalesced local publications. On each signal, read
// the current membership for the host's connections. Cancel ctx to unsubscribe.
func (p *Panel) WatchAccess(ctx context.Context) <-chan struct{} {
	if runtime := p.accessRuntime(); runtime != nil {
		return runtime.cache.Watch(ctx)
	}
	stopped := make(chan struct{})
	close(stopped)
	return stopped
}

// AccessMembership reads the current local membership for a verified identity.
// Intended for transports that own open connections. Session validity is checked by the host.
func (p *Panel) AccessMembership(principal Principal) (bool, error) {
	index, err := p.accessIndex()
	if err != nil {
		return false, err
	}
	return index.Member(principal), nil
}

// NotifyAccessChange schedules a local reload and publishes a committed generation.
// Call it after a change committed outside Flint's management API.
func (p *Panel) NotifyAccessChange(ctx context.Context, generation uint64) error {
	if !accesscheck.AllowsMutation(ctx) {
		return resource.ErrForbidden
	}
	if runtime := p.accessRuntime(); runtime != nil {
		return runtime.cache.PublishChange(ctx, generation)
	}
	return ErrAccessUnavailable
}

func (p *Panel) accessRuntime() *accessRuntime {
	if ops := p.operations.Load(); ops != nil {
		return ops.access.Load()
	}
	return nil
}

func (runtime *accessRuntime) initialized() bool {
	if runtime == nil {
		return false
	}
	select {
	case <-runtime.lifetime:
		return false
	default:
		return runtime.cache.Initialized()
	}
}

func (p *Panel) accessIndex() (*rbac.Index, error) {
	if runtime := p.accessRuntime(); runtime != nil {
		return runtime.cache.Current()
	}
	return nil, ErrAccessUnavailable
}

func (p *Panel) bindAccess(ctx context.Context, principal Principal) (context.Context, error) {
	if p.config.access == nil {
		return ctx, nil
	}
	decision, err := p.accessFor(ctx, principal, nil)
	if err != nil {
		return ctx, err
	}
	return accesscheck.Bind(ctx, decision), nil
}

func (p *Panel) accessFor(ctx context.Context, principal Principal, socket *SocketAccess) (accessDecision, error) {
	cfg := p.config.access
	decision := accessDecision{
		panel: p, principal: principal, view: p.snapshotView(principal), socket: socket,
		policies: cfg.Policies, delegated: cfg.Delegated,
	}
	decision.admission = decision.view.observation
	if !p.allowsAutonomousColdStart() && !p.accessRuntime().initialized() {
		return decision, ErrAccessUnavailable
	}
	admission, err := p.authorizeAdmission(ctx, decision.view, socket)
	decision.admission = admission.observation
	decision.admissionUsedSnapshot = admission.usedSnapshot
	return decision, err
}

type accessDecision struct {
	panel                 *Panel
	principal             Principal
	view                  SnapshotView
	admission             AccessObservation
	admissionUsedSnapshot bool
	policies              *AccessPolicies
	delegated             map[string]AccessPolicy
	socket                *SocketAccess
	limitPermission       func(string) bool
	mutationDenied        bool
}

func (d accessDecision) AllowsMutation() bool { return !d.mutationDenied }

func (d accessDecision) Grants(ctx context.Context, key string) ([]ScopeRef, error) {
	if d.limitPermission != nil && !d.limitPermission(key) {
		return nil, nil
	}
	if policy := d.businessPolicy(key); policy != nil {
		grants, _, err := d.customGrant(ctx, policy, AccessRequest{Permission: key, Intent: AccessQueryGrants})
		return grants, err
	}
	return d.legacyGrants(ctx, key)
}

func (d accessDecision) legacyGrants(ctx context.Context, key string) ([]ScopeRef, error) {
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

func isPolicyDenial(err error) bool {
	return !errors.Is(err, ErrAccessUnavailable) &&
		(errors.Is(err, resource.ErrForbidden) || errors.Is(err, ErrAccessDenied))
}

func (d accessDecision) Check(ctx context.Context, key string, scopes ...ScopeRef) error {
	_, err := d.checkObserved(ctx, key, scopes)
	return err
}

func (d accessDecision) checkObserved(ctx context.Context, key string, scopes []ScopeRef) (AccessObservation, error) {
	if d.limitPermission != nil && !d.limitPermission(key) {
		return d.view.observation, resource.ErrForbidden
	}
	if policy := d.businessPolicy(key); policy != nil {
		grants, observation, err := d.customGrant(ctx, policy, AccessRequest{Permission: key, Scopes: scopes})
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
func (p *Panel) CheckAccess(ctx context.Context, permission string, scopes ...ScopeRef) error {
	_, err := p.EvaluateAccess(ctx, AccessRequest{Permission: permission, Scopes: scopes})
	return err
}

// CheckPermission checks a registered RBAC permission against the current
// request's bound RCU access decision without reloading access storage.
// It honors RolePreview narrowing, AccessPolicies and Delegated host wrappers.
func CheckPermission(ctx context.Context, permission string, scopes ...ScopeRef) error {
	decision, ok := accesscheck.From(ctx).(accessDecision)
	if !ok {
		return ErrAccessUnavailable
	}
	if !decision.view.registered[permission] {
		return ErrOperationUnavailable
	}
	return decision.Check(ctx, permission, scopes...)
}

// EvaluateAccess checks a registered operation and returns its authorization
// freshness. The caller supplies the verified principal in the Laravel app
// context. Use Socket only for trusted socket metadata verified by an adapter.
func (p *Panel) EvaluateAccess(ctx context.Context, request AccessRequest) (AccessObservation, error) {
	if !accesscheck.AllowsMutation(ctx) {
		decision, err := p.boundAccess(ctx)
		if err != nil || request.Socket != nil {
			return AccessObservation{}, resource.ErrForbidden
		}
		if !decision.view.registered[request.Permission] {
			return decision.view.observation, ErrOperationUnavailable
		}
		return decision.checkObserved(ctx, request.Permission, request.Scopes)
	}
	ctx, ops, observation, err := p.operationContextFor(ctx, request.Socket)
	if err != nil {
		return observation, err
	}
	if !ops.permissions[request.Permission] || (request.Socket != nil && request.Permission == AccessManage) {
		return observation, ErrOperationUnavailable
	}
	if decision, ok := accesscheck.From(ctx).(accessDecision); ok {
		return decision.checkObserved(ctx, request.Permission, request.Scopes)
	}
	return observation, ErrOperationUnavailable
}

// CanManageAccess checks cached eligibility for displaying the access navigation.
func (p *Panel) CanManageAccess(ctx context.Context) error {
	if decision, err := p.boundAccess(ctx); err == nil {
		return decision.Check(ctx, AccessManage)
	}
	return p.CheckAccess(ctx, AccessManage)
}

// boundAccess reuses the request's verified decision and RCU generation.
func (p *Panel) boundAccess(ctx context.Context) (accessDecision, error) {
	decision, ok := accesscheck.From(ctx).(accessDecision)
	if !ok || decision.panel != p || !p.isVerifiedAccess(ctx, decision.principal) {
		return accessDecision{}, resource.ErrForbidden
	}
	return decision, nil
}

func (p *Panel) isVerifiedAccess(ctx context.Context, principal Principal) bool {
	actual, err := verifiedPrincipal(ctx)
	ops := p.operations.Load()
	return err == nil && actual == principal && ops != nil && ops.app == config.From(ctx)
}

// AccessPermissions returns all the permission keys registered for this panel.
func (p *Panel) AccessPermissions() []string {
	if ops := p.operations.Load(); ops != nil {
		return slices.Sorted(maps.Keys(ops.permissions))
	}
	return nil
}

func (p *Panel) accessAssignablePermissions() []string {
	return slices.DeleteFunc(p.AccessPermissions(), func(key string) bool {
		return p.config.access.Delegated[key] != nil
	})
}

// AccessWritable reports whether the configured authoritative source accepts changes.
func (p *Panel) AccessWritable() bool {
	if p.config.access == nil {
		return false
	}
	_, writable := p.config.access.Source.(AccessManager)
	return p.config.access.Source == nil || writable
}

type verifiedWebAccess struct{}

type accessIdentity struct {
	panel     *Panel
	principal Principal
}

func (p *Panel) managementContext(ctx context.Context) (context.Context, Principal, *accessRuntime, error) {
	ops := p.operations.Load()
	if ops == nil {
		return nil, Principal{}, nil, ErrPanelNotRegistered
	}
	if p.config.access == nil {
		return nil, Principal{}, nil, ErrOperationUnavailable
	}
	principal, err := verifiedPrincipal(ctx)
	if err != nil {
		return nil, Principal{}, nil, err
	}
	if ops.app != config.From(ctx) {
		return nil, Principal{}, nil, ErrPanelNotRegistered
	}
	ctx = panelstore.WithPrefix(ctx, ops.prefix)
	if identity, _ := ctx.Value(verifiedWebAccess{}).(accessIdentity); identity != (accessIdentity{p, principal}) {
		if err := p.directHostPolicy(ctx, principal); err != nil {
			return nil, Principal{}, nil, err
		}
		if p.hasCustomAdmission() {
			if _, err := p.authorizeAdmission(ctx, p.snapshotView(principal), nil); err != nil {
				return nil, Principal{}, nil, err
			}
		}
	}
	if db.InTransaction(ctx) {
		return nil, Principal{}, nil, ErrAccessInvalid
	}
	runtime := ops.access.Load()
	if !runtime.initialized() {
		return nil, Principal{}, nil, ErrAccessUnavailable
	}
	return ctx, principal, runtime, nil
}

// ReadAccess reads the authoritative catalogue and checks the manager in the same generation.
func (p *Panel) ReadAccess(ctx context.Context) (AccessSnapshot, error) {
	if !accesscheck.AllowsMutation(ctx) {
		decision, err := p.boundAccess(ctx)
		if err != nil {
			return AccessSnapshot{}, err
		}
		if err := decision.Check(ctx, AccessManage); err != nil {
			return AccessSnapshot{}, err
		}
		return decision.view.index.Catalogue(), nil
	}
	if identity, ok := ctx.Value(verifiedWebAccess{}).(accessIdentity); ok && identity.panel == p &&
		p.isVerifiedAccess(ctx, identity.principal) {
		if snapshot, ok := ctx.Value(authorizedAccessRead{}).(AccessSnapshot); ok {
			return snapshot, nil
		}
	}
	snapshot, _, err := p.readAccess(ctx)
	return snapshot, err
}

type authorizedAccessRead struct{}

func (p *Panel) readAccess(ctx context.Context) (AccessSnapshot, *rbac.Index, error) {
	ctx, principal, runtime, err := p.managementContext(ctx)
	if err != nil {
		return AccessSnapshot{}, nil, err
	}
	return loadManagedAccess(ctx, principal, runtime.source)
}

func loadManagedAccess(ctx context.Context, principal Principal, source AccessSource) (AccessSnapshot, *rbac.Index, error) {
	snapshot, err := source.Load(ctx)
	if err != nil {
		return AccessSnapshot{}, nil, errors.Join(ErrAccessUnavailable, err)
	}
	index, err := rbac.NewIndex(snapshot)
	if err != nil {
		return AccessSnapshot{}, nil, errors.Join(ErrAccessUnavailable, err)
	}
	if !index.Allows(principal, AccessManage) {
		return AccessSnapshot{}, nil, ErrAccessDenied
	}
	return snapshot, index, nil
}

// ChangeAccess applies a change with a fresh authoritative check and publishes
// its committed generation. Publish failure is recorded by the runtime.
func (p *Panel) ChangeAccess(ctx context.Context, change AccessChange) (uint64, error) {
	if !accesscheck.AllowsMutation(ctx) {
		return 0, resource.ErrForbidden
	}
	ctx, principal, runtime, err := p.managementContext(ctx)
	if err != nil {
		return 0, err
	}
	manager, writable := runtime.source.(AccessManager)
	if !writable {
		return 0, ErrAccessReadOnly
	}
	if err := change.Validate(); err != nil {
		return 0, err
	}
	change, err = p.prepareAccessRoleChange(ctx, principal, manager, change)
	if err != nil {
		return 0, err
	}
	generation, err := manager.Apply(ctx, principal, change)
	if err != nil {
		return 0, accessMutationError(err)
	}
	_ = runtime.cache.PublishChange(context.WithoutCancel(ctx), generation)
	return generation, nil
}

func accessMutationError(err error) error {
	switch {
	case errors.Is(err, ErrAccessDenied), errors.Is(err, resource.ErrForbidden), errors.Is(err, ErrUnauthenticated),
		errors.Is(err, ErrAccessConflict), errors.Is(err, ErrAccessInvalid), errors.Is(err, ErrAccessLastManager),
		errors.Is(err, ErrAccessLastSuperuser), errors.Is(err, ErrAccessRoleExists),
		errors.Is(err, ErrAccessReadOnly), errors.Is(err, ErrAccessUnavailable), errors.Is(err, context.Canceled):
		return err
	default:
		return errors.Join(ErrAccessUnavailable, err)
	}
}

func validateWithoutAccess(ops *panelOperations, registry *registry) error {
	if registry.modules[accessModuleID] {
		return errors.New("flint: Access module requires AccessConfig")
	}
	for _, route := range registry.routes {
		if route.Permission != "" {
			return fmt.Errorf("flint: permission %q requires AccessConfig", route.Permission)
		}
	}
	for _, widget := range registry.widgets {
		if widget.Permission != "" {
			return fmt.Errorf("flint: widget permission %q requires AccessConfig", widget.Permission)
		}
	}
	for _, slots := range registry.slots {
		for _, slot := range slots {
			if slot.Permission != "" {
				return fmt.Errorf("flint: slot permission %q requires AccessConfig", slot.Permission)
			}
		}
	}
	for _, compiled := range ops.resources {
		if actions, ok := compiled.(laravelmodel.ActionExecutable); ok {
			if keys := actions.ActionPermissions(); len(keys) != 0 {
				return fmt.Errorf("flint: action permission %q requires AccessConfig", keys[0])
			}
		}
	}
	return nil
}

func (p *Panel) compileAccess(ops *panelOperations, registry *registry) error {
	cfg := p.config.access
	if !p.config.independentAuth && (registry.pages[accessAdministratorsPage] == accessModuleID ||
		registry.pages[accessAdministratorGridPage] == accessModuleID) {
		return errors.New("flint: the administrators directory requires independent authentication")
	}
	if cfg == nil && ops.auditLog {
		return errors.New("flint: AuditLog requires Access")
	}
	if cfg == nil {
		return validateWithoutAccess(ops, registry)
	}
	if cfg.RefreshInterval < 0 || cfg.MaxAge < 0 || (cfg.Bus != nil && cfg.RedisConnection != "") {
		return errors.New("flint: invalid access refresh or bus configuration")
	}
	keys := collectAccessPermissions(ops, registry, cfg)
	for key := range keys {
		if !rbac.ValidPermission(key) {
			return fmt.Errorf("flint: invalid permission %q", key)
		}
	}
	for key, policy := range cfg.Delegated {
		if key == AccessManage || !keys[key] || policy == nil {
			return fmt.Errorf("flint: cannot delegate permission %q", key)
		}
	}
	if err := cfg.validatePolicies(keys); err != nil {
		return err
	}
	ops.permissions = keys
	ops.ownerPermissions = cfg.superuserPermissions(keys)
	return nil
}

func collectAccessPermissions(ops *panelOperations, registry *registry, cfg *AccessConfig) map[string]bool {
	keys := map[string]bool{AccessManage: true}
	if ops.mcp != nil && ops.mcp.remote != nil {
		keys[MCPUse], keys[MCPRemote] = true, true
	}
	if ops.auditLog {
		keys[AuditView] = true
	}
	if ops.appearance != nil {
		keys[AppearanceUpdate] = true
	}
	for key, compiled := range ops.resources {
		registerResourcePermissions(keys, key, compiled)
	}
	for _, route := range registry.routes {
		if route.Permission != "" {
			keys[route.Permission] = true
		}
	}
	for _, widget := range registry.widgets {
		if widget.Permission != "" {
			keys[widget.Permission] = true
		}
	}
	for _, slots := range registry.slots {
		for _, slot := range slots {
			if slot.Permission != "" {
				keys[slot.Permission] = true
			}
		}
	}
	for _, key := range registry.permissions {
		keys[key] = true
	}
	for _, key := range cfg.Permissions {
		keys[key] = true
	}
	return keys
}

func registerResourcePermissions(keys map[string]bool, key string, compiled laravelmodel.Compiled) {
	if imp, ok := compiled.(laravelmodel.Importable); ok && len(imp.ImportFormats()) != 0 {
		keys[ResourcePermission(key, resource.Import)] = true
	}
	if exp, ok := compiled.(laravelmodel.Exportable); ok && len(exp.ExportFormats()) != 0 {
		keys[ResourcePermission(key, resource.Export)] = true
	}
	if actions, ok := compiled.(laravelmodel.ActionExecutable); ok {
		for _, permission := range actions.ActionPermissions() {
			keys[permission] = true
		}
	}
	for _, op := range resourceOperations(compiled.Definition()) {
		keys[ResourcePermission(key, op)] = true
	}
}

func resourceOperations(definition resource.Descriptor) []resource.Operation {
	operations := []resource.Operation{resource.List, resource.Create, resource.Update, resource.Delete}
	if definition.SoftDelete {
		operations = append(operations, resource.Restore)
	}
	return operations
}

func (cfg *AccessConfig) superuserPermissions(keys map[string]bool) map[string]bool {
	permissions := map[string]bool{AccessManage: true}
	d := accessDecision{policies: cfg.Policies, delegated: cfg.Delegated}
	for key := range keys {
		if d.businessPolicy(key) == nil && cfg.Delegated[key] == nil {
			permissions[key] = true
		}
	}
	return permissions
}
