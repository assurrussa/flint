package flint

import (
	"context"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/web"

	accessmodule "github.com/assurrussa/flint/internal/modules/access"
	"github.com/assurrussa/flint/internal/panelstore"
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
	return localAdministratorQuery(ctx).OrderBy("id").Get[accessmodule.DirectoryAccount](ctx)
}

func localAdministratorQuery(ctx context.Context) *db.Query {
	return db.Table(panelstore.Table(ctx, panelstore.AdminAccounts)).On(db.From(ctx).Writer()).
		Select("id", "email", "display_name")
}

func (ops accessOperations) PageLocalAdministratorAccounts(
	ctx context.Context, search string, page int,
) ([]accessmodule.DirectoryAccount, int, error) {
	query := localAdministratorQuery(ctx)
	if search != "" {
		// A person searches for an email/name substring, not a LIKE pattern.
		pattern := "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(search) + "%"
		query = query.WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereRaw("lower(email) like lower(?) escape '!'", pattern).
				OrWhereRaw("lower(display_name) like lower(?) escape '!'", pattern)
		})
	}
	total, err := query.Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	accounts, err := query.OrderBy("id").
		Offset((page - 1) * accessmodule.DirectoryPageSize).Limit(accessmodule.DirectoryPageSize).
		Get[accessmodule.DirectoryAccount](ctx)
	return accounts, total, err
}

func withAccessPanel(r *web.Request, p *Panel) *web.Request {
	return accessmodule.WithOperations(r, accessOperations{p})
}

// Access installs the access management page for a panel with RBAC enabled.
func Access() Module { return accessmodule.New() }

// AccessWithAdministrators installs Access plus a read-only directory of local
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
