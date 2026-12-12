package bootstrap

import (
	"strconv"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/examples/starter/policies"
	"github.com/assurrussa/flint/resource"
)

func demoWorkspace(env *config.Env, independent bool, surfaces demoResourceAvailability) []flint.Module {
	var keys []string
	var widgets []flint.DashboardWidget
	if !independent {
		keys = append(keys, "categories")
		widgets = append(widgets, flint.DashboardWidget{
			Key: "category-activity", Title: "Recent category changes",
			Titles: map[string]string{"ru": "Изменения категорий"},
			Kind:   flint.ActivityWidget, Span: 6,
			Destination: flint.ResourceDestination("categories"), Load: categoryActivity,
		})
	}
	if surfaces.catalog || (!independent && env.Bool("FLINT_DEMO_CATALOG", true)) {
		keys = append(keys, "demo-products", "demo-sellers", "demo-stores", demoOrdersKey)
		widgets = append(widgets, flint.DashboardWidget{
			Key: "product-count", Title: "Total products", Titles: map[string]string{"ru": "Всего товаров"},
			Kind: flint.MetricWidget, Span: 3,
			Destination: flint.ResourceDestination("demo-products"),
			Load: func(r *web.Request) (flint.WidgetData, error) {
				page, err := flint.From(r).ListRecords(r, "demo-products", resource.Query{})
				return flint.WidgetData{Value: strconv.Itoa(page.Total)}, err
			},
		})
	}
	if !independent {
		widgets = append(widgets, flint.DashboardWidget{
			Key: "category-state", Title: "Category status", Titles: map[string]string{"ru": "Статус категорий"},
			Kind: flint.DistributionWidget, Span: 3,
			Destination: flint.ResourceDestination("categories"), Load: categoryDistribution,
		})
	}
	if surfaces.messages {
		keys = append(keys, demoMessageKey)
	}
	widgets = append(widgets, flint.DashboardWidget{
		Key: "quick-actions", Title: "Quick actions", Titles: map[string]string{"ru": "Быстрые действия"},
		Kind: flint.ActionsWidget, Span: 6,
		Load: func(*web.Request) (flint.WidgetData, error) {
			return flint.WidgetData{Items: []flint.WidgetItem{
				{
					Label: "Add product", Labels: map[string]string{"ru": "Добавить товар"},
					Destination: flint.ResourceDestination("demo-products"), Create: true,
				},
				{
					Label: "Add seller", Labels: map[string]string{"ru": "Добавить продавца"},
					Destination: flint.ResourceDestination("demo-sellers"), Create: true,
				},
				{
					Label: "Add category", Labels: map[string]string{"ru": "Добавить категорию"},
					Destination: flint.ResourceDestination("categories"), Create: true,
				},
				{
					Label: "New message", Labels: map[string]string{"ru": "Новое сообщение"},
					Destination: flint.ResourceDestination(demoMessageKey), Create: true,
				},
			}}, nil
		},
	})
	return []flint.Module{flint.Workspace(), flint.RecordNavigation(flint.RecordNavigationOptions{
		Resources: keys, BadgeInterval: time.Duration(env.Int("FLINT_BADGE_INTERVAL", 0)) * time.Second,
	}), flint.DashboardWidgets(widgets...)}
}

// Limit this feed to recent changes of the team's last 20 categories. Removed
// categories and changes to categories outside this scope are never named.
func categoryActivity(r *web.Request) (flint.WidgetData, error) {
	categories, err := policies.CategoryScope(r, model.Query[models.Category]()).OrderByDesc("id").Limit(20).Get(r)
	if err != nil || len(categories) == 0 {
		return flint.WidgetData{}, err
	}
	names := map[int64]string{}
	ids := make([]int64, 0, len(categories))
	for _, category := range categories {
		names[category.ID] = category.Name
		ids = append(ids, category.ID)
	}
	changes, err := model.Query[models.CategoryChange]().WhereIn("category_id", ids).OrderByDesc("id").Limit(5).Get(r)
	if err != nil {
		return flint.WidgetData{}, err
	}
	var result flint.WidgetData
	for _, item := range changes {
		result.Items = append(result.Items, flint.WidgetItem{Label: names[item.CategoryID], Detail: item.Operation})
	}
	return result, nil
}

func categoryDistribution(r *web.Request) (flint.WidgetData, error) {
	count := func(enabled bool) (int, error) {
		return policies.CategoryScope(r, model.Query[models.Category]()).WhereEq("enabled", enabled).Count(r)
	}
	active, err := count(true)
	if err != nil {
		return flint.WidgetData{}, err
	}
	inactive, err := count(false)
	if err != nil {
		return flint.WidgetData{}, err
	}
	return flint.WidgetData{Items: []flint.WidgetItem{
		{Label: "Active", Labels: map[string]string{"ru": "Активные"}, Value: int64(active)},
		{Label: "Inactive", Labels: map[string]string{"ru": "Отключённые"}, Value: int64(inactive)},
	}}, nil
}
