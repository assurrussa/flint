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
	"github.com/assurrussa/flint/dashboard"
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
		modules = append(modules, flint.Settings(), flint.PersonalTheme(), reviewModule(reviewPath))
		return append(modules, extra...)
	})
}

func catalogDashboard() flint.Module {
	const renderer = "Flint/Dashboard"
	return flint.Module{
		ID: "catalog.dashboard", RootPage: renderer, Pages: []string{renderer},
		Share: func(_ *web.Request, state *flint.PanelState) error {
			if state.Destination != flint.HomeDestination {
				return nil
			}
			links := make([]flint.NavigationItem, 0, 1)
			for _, link := range state.Navigation {
				if link.ID == flint.ResourceDestination(reviewKey) {
					link.Title = "Owner review inbox"
					links = append(links, link)
				}
			}
			state.Props["resources"] = links
			return nil
		},
	}
}

func reviewModule(settingsURL string) flint.Module {
	registration := flint.Model(flint.Resource[models.Category]{
		Key: reviewKey, Title: "Change approvals",
		Fields: []flint.Field{
			fields.Text("name", "Name", fields.Column("display_name")),
			fields.Integer("id", "Category number", fields.HideOnIndex()),
			fields.Boolean("enabled", "Approved", fields.Editable(), fields.HideOnDetail()),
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
			ID: "catalog.review", Group: flint.SettingProject, Title: "Catalog access review", URL: settingsURL,
		}},
	}
}

type consumerBannerData struct {
	Label string `json:"label"`
}

type approvalSummaryData struct {
	Summary string `json:"summary"`
	Pending int    `json:"pending"`
}

func reviewExtensionModule(custom bool) flint.Module {
	notes := fields.Text("description", "Review notes")
	if custom {
		notes = fields.Textarea("description", "Review notes", fields.Editable(), fields.Component("demo.description"))
	}
	canReview := func(r *web.Request) error {
		principal, _ := flint.PrincipalFrom(r)
		return policies.AppearancePrincipal(r.Context(), principal)
	}
	mod := flint.Module{
		ID:          "catalog.review-ext",
		Requires:    []string{"catalog.review"},
		Permissions: []string{"catalog.review.notes"},
		ResourcePatches: []flint.ResourcePatch{
			flint.ExtendResource(reviewKey, func(ext *flint.ResourceExtension[models.Category]) {
				ext.Fields = []flint.Field{notes}
				ext.Actions = []flint.RecordAction[models.Category]{
					flint.Action[models.Category]("approve", "Approve category").
						Authorize(func(_ context.Context, row models.Category) error {
							if row.Enabled {
								return resource.ErrForbidden
							}
							return nil
						}).
						Writes("enabled").
						Handle(func(context.Context, models.Category) (map[string]any, error) {
							return map[string]any{"enabled": true}, nil
						}),
				}
				ext.NarrowScope = func(_ context.Context, q *model.Builder[models.Category]) *model.Builder[models.Category] {
					return q.WhereEq("locked", true)
				}
			}),
		},
		NavigationBadges: func(r *web.Request, destinationID string) (flint.NavigationBadge, bool) {
			if destinationID == flint.ResourceDestination(reviewKey) && canReview(r) == nil {
				return flint.NavigationBadge{Text: "REV", Tone: "primary"}, true
			}
			return flint.NavigationBadge{}, false
		},
		SearchProviders: []flint.SearchProvider{
			func(r *web.Request, query string) ([]flint.SearchItem, error) {
				if err := canReview(r); err != nil {
					return nil, resource.ErrForbidden
				}
				if query == "" {
					return nil, nil
				}
				return []flint.SearchItem{{
					ID:    "review:checklist",
					Title: "Approval checklist",
					URL:   flint.PanelURL(r, "/"+reviewKey),
					Group: "Approvals",
				}}, nil
			},
		},
	}
	if !custom {
		return mod
	}
	mod.Widgets = []flint.DashboardWidget{
		dashboard.Custom[approvalSummaryData]("approval-summary", "Approval summary", "consumer.widget").
			Span(6).
			Authorize(canReview).
			Load(func(*web.Request) (approvalSummaryData, error) {
				return approvalSummaryData{Summary: "Locked categories awaiting review", Pending: 1}, nil
			}),
	}
	mod.Slots = []flint.Slot{
		{ID: "consumer.dash.before", Position: flint.SlotDashboardBefore, Order: 10, Authorize: canReview},
		{ID: "consumer.review.before", Position: flint.SlotResourceIndexBefore, Target: reviewKey, Order: 10, Authorize: canReview},
		{ID: "consumer.review.actions", Position: flint.SlotResourceHeaderActions, Target: reviewKey, Order: 10, Authorize: canReview},
		{ID: "consumer.review.detail", Position: flint.SlotResourceDetail, Target: reviewKey, Order: 10, Authorize: canReview},
		{ID: "consumer.review.aside", Position: flint.SlotResourceFormAside, Target: reviewKey, Order: 10, Authorize: canReview},
	}
	mod.Share = func(r *web.Request, state *flint.PanelState) error {
		shares := []struct {
			id    string
			label string
		}{
			{"consumer.dash.before", "Approval dashboard banner"},
			{"consumer.review.before", "Review index banner"},
			{"consumer.review.actions", "Review header action"},
			{"consumer.review.detail", "Review detail panel"},
			{"consumer.review.aside", "Review form aside"},
		}
		for _, item := range shares {
			if err := flint.ShareSlot(item.id, func(*web.Request) (consumerBannerData, error) {
				return consumerBannerData{Label: item.label}, nil
			})(r, state); err != nil {
				return err
			}
		}
		return nil
	}
	return mod
}

// Keep this fixture a generated-consumer entry point, not a second starter.
func runComposition(env *config.Env) error {
	training, err := trainingDatabase(context.Background())
	if err != nil {
		return err
	}
	defer training.Close()
	custom := env.String("FLINT_CLIENT_DIR", "") != ""
	modules := []flint.Module{trainingModule(training, custom), reviewExtensionModule(custom)}
	if custom {
		modules = append(modules, sessionTitlePage(), trainingDeskPage(), flint.Workspace(flint.WorkspaceOptions{
			Grids: map[string]string{trainingGrid: trainingDeskID},
		}))
	}
	host, panel := compositionOptions(env, modules...)
	return panel.Run(host)
}
