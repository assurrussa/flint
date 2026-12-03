// Package policies owns the application's panel and category authorization.
package policies

import (
	"context"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/examples/starter/database/seeders"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/resource"
)

// Panel requires a signed-in host user with panel access.
func Panel(r *web.Request) error {
	user := auth.User[models.User](r)
	if user == nil {
		return auth.ErrUnauthenticated
	}
	if !user.Admin {
		return resource.ErrForbidden
	}

	return nil
}

// ProjectAppearance reserves shared branding for the example's project owner.
func ProjectAppearance(r *web.Request) error {
	user := auth.User[models.User](r)
	if user == nil || user.Email != seeders.DemoEmail {
		return resource.ErrForbidden
	}

	return nil
}

// CategoryScope limits every operation to the signed-in user's team.
func CategoryScope(ctx context.Context, query *model.Builder[models.Category]) *model.Builder[models.Category] {
	user := auth.User[models.User](ctx)
	if user == nil {
		return query.Where("team_id", "=", 0)
	}

	return query.Where("team_id", "=", user.TeamID)
}

// Category gates operations that require more than team membership.
func Category(ctx context.Context, operation resource.Operation, category *models.Category) error {
	user := auth.User[models.User](ctx)
	if user == nil || !user.Admin || (operation == resource.Delete && category != nil && category.Locked) {
		return resource.ErrForbidden
	}

	return nil
}
