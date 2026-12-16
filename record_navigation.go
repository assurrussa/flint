package flint

import (
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/modules/search"
)

// RecordNavigationOptions selects the command palette resources and badge interval.
type RecordNavigationOptions = search.RecordNavigationOptions

// RecordNavigation adds server-side search and direct record previews. Only
// explicitly selected resources participate. Role preview keeps page search.
func RecordNavigation(options RecordNavigationOptions) Module {
	return search.RecordNavigation(options, func(r *web.Request) search.Sources {
		ops := From(r).operations.Load()
		return search.Sources{Resources: ops.resources, Providers: ops.searchProviders}
	})
}
