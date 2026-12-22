// This consumer keeps its own entry point, resource configuration and page policy.
package main

import (
	"context"
	"os"

	"example.test/upgrade/bootstrap"
	"example.test/upgrade/models"
	"go.laravel.com/config"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func main() {
	env := config.ReadEnv(".")
	os.Exit(bootstrap.RunPanel(bootstrap.BuildWithModules(env, func(modules []flint.Module) []flint.Module {
		return append(modules, categories(), flint.Page(flint.PageOptions{
			ID: "shop.guide", Path: "/guide", Title: "Category guide", Component: "Shop/Guide",
			Authorize: func(r *web.Request) error {
				return flint.From(r).Access().Check(r, "appearance.update")
			},
		}))
	})))
}

func categories() flint.Module {
	name := fields.Text("name", "Category", fields.Column("display_name"), fields.Required(), fields.Component("shop.code"))
	name.Update = true
	categories := flint.Model(flint.Resource[models.Category]{
		Key: "shop-categories", Title: "Shop categories", Fields: []flint.Field{name},
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
	}, flint.ModelOptions[models.Category]{
		Scope: func(_ context.Context, q *model.Builder[models.Category]) *model.Builder[models.Category] {
			return q.WhereEq("team_id", 1).WhereEq("locked", false)
		},
		Authorize: func(ctx context.Context, op resource.Operation, _ *models.Category) error {
			if op != resource.List && op != resource.Update {
				return resource.ErrForbidden
			}
			return flint.From(ctx).Access().Check(ctx, "access.manage")
		},
	})
	return flint.Module{ID: "shop.categories", Resources: []flint.Registration{categories}}
}
