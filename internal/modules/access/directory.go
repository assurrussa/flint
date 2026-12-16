package access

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
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/internal/rbacsql"
)

// AdministratorInvitationLink projects only what the existing invitation
// destination would allow; visiting the destination still does its own check.
func (ops *Service) AdministratorInvitationLink(r *web.Request) (url string, show bool) {
	if !ops.AdministratorTrashEnabled() || accesscheck.IndependentOwner(r.Context()) != nil {
		return "", false
	}
	if !ops.Invitations {
		return "", true
	}
	return panelweb.URL(panelweb.BasePath(r.Context()), panelweb.InvitationSettings), true
}

func (ops *Service) AdministratorTrashEnabled() bool {
	return ops.Independent && ops.Config != nil && ops.Config.Source == nil
}

func (ops *Service) ChangeAdministratorTrash(ctx context.Context, id, revision int64, restore bool) error {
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

// WithAdministratorGrid selects an additive SDK page at registration, not at
// request time. Clone slices so the same declaration is reusable across clients.
func WithAdministratorGrid(module panelweb.Module, pages []string) panelweb.Module {
	if module.ID != ID || !slices.Contains(pages, AdministratorGridPage) {
		return module
	}
	module.Pages = slices.Clone(module.Pages)
	module.Routes = slices.Clone(module.Routes)
	EnableAdministratorGrid(&module)
	return module
}

// Module selects the directory, management UI or headless configuration.
func Module(cfg ...Config) (panelweb.Module, Config, error) {
	var settings Config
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
	var module panelweb.Module
	switch {
	case settings.Headless:
		module = panelweb.Module{ID: ID}
	case settings.Administrators:
		module = WithAdministrators()
	default:
		module = New()
	}
	return module, settings, err
}
