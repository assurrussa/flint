// Package policies owns the application's panel and category authorization.
package policies

import (
	"context"
	"strconv"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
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

// PanelPrincipal checks admin membership for the web panel and direct operations.
func PanelPrincipal(ctx context.Context, principal flint.Principal) error {
	user, err := principalUser(ctx, principal)
	if err != nil {
		return err
	}
	if !user.Admin {
		return resource.ErrForbidden
	}

	return nil
}

// AppearancePrincipal reserves shared branding for the example's project owner.
func AppearancePrincipal(ctx context.Context, principal flint.Principal) error {
	user, err := principalUser(ctx, principal)
	if err != nil {
		return err
	}
	if user.Email != seeders.DemoEmail {
		return resource.ErrForbidden
	}

	return nil
}

// CategoryScope limits records to the authenticated member's team.
func CategoryScope(ctx context.Context, query *model.Builder[models.Category]) *model.Builder[models.Category] {
	principal, _ := flint.PrincipalFrom(ctx)
	user, err := principalUser(ctx, principal)
	if err != nil {
		return query.WhereRaw("1 = 0")
	}

	return query.WhereEq("team_id", user.TeamID)
}

// Category gates operations that require more than team membership.
func Category(ctx context.Context, operation resource.Operation, category *models.Category) error {
	principal, _ := flint.PrincipalFrom(ctx)
	user, err := principalUser(ctx, principal)
	if err != nil {
		return err
	}
	if !user.Admin || (operation == resource.Delete && category != nil && category.Locked) {
		return resource.ErrForbidden
	}

	return nil
}

func principalUser(ctx context.Context, principal flint.Principal) (models.User, error) {
	if principal.Namespace != "laravel" || principal.Subject == "" {
		return models.User{}, resource.ErrForbidden
	}
	// The host's authenticated session already loaded this user. A transport
	// carrying only the verified account ID resolves it in the same catalog.
	if auth.ID(ctx) == principal.Subject {
		if user := auth.User[models.User](ctx); user != nil {
			return *user, nil
		}
	}
	id, err := strconv.ParseInt(principal.Subject, 10, 64)
	if err != nil || id <= 0 {
		return models.User{}, resource.ErrForbidden
	}
	user, err := model.Find[models.User](ctx, id)
	if db.IsNotFound(err) {
		return models.User{}, resource.ErrForbidden
	}
	return user, err
}
