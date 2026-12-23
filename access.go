package flint

import (
	"context"
	"errors"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/access"
	accessmod "github.com/assurrussa/flint/internal/modules/access"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const (
	accessModuleID              = accessmod.ID
	accessAdministratorsID      = accessmod.AdministratorsID
	accessAdministratorsPath    = accessmod.AdministratorsPath
	accessAdministratorGridPage = accessmod.AdministratorGridPage
)

type (
	accessState    = accessmod.State
	accessDecision = accessmod.Decision
	accessRuntime  = accessmod.Runtime
	accessIdentity struct {
		panel     *Panel
		principal Principal
	}
)

func (p *Panel) accessService() *accessmod.Service {
	svc := &accessmod.Service{
		Config: p.config.access, Independent: p.config.independentAuth, Invitations: p.config.adminInvitations,
		LegacyAdmission: p.config.Authorize != nil, HostPolicy: p.directHostPolicy,
		OperationContext: func(ctx context.Context, socket *access.SocketAccess) (context.Context, access.Observation, error) {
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
	return accessmod.WithOperations(r, p.accessService())
}

func accessInput(ops *panelOperations, reg *registry) accessmod.CompileInput {
	in := accessmod.CompileInput{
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
	return accessmod.ValidateWithoutAccess(accessInput(ops, reg))
}

func compileAccessBefore(ctx *compileContext) error {
	if ctx == nil {
		return errors.New("flint: invalid access compile context")
	}
	ctx.modules[ctx.index] = accessmod.WithAdministratorGrid(ctx.module, ctx.bundle.Pages)
	return nil
}

func compileAccessAfter(ctx *compileContext) error {
	if ctx == nil {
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
	return accessmod.ResourcePermission(key, operation)
}

// CheckPermission checks a registered RBAC permission against the current
// request's bound RCU access decision without reloading access storage.
// It honors RolePreview narrowing and configured access.Policies.
func CheckPermission(ctx context.Context, permission string, scopes ...access.ScopeRef) error {
	return accessmod.CheckPermission(ctx, permission, scopes...)
}

// Can reports whether the current request has a registered permission.
// Use it to decide which controls to show. Authorize the request itself
// on the route or in the application even when the control is hidden.
func Can(ctx context.Context, permission string, scopes ...access.ScopeRef) bool {
	return CheckPermission(ctx, permission, scopes...) == nil
}

// Access returns the RBAC runtime and authorization operations for this panel.
func (p *Panel) Access() access.Service { return accessmod.NewFacadeService(p.accessService) }

func (p *Panel) accessBus(ctx context.Context, prefix string) (access.Bus, error) {
	return p.accessService().AccessBus(ctx, prefix)
}

func (p *Panel) accessRuntime() *accessRuntime { return p.accessService().Runtime() }
func (p *Panel) bindAccess(ctx context.Context, principal Principal) (context.Context, error) {
	return p.accessService().BindAccess(ctx, principal)
}

func (p *Panel) accessFor(ctx context.Context, principal Principal, socket *access.SocketAccess) (accessDecision, error) {
	return p.accessService().AccessFor(ctx, principal, socket)
}

func (p *Panel) boundAccess(ctx context.Context) (accessDecision, error) {
	return p.accessService().BoundAccess(ctx)
}

func (p *Panel) isVerifiedAccess(ctx context.Context, principal Principal) bool {
	return p.accessService().IsVerifiedAccess(ctx, principal)
}

func (p *Panel) hasCustomAdmission() bool { return p.accessService().HasCustomAdmission() }
func (p *Panel) allowsAutonomousColdStart() bool {
	return p.accessService().AllowsAutonomousColdStart()
}

func (p *Panel) operationDecision(ctx context.Context, actor Principal) (accessDecision, error) {
	return p.accessService().OperationDecision(ctx, actor)
}
