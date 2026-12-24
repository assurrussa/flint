package flint

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/modules/access"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const (
	accessModuleID              = access.ID
	accessAdministratorsID      = access.AdministratorsID
	accessAdministratorsPath    = access.AdministratorsPath
	accessAdministratorGridPage = access.AdministratorGridPage
)

type (
	accessState = access.State
	// ScopeRef identifies an application scope. Its zero value is panel-wide.
	ScopeRef = access.ScopeRef
	// AccessRole groups permission keys, including stored inactive grants.
	AccessRole = access.Role
	// AccessAssignment gives a participant a role in a scope.
	AccessAssignment = access.Assignment
	// AccessSnapshot is a complete, consistent generation from an access source.
	AccessSnapshot = access.Snapshot
	// AccessChange describes one change at an expected generation.
	AccessChange = access.Change
	// AccessSource returns consistent generations for one panel installation.
	AccessSource = access.Source
	// AccessManager applies authoritative changes atomically, including the last-manager check.
	AccessManager = access.Manager
	// AccessBus broadcasts committed generations to every subscribing process.
	AccessBus = access.Bus
	// AccessStatus reports the local authorization runtime to host operations code.
	AccessStatus = access.Status
	// AccessConfig configures Flint RBAC, optional headless mode and the local
	// administrator directory. Pass it to [Access].
	AccessConfig = access.Config
	// AccessPolicies opts in to independent panel admission and business policies.
	AccessPolicies = access.Policies
	// BusinessAccessPolicy provides the final grant for one operation.
	BusinessAccessPolicy = access.BusinessPolicy
	// AdmissionRequest identifies the authenticated participant seeking panel access.
	AdmissionRequest = access.AdmissionRequest
	// AdmissionDecision grants panel admission. A policy used for reusable socket
	// leases must set ObservedAt to the beginning of its authoritative observation.
	AdmissionDecision = access.AdmissionDecision
	// AccessMode identifies the kind of an explicit business grant.
	AccessMode = access.Mode
	// AccessDecision provides the grant and its optional freshness metadata. A
	// policy used for reusable socket leases must set ObservedAt to the beginning
	// of its authoritative observation. ValidUntil optionally shortens the lease.
	AccessDecision = access.PolicyDecision
	// AccessIntent distinguishes an operation from a request for query grants.
	AccessIntent = access.Intent
	// AccessRequest describes the operation and any verified target scopes. Flint
	// obtains Principal from ctx and supplies Intent itself when calling a policy.
	AccessRequest = access.Request
	// SocketAccessAction distinguishes subscription admission from event delivery.
	SocketAccessAction = access.SocketAccessAction
	// SocketAccess carries trusted metadata from a socket adapter.
	SocketAccess = access.SocketAccess
	// AccessObservation is the freshness of the sources used for an authorization.
	// A zero ObservedAt is insufficient evidence to grant a reusable socket lease.
	AccessObservation = access.Observation
	// SnapshotView lets a policy read one immutable generation of Flint's usual
	// grants. Keep the view within the policy call. An unavailable or expired
	// snapshot cannot supply grants. Reads never switch to a different generation.
	SnapshotView = access.SnapshotView
	// AccessInvalidation describes a published generation and the participants
	// conservatively known to have changed. An empty slice means every participant.
	AccessInvalidation = access.Invalidation
	// AdministratorTrashed is dispatched after the built-in administrator directory
	// commits moving an account to the trash. IDs refer to local Flint accounts.
	AdministratorTrashed = access.AdministratorTrashed
	// AdministratorRestored is dispatched after the built-in administrator directory
	// commits restoring an account. IDs refer to local Flint accounts.
	AdministratorRestored = access.AdministratorRestored
	accessDecision        = access.Decision
	accessRuntime         = access.Runtime
)

const (
	// AccessManage grants global administration of the access catalogue.
	AccessManage = access.Manage
	// AppearanceUpdate grants edits to project-wide appearance.
	AppearanceUpdate = access.AppearanceUpdate
	// AccessAddMember adds a participant to the panel.
	AccessAddMember = access.AddMember
	// AccessRemoveMember removes panel membership.
	AccessRemoveMember = access.RemoveMember
	// AccessCreateRole creates a role only when its ID does not already exist.
	AccessCreateRole = access.CreateRole
	// AccessPutRole creates or edits a role, preserving inactive grants unless explicitly removed.
	AccessPutRole = access.PutRole
	// AccessDeleteRole deletes a role.
	AccessDeleteRole = access.DeleteRole
	// AccessAssignRole grants a role to a participant.
	AccessAssignRole = access.AssignRole
	// AccessRevokeRole removes a role assignment.
	AccessRevokeRole = access.RevokeRole
	// AccessDeny is the default, including a zero-value AccessDecision.
	AccessDeny = access.Deny
	// AccessAll permits the entire panel for the requested key.
	AccessAll = access.All
	// AccessScopes permits just the named scopes. An empty set grants nothing.
	AccessScopes = access.Scopes
	// AccessCheck checks an operation against its supplied scopes.
	AccessCheck = access.Check
	// AccessQueryGrants asks for all scopes that may be used in a SQL predicate.
	AccessQueryGrants = access.QueryGrants
	// SocketSubscribe covers admission and renewal of a protected subscription.
	SocketSubscribe = access.SocketSubscribe
	// SocketDeliver evaluates a particular event for an authorized subscription.
	SocketDeliver = access.SocketDeliver
)

var (
	// ErrAccessUnavailable means an access decision could not be made.
	ErrAccessUnavailable = access.ErrAccessUnavailable
	// ErrAccessDenied means the participant lacks the requested access.
	ErrAccessDenied = access.ErrAccessDenied
	// ErrAccessReadOnly means the authoritative source does not support writes.
	ErrAccessReadOnly = access.ErrAccessReadOnly
	// ErrAccessConflict means the catalogue changed since it was read.
	ErrAccessConflict = access.ErrAccessConflict
	// ErrAccessRoleExists means a create-only operation found the same role ID.
	ErrAccessRoleExists = access.ErrAccessRoleExists
	// ErrAccessInvalid means the change is invalid.
	ErrAccessInvalid = access.ErrAccessInvalid
	// ErrAccessLastManager means a change would remove the final manager.
	ErrAccessLastManager = access.ErrAccessLastManager
	// ErrAccessLastSuperuser means a change would remove the final active superuser.
	ErrAccessLastSuperuser = access.ErrAccessLastSuperuser
)

type accessIdentity struct {
	panel     *Panel
	principal Principal
}

func (p *Panel) accessService() *access.Service {
	svc := &access.Service{
		Config: p.config.access, Independent: p.config.independentAuth, Invitations: p.config.adminInvitations,
		LegacyAdmission: p.config.Authorize != nil, HostPolicy: p.directHostPolicy,
		OperationContext: func(ctx context.Context, socket *SocketAccess) (context.Context, AccessObservation, error) {
			ctx, _, observation, err := p.operationContextFor(ctx, socket)
			return ctx, observation, err
		},
	}
	if ops := p.operations.Load(); ops != nil {
		svc.State, svc.App, svc.Prefix = &ops.access, ops.app, ops.prefix
	}
	return svc
}

func withAccessPanel(r *web.Request, p *Panel) *web.Request {
	return access.WithOperations(r, p.accessService())
}

func accessInput(ops *panelOperations, reg *registry) access.CompileInput {
	in := access.CompileInput{
		Installed: reg.Modules[accessModuleID], Appearance: ops.appearance != nil, Resources: ops.resources,
		Pages: reg.Pages, Permissions: reg.Permissions,
	}
	for _, route := range reg.Routes {
		if route.Permission != "" {
			in.Routes = append(in.Routes, route.Permission)
		}
		in.Routes = append(in.Routes, panelweb.AdditionalPermissions(route.Route)...)
	}
	for _, widget := range reg.Widgets {
		if widget.Permission != "" {
			in.Widgets = append(in.Widgets, widget.Permission)
		}
	}
	for _, slots := range reg.Slots {
		for _, slot := range slots {
			if slot.Permission != "" {
				in.Slots = append(in.Slots, slot.Permission)
			}
		}
	}
	return in
}

func validateWithoutAccess(ops *panelOperations, reg *registry) error {
	return access.ValidateWithoutAccess(accessInput(ops, reg))
}

type accessFeature struct {
	cfg AccessConfig
	err error
}

// Access installs RBAC runtime, authorization checks and, unless Headless is set,
// the access management UI. Set Administrators to include the local administrator
// directory (requires IndependentAuth and the built-in Access store).
func Access(cfg ...AccessConfig) Module {
	module, settings, err := access.Module(cfg...)
	panelweb.SetModuleFeature(&module, accessFeature{cfg: settings, err: err})
	panelweb.SetCompileHooks(&module, compileAccessBefore, compileAccessAfter)
	return module
}

func compileAccessBefore(raw any) error {
	ctx, ok := raw.(*compileContext)
	if !ok {
		return errors.New("flint: invalid access compile context")
	}
	ctx.modules[ctx.index] = access.WithAdministratorGrid(ctx.module, ctx.bundle.Pages)
	return nil
}

func compileAccessAfter(raw any) error {
	ctx, ok := raw.(*compileContext)
	if !ok {
		return errors.New("flint: invalid access compile context")
	}
	in := accessInput(ctx.operations, ctx.registry)
	in.Independent = ctx.panel.config.independentAuth
	p, ops := ctx.panel, ctx.operations
	ops.access.Current = func() bool { return p.operations.Load() == ops }
	return ops.access.Compile(p.config.access, in)
}

// ResourcePermission returns the stable key for a registered resource operation.
func ResourcePermission(key string, operation resource.Operation) string {
	return access.ResourcePermission(key, operation)
}

// CheckPermission checks a registered RBAC permission against the current
// request's bound RCU access decision without reloading access storage.
// It honors RolePreview narrowing and configured AccessPolicies.
func CheckPermission(ctx context.Context, permission string, scopes ...ScopeRef) error {
	return access.CheckPermission(ctx, permission, scopes...)
}

// Can reports whether the current request has a registered permission.
// Use it to decide which controls to show. Authorize the request itself
// on the route or in the application even when the control is hidden.
func Can(ctx context.Context, permission string, scopes ...ScopeRef) bool {
	return CheckPermission(ctx, permission, scopes...) == nil
}

// AccessService exposes RBAC runtime lifecycle, authorization checks and catalogue management for a panel.
type AccessService struct {
	panel *Panel
}

// Access returns the RBAC runtime and authorization operations for this panel.
func (p *Panel) Access() AccessService { return AccessService{panel: p} }

func (p *Panel) accessBus(ctx context.Context, prefix string) (AccessBus, error) {
	return p.accessService().AccessBus(ctx, prefix)
}

// Start starts the local snapshot and subscription using the application's
// context. Pass a context canceled at shutdown and call Stop before app.Close.
func (s AccessService) Start(ctx context.Context) error {
	return s.panel.accessService().StartAccess(ctx)
}

// Stop cancels and joins Flint's background work.
func (s AccessService) Stop() { s.panel.accessService().StopAccess() }

// Ready reports whether this registered panel can authorize ordinary operations.
// A panel with RBAC disabled requires no access snapshot.
func (s AccessService) Ready() bool { return s.panel.accessService().AccessReady() }

// WaitReady waits for a usable access snapshot after Start.
// Temporary load failures are retried by the background runtime. Waiting ends
// at cancellation or shutdown, and works without a worker when RBAC is disabled.
func (s AccessService) WaitReady(ctx context.Context) error {
	return s.panel.accessService().WaitAccessReady(ctx)
}

// Status gives the host diagnostics independently of RBAC admission.
func (s AccessService) Status() AccessStatus { return s.panel.accessService().AccessStatus() }

// Watch observes coalesced local publications. On each signal, read
// the current membership for the host's connections. Cancel ctx to unsubscribe.
func (s AccessService) Watch(ctx context.Context) <-chan struct{} {
	return s.panel.accessService().WatchAccess(ctx)
}

// Membership reads the current local membership for a verified identity.
// Intended for transports that own open connections. Session validity is checked by the host.
func (s AccessService) Membership(principal Principal) (bool, error) {
	return s.panel.accessService().AccessMembership(principal)
}

// NotifyChange schedules a local reload and publishes a committed generation.
// Call it after a change committed outside Flint's management API.
func (s AccessService) NotifyChange(ctx context.Context, generation uint64) error {
	return s.panel.accessService().NotifyAccessChange(ctx, generation)
}

func (p *Panel) accessRuntime() *accessRuntime { return p.accessService().Runtime() }
func (p *Panel) bindAccess(ctx context.Context, principal Principal) (context.Context, error) {
	return p.accessService().BindAccess(ctx, principal)
}

func (p *Panel) accessFor(ctx context.Context, principal Principal, socket *SocketAccess) (accessDecision, error) {
	return p.accessService().AccessFor(ctx, principal, socket)
}

// Check checks a host operation under the same admission and scope rules as Flint.
func (s AccessService) Check(ctx context.Context, permission string, scopes ...ScopeRef) error {
	return s.panel.accessService().CheckAccess(ctx, permission, scopes...)
}

// Evaluate checks a registered operation and returns its authorization
// freshness. The caller supplies the verified principal in the Laravel app
// context. Use Socket only for trusted socket metadata verified by an adapter.
func (s AccessService) Evaluate(ctx context.Context, request AccessRequest) (AccessObservation, error) {
	return s.panel.accessService().EvaluateAccess(ctx, request)
}

// CanManage checks cached eligibility for displaying the access navigation.
func (s AccessService) CanManage(ctx context.Context) error {
	return s.panel.accessService().CanManageAccess(ctx)
}

func (p *Panel) boundAccess(ctx context.Context) (accessDecision, error) {
	return p.accessService().BoundAccess(ctx)
}

func (p *Panel) isVerifiedAccess(ctx context.Context, principal Principal) bool {
	return p.accessService().IsVerifiedAccess(ctx, principal)
}

// Permissions returns all the permission keys registered for this panel.
func (s AccessService) Permissions() []string { return s.panel.accessService().AccessPermissions() }

// Writable reports whether the configured authoritative source accepts changes.
func (s AccessService) Writable() bool { return s.panel.accessService().AccessWritable() }

// Read reads the authoritative catalogue and checks the manager in the same generation.
func (s AccessService) Read(ctx context.Context) (AccessSnapshot, error) {
	return s.panel.accessService().ReadAccess(ctx)
}

// Change applies a change with a fresh authoritative check and publishes
// its committed generation. Publish failure is recorded by the runtime.
func (s AccessService) Change(ctx context.Context, change AccessChange) (uint64, error) {
	return s.panel.accessService().ChangeAccess(ctx, change)
}

// CreateRole inserts a new role at expectedGeneration. It rejects existing IDs
// and requires a verified manager.
func (s AccessService) CreateRole(ctx context.Context, expectedGeneration uint64, role AccessRole) (uint64, error) {
	return s.panel.accessService().CreateRole(ctx, expectedGeneration, role)
}

// AssignRole grants a role to an existing participant at expectedGeneration.
// It retains the assignment's scope and the checks performed by Change.
func (s AccessService) AssignRole(
	ctx context.Context, expectedGeneration uint64, assignment AccessAssignment,
) (uint64, error) {
	return s.panel.accessService().AssignRole(ctx, expectedGeneration, assignment)
}

// WatchChanges observes locally published generations. The first,
// missed, or ambiguous change reconciles the whole installation. Cancel ctx to stop.
func (s AccessService) WatchChanges(ctx context.Context) <-chan AccessInvalidation {
	return s.panel.accessService().WatchAccessChanges(ctx)
}

// ValidateRevocationDelay checks the maximum window between successful
// RCU observations, plus the reserve required by a transport to renew a lease.
func (s AccessService) ValidateRevocationDelay(delay, reserve time.Duration) error {
	return s.panel.accessService().ValidateAccessRevocationDelay(delay, reserve)
}

func (p *Panel) hasCustomAdmission() bool { return p.accessService().HasCustomAdmission() }
func (p *Panel) allowsAutonomousColdStart() bool {
	return p.accessService().AllowsAutonomousColdStart()
}

func (p *Panel) operationDecision(ctx context.Context, actor Principal) (accessDecision, error) {
	return p.accessService().OperationDecision(ctx, actor)
}
