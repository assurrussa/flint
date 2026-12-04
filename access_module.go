package flint

import (
	"go.laravel.com/web"

	accessmodule "github.com/assurrussa/flint/internal/modules/access"
)

const (
	accessModuleID = accessmodule.ID
	accessPath     = accessmodule.Path
)

type accessOperations struct{ *Panel }

func (ops accessOperations) AssignablePermissions() []string {
	return ops.accessAssignablePermissions()
}

func withAccessPanel(r *web.Request, p *Panel) *web.Request {
	return accessmodule.WithOperations(r, accessOperations{p})
}

// Access installs the access management page for a panel with RBAC enabled.
func Access() Module { return accessmodule.New() }
