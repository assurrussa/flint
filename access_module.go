package flint

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/web"

	accessmodule "github.com/assurrussa/flint/internal/modules/access"
	"github.com/assurrussa/flint/internal/panelstore"
)

const (
	accessModuleID           = accessmodule.ID
	accessPath               = accessmodule.Path
	accessAdministratorsID   = accessmodule.AdministratorsID
	accessAdministratorsPath = accessmodule.AdministratorsPath
	accessAdministratorsPage = accessmodule.AdministratorsPage
)

type accessOperations struct{ *Panel }

func (ops accessOperations) AssignablePermissions() []string {
	return ops.accessAssignablePermissions()
}

func (ops accessOperations) ListLocalAdministratorAccounts(ctx context.Context) ([]accessmodule.DirectoryAccount, error) {
	return db.Table(panelstore.Table(ctx, panelstore.AdminAccounts)).On(db.From(ctx).Writer()).
		Select("id", "email", "display_name").OrderBy("id").Get[accessmodule.DirectoryAccount](ctx)
}

func withAccessPanel(r *web.Request, p *Panel) *web.Request {
	return accessmodule.WithOperations(r, accessOperations{p})
}

// Access installs the access management page for a panel with RBAC enabled.
func Access() Module { return accessmodule.New() }

// AccessWithAdministrators installs Access plus a read-only directory of local
// accounts. It requires independent Flint authentication and AccessConfig.
func AccessWithAdministrators() Module { return accessmodule.WithAdministrators() }
