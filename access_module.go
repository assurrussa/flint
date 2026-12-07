package flint

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/pagination"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	accessmodule "github.com/assurrussa/flint/internal/modules/access"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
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

func (ops accessOperations) ListLocalAdministratorAccounts(ctx context.Context) ([]accessmodule.DirectoryAccount, error) {
	return localAdministratorQuery(ctx).WhereNull("deleted_at").OrderBy("id").Get[accessmodule.DirectoryAccount](ctx)
}

func localAdministratorQuery(ctx context.Context) *db.Query {
	return db.Table(panelstore.Table(ctx, panelstore.AdminAccounts)).On(db.From(ctx).Writer()).
		Select("id", "email", "display_name")
}

func (ops accessOperations) PageLocalAdministratorAccounts(
	ctx context.Context, search string, trashed bool, page pagination.Page,
) (*pagination.Paginator[accessmodule.DirectoryAccount], error) {
	query := localAdministratorQuery(ctx).Reselect("id", "email", "display_name", "security_version")
	if trashed {
		query = query.WhereNotNull("deleted_at")
	} else {
		query = query.WhereNull("deleted_at")
	}
	if search != "" {
		// A person searches for an email/name substring, not a LIKE pattern.
		pattern := "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(search) + "%"
		query = query.WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereRaw("lower(email) like lower(?) escape '!'", pattern).
				OrWhereRaw("lower(display_name) like lower(?) escape '!'", pattern)
		})
	}
	return query.OrderBy("id").Paginate[accessmodule.DirectoryAccount](ctx, page)
}

// AdministratorInvitationLink projects only what the existing invitation
// destination would allow; visiting the destination still does its own check.
func (ops accessOperations) AdministratorInvitationLink(r *web.Request) (url string, show bool) {
	if !ops.AdministratorTrashEnabled() || invitationOwner(r) != nil {
		return "", false
	}
	if !ops.config.AdminInvitations {
		return "", true
	}
	return panelweb.URL(panelweb.BasePath(r.Context()), adminInvitationSettings), true
}

func (ops accessOperations) AdministratorTrashEnabled() bool {
	return ops.config.IndependentAuth && ops.config.Access != nil && ops.config.Access.Source == nil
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

// Access installs the access management page for a panel with RBAC enabled.
func Access() Module { return accessmodule.New() }

// AccessWithAdministrators installs Access plus a directory of local
// accounts. It requires independent Flint authentication and AccessConfig.
func AccessWithAdministrators() Module { return accessmodule.WithAdministrators() }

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
