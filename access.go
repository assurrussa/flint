package flint

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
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
	accessState           = access.State
	ScopeRef              = access.ScopeRef
	AccessRole            = access.Role
	AccessAssignment      = access.Assignment
	AccessSnapshot        = access.Snapshot
	AccessChange          = access.Change
	AccessSource          = access.Source
	AccessManager         = access.Manager
	AccessBus             = access.Bus
	AccessStatus          = access.Status
	AccessPolicy          = access.Policy
	AccessConfig          = access.Config
	AccessPolicies        = access.Policies
	BusinessAccessPolicy  = access.BusinessPolicy
	AdmissionRequest      = access.AdmissionRequest
	AdmissionDecision     = access.AdmissionDecision
	AccessMode            = access.Mode
	AccessDecision        = access.PolicyDecision
	AccessIntent          = access.Intent
	AccessRequest         = access.Request
	SocketAccessAction    = access.SocketAccessAction
	SocketAccess          = access.SocketAccess
	AccessObservation     = access.Observation
	SnapshotView          = access.SnapshotView
	AccessInvalidation    = access.Invalidation
	AdministratorTrashed  = access.AdministratorTrashed
	AdministratorRestored = access.AdministratorRestored
	accessDecision        = access.Decision
	accessRuntime         = access.Runtime
)

const (
	AccessManage       = access.Manage
	AppearanceUpdate   = access.AppearanceUpdate
	AccessAddMember    = access.AddMember
	AccessRemoveMember = access.RemoveMember
	AccessCreateRole   = access.CreateRole
	AccessPutRole      = access.PutRole
	AccessDeleteRole   = access.DeleteRole
	AccessAssignRole   = access.AssignRole
	AccessRevokeRole   = access.RevokeRole
	AccessDeny         = access.Deny
	AccessAll          = access.All
	AccessScopes       = access.Scopes
	AccessCheck        = access.Check
	AccessQueryGrants  = access.QueryGrants
	SocketSubscribe    = access.SocketSubscribe
	SocketDeliver      = access.SocketDeliver
)

var (
	ErrAccessUnavailable   = access.ErrAccessUnavailable
	ErrAccessDenied        = access.ErrAccessDenied
	ErrAccessReadOnly      = access.ErrAccessReadOnly
	ErrAccessConflict      = access.ErrAccessConflict
	ErrAccessRoleExists    = access.ErrAccessRoleExists
	ErrAccessInvalid       = access.ErrAccessInvalid
	ErrAccessLastManager   = access.ErrAccessLastManager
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
	return ctx.operations.access.Compile(ctx.panel.config.access, in)
}

func isPolicyDenial(err error) bool { return accesscheck.IsPolicyDenial(err) }

func ResourcePermission(key string, operation resource.Operation) string {
	return access.ResourcePermission(key, operation)
}

func CheckPermission(ctx context.Context, permission string, scopes ...ScopeRef) error {
	return access.CheckPermission(ctx, permission, scopes...)
}

func (p *Panel) accessBus(ctx context.Context, prefix string) (AccessBus, error) {
	return p.accessService().AccessBus(ctx, prefix)
}
func (p *Panel) StartAccess(ctx context.Context) error { return p.accessService().StartAccess(ctx) }
func (p *Panel) StopAccess()                           { p.accessService().StopAccess() }
func (p *Panel) AccessReady() bool                     { return p.accessService().AccessReady() }
func (p *Panel) WaitAccessReady(ctx context.Context) error {
	return p.accessService().WaitAccessReady(ctx)
}
func (p *Panel) AccessStatus() AccessStatus { return p.accessService().AccessStatus() }
func (p *Panel) WatchAccess(ctx context.Context) <-chan struct{} {
	return p.accessService().WatchAccess(ctx)
}

func (p *Panel) AccessMembership(principal Principal) (bool, error) {
	return p.accessService().AccessMembership(principal)
}

func (p *Panel) NotifyAccessChange(ctx context.Context, generation uint64) error {
	return p.accessService().NotifyAccessChange(ctx, generation)
}
func (p *Panel) accessRuntime() *accessRuntime { return p.accessService().Runtime() }
func (p *Panel) bindAccess(ctx context.Context, principal Principal) (context.Context, error) {
	return p.accessService().BindAccess(ctx, principal)
}

func (p *Panel) accessFor(ctx context.Context, principal Principal, socket *SocketAccess) (accessDecision, error) {
	return p.accessService().AccessFor(ctx, principal, socket)
}

func (p *Panel) CheckAccess(ctx context.Context, permission string, scopes ...ScopeRef) error {
	return p.accessService().CheckAccess(ctx, permission, scopes...)
}

func (p *Panel) EvaluateAccess(ctx context.Context, request AccessRequest) (AccessObservation, error) {
	return p.accessService().EvaluateAccess(ctx, request)
}

func (p *Panel) CanManageAccess(ctx context.Context) error {
	return p.accessService().CanManageAccess(ctx)
}

func (p *Panel) boundAccess(ctx context.Context) (accessDecision, error) {
	return p.accessService().BoundAccess(ctx)
}

func (p *Panel) isVerifiedAccess(ctx context.Context, principal Principal) bool {
	return p.accessService().IsVerifiedAccess(ctx, principal)
}
func (p *Panel) AccessPermissions() []string { return p.accessService().AccessPermissions() }
func (p *Panel) AccessWritable() bool        { return p.accessService().AccessWritable() }
func (p *Panel) ReadAccess(ctx context.Context) (AccessSnapshot, error) {
	return p.accessService().ReadAccess(ctx)
}

func (p *Panel) ChangeAccess(ctx context.Context, change AccessChange) (uint64, error) {
	return p.accessService().ChangeAccess(ctx, change)
}

func (p *Panel) CreateRole(ctx context.Context, expectedGeneration uint64, role AccessRole) (uint64, error) {
	return p.accessService().CreateRole(ctx, expectedGeneration, role)
}

func (p *Panel) AssignRole(ctx context.Context, expectedGeneration uint64, assignment AccessAssignment) (uint64, error) {
	return p.accessService().AssignRole(ctx, expectedGeneration, assignment)
}

func (p *Panel) WatchAccessChanges(ctx context.Context) <-chan AccessInvalidation {
	return p.accessService().WatchAccessChanges(ctx)
}

func (p *Panel) ValidateAccessRevocationDelay(delay, reserve time.Duration) error {
	return p.accessService().ValidateAccessRevocationDelay(delay, reserve)
}
func (p *Panel) hasCustomAdmission() bool { return p.accessService().HasCustomAdmission() }
func (p *Panel) allowsAutonomousColdStart() bool {
	return p.accessService().AllowsAutonomousColdStart()
}

func (p *Panel) operationDecision(ctx context.Context, actor Principal) (accessDecision, error) {
	return p.accessService().OperationDecision(ctx, actor)
}
