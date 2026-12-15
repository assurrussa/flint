package main

import (
	"context"

	"example.test/flint-consumer/bootstrap"
	"example.test/flint-consumer/models"
	"example.test/flint-consumer/policies"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

const (
	compositionBase = "/office"
	reviewKey       = "change-approvals"
	reviewPath      = compositionBase + "/" + reviewKey
)

// This consumer uses the existing starter's Laravel users, routes, schema
// and login. The panel is assembled entirely through Flint's public API.
func compositionOptions(env *config.Env, extra ...flint.Module) (laravel.Options, *flint.Panel) {
	return bootstrap.BuildWithModules(env.With(map[string]string{
		"FLINT_BASE_PATH": compositionBase, "FLINT_INDEPENDENT_AUTH": "false",
	}), func([]flint.Module) []flint.Module {
		modules := flint.StandardModules()
		for i, mod := range modules {
			if mod.ID == flint.Dashboard().ID {
				modules[i] = catalogDashboard()
			}
		}
		modules = append(modules, flint.Settings(), flint.PersonalTheme(), reviewModule())
		return append(modules, extra...)
	})
}

func catalogDashboard() flint.Module {
	const renderer = "Flint/Dashboard"
	return flint.Module{
		ID: "catalog.dashboard", RootPage: renderer, Pages: []string{renderer},
		Share: func(r *web.Request, state *flint.PanelState) error {
			if r.URL.Path != compositionBase {
				return nil
			}
			links := make([]flint.NavigationItem, 0, 1)
			for _, link := range state.Navigation {
				if link.URL == reviewPath {
					link.Title = "Owner review inbox"
					links = append(links, link)
				}
			}
			state.Props["resources"] = links
			return nil
		},
	}
}

func reviewModule() flint.Module {
	registration := flint.Model(flint.Resource[models.Category]{
		Key: reviewKey, Title: "Change approvals",
		Fields: []flint.Field{
			fields.Text("name", "Name", fields.Column("display_name")),
			fields.Integer("id", "Category number", fields.HideOnIndex()),
			fields.Boolean("enabled", "Approved", fields.Editable(), fields.HideOnDetail()),
		},
		Actions: []resource.Action[models.Category]{
			{
				Key: "approve", Label: "Approve category",
				Authorize: func(_ context.Context, row models.Category) error {
					if row.Enabled {
						return resource.ErrForbidden
					}
					return nil
				},
				Changes: func(context.Context, models.Category) (map[string]any, error) {
					return map[string]any{"enabled": true}, nil
				},
			},
		},
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
	}, flint.ModelOptions[models.Category]{
		Scope: func(ctx context.Context, query *model.Builder[models.Category]) *model.Builder[models.Category] {
			return policies.CategoryScope(ctx, query).WhereEq("locked", true)
		},
		Authorize: func(ctx context.Context, operation resource.Operation, _ *models.Category) error {
			principal, _ := flint.PrincipalFrom(ctx)
			if operation != resource.List && operation != resource.Update {
				return resource.ErrForbidden
			}
			return policies.AppearancePrincipal(ctx, principal)
		},
	})
	return flint.Module{
		ID: "catalog.review", Resources: []flint.Registration{registration},
		Settings: []flint.Setting{{
			ID: "catalog.review", Group: flint.SettingProject, Title: "Catalog access review", URL: reviewPath,
		}},
	}
}

// Keep this fixture a generated-consumer entry point, not a second starter.
func runComposition(env *config.Env) error {
	training, err := trainingDatabase(context.Background())
	if err != nil {
		return err
	}
	defer training.Close()
	custom := env.String("FLINT_CLIENT_DIR", "") != ""
	modules := []flint.Module{trainingModule(training, custom)}
	if custom {
		modules = append(modules, sessionTitlePage())
	}
	host, panel := compositionOptions(env, modules...)
	return panel.Run(host)
}
