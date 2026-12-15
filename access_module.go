package flint

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"

	laravel "go.laravel.com"
	"go.laravel.com/event"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	accessmodule "github.com/assurrussa/flint/internal/modules/access"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/internal/rbacsql"
)

const (
	accessModuleID              = accessmodule.ID
	accessPath                  = accessmodule.Path
	accessAdministratorsID      = accessmodule.AdministratorsID
	accessAdministratorsPath    = accessmodule.AdministratorsPath
	accessAdministratorsPage    = accessmodule.AdministratorsPage
	accessAdministratorGridPage = accessmodule.AdministratorGridPage
)

type accessOperations struct{ *Panel }

func (ops accessOperations) AssignablePermissions() []string {
	return ops.accessAssignablePermissions()
}

// AdministratorInvitationLink projects only what the existing invitation
// destination would allow; visiting the destination still does its own check.
func (ops accessOperations) AdministratorInvitationLink(r *web.Request) (url string, show bool) {
	if !ops.AdministratorTrashEnabled() || invitationOwner(r) != nil {
		return "", false
	}
	if !ops.config.adminInvitations {
		return "", true
	}
	return panelweb.URL(panelweb.BasePath(r.Context()), adminInvitationSettings), true
}

func (ops accessOperations) AdministratorTrashEnabled() bool {
	return ops.config.independentAuth && ops.config.access != nil && ops.config.access.Source == nil
}

func (ops accessOperations) ChangeAdministratorTrash(ctx context.Context, id, revision int64, restore bool) error {
	if !ops.AdministratorTrashEnabled() || !accesscheck.AllowsMutation(ctx) {
		return rbac.ErrDenied
	}
	ctx, principal, _, err := ops.managementContext(ctx)
	if err != nil {
		return err
	}
	if principal.Namespace != panel.AdminNamespace {
		return rbac.ErrDenied
	}
	actorID, err := strconv.ParseInt(principal.Subject, 10, 64)
	if err != nil || actorID <= 0 || strconv.FormatInt(actorID, 10) != principal.Subject {
		return rbac.ErrDenied
	}
	if err := rbacsql.ChangeAdminTrash(ctx, actorID, id, revision, restore); err != nil {
		return err
	}

	// The account transition has committed and released its locks. Even an
	// at-dispatch listener must not run inside that transaction or change its result.
	var changed any = AdministratorTrashed{AdministratorID: id, ActorID: actorID}
	if restore {
		changed = AdministratorRestored{AdministratorID: id, ActorID: actorID}
	}
	if err := event.Dispatch(ctx, changed); err != nil {
		laravel.Report(ctx, fmt.Errorf("dispatch %T for local administrator %d: %w", changed, id, err))
	}
	return nil
}

func withAccessPanel(r *web.Request, p *Panel) *web.Request {
	return accessmodule.WithOperations(r, accessOperations{p})
}

type accessFeature struct {
	cfg AccessConfig
	err error
}

// Access installs RBAC runtime, authorization checks and, unless Headless is set,
// the access management UI. Set Administrators to include the local administrator
// directory (requires IndependentAuth and the built-in Access store).
func Access(cfg ...AccessConfig) Module {
	var settings AccessConfig
	var err error
	switch {
	case len(cfg) > 1:
		err = errors.New("flint: expected at most one AccessConfig")
	case len(cfg) == 1:
		settings = cfg[0]
		if settings.Headless && settings.Administrators {
			err = errors.New("flint: Access cannot enable both Headless and Administrators")
		}
	}
	var module Module
	switch {
	case settings.Headless:
		module = Module{ID: accessModuleID}
	case settings.Administrators:
		module = accessmodule.WithAdministrators()
	default:
		module = accessmodule.New()
	}
	panelweb.SetModuleFeature(&module, accessFeature{cfg: settings, err: err})
	panelweb.SetCompileHooks(&module, compileAccessBefore, compileAccessAfter)
	return module
}

func compileAccessBefore(raw any) error {
	ctx, ok := raw.(*compileContext)
	if !ok {
		return errors.New("flint: invalid access compile context")
	}
	ctx.modules[ctx.index] = withAdministratorGrid(ctx.module, ctx.bundle)
	return nil
}

func compileAccessAfter(raw any) error {
	ctx, ok := raw.(*compileContext)
	if !ok {
		return errors.New("flint: invalid access compile context")
	}
	return ctx.panel.compileAccess(ctx.operations, ctx.registry)
}

// withAdministratorGrid selects an additive SDK page at registration, not at
// request time. Clone slices so the same declaration is reusable across clients.
func withAdministratorGrid(module Module, bundle clientBundle) Module {
	if module.ID != accessModuleID || !slices.Contains(bundle.pages, accessAdministratorGridPage) {
		return module
	}
	module.Pages = slices.Clone(module.Pages)
	module.Routes = slices.Clone(module.Routes)
	accessmodule.EnableAdministratorGrid(&module)
	return module
}
