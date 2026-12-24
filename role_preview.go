package flint

import (
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/modules/rolepreview"
)

// RolePreview installs read-only views of the ordinary panel without changing
// the viewer's identity. It requires access.Config and a profile module for
// the account-menu entry.
func RolePreview() Module { return rolepreview.New() }

// AllowInPreview marks middleware as safe to run under a narrowed role.
// It still runs on the ordinary route. All module and route middleware
// must opt in before a ReadOnlyView GET can be served in a role preview.
func AllowInPreview(mw web.Middleware) web.Middleware { return rolepreview.AllowInPreview(mw) }
