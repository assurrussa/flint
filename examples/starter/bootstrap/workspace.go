package bootstrap

import (
	"fmt"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/model"
	"go.laravel.com/number"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/dashboard"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/examples/starter/policies"
	"github.com/assurrussa/flint/resource"
)

func demoWorkspace(env *config.Env, independent bool, surfaces demoResourceAvailability) []flint.Module {
	var keys []string
	var widgets []flint.DashboardWidget
	if !independent {
		keys = append(keys, "categories")
		widgets = append(widgets, dashboard.Activity("category-activity", "Recent category changes").
			Titles(map[string]string{"ru": "Изменения категорий"}).
			Span(6).ForResource("categories").
			EmptyState("No category changes yet", map[string]string{"ru": "Изменений категорий пока нет"}).
			Rows(categoryActivity))
	}
	if surfaces.catalog || (!independent && env.Bool("FLINT_DEMO_CATALOG", true)) {
		keys = append(keys, "demo-products", "demo-sellers", "demo-stores", demoOrdersKey)
		if surfaces.editableProducts {
			keys = append(keys, demoCollectionsKey)
		}
		widgets = append(widgets, dashboard.Metric("product-count", "Total products").
			Titles(map[string]string{"ru": "Всего товаров"}).
			Span(3).ForResource("demo-products").Count())
		if independent {
			widgets = append(widgets, dashboard.Metric("order-count", "Total orders").
				Titles(orderRU("Всего заказов")).Span(3).ForResource(demoOrdersKey).Count())
		}
	}
	if !independent {
		widgets = append(widgets, dashboard.Distribution("category-state", "Category status").
			Titles(map[string]string{"ru": "Статус категорий"}).
			Span(3).ForResource("categories").Rows(categoryDistribution))
	}
	orderDashboard := independent && surfaces.editableProducts
	if orderDashboard {
		widgets = append(widgets, dashboard.Metric("seller-count", "Total sellers").
			Titles(orderRU("Всего продавцов")).Span(3).ForResource("demo-sellers").Count())
		if !surfaces.messages {
			widgets = append(widgets, dashboard.Metric("store-count", "Total stores").
				Titles(orderRU("Всего магазинов")).Span(3).ForResource("demo-stores").Count())
		}
	}
	if surfaces.messages {
		keys = append(keys, demoMessageKey)
		widgets = append(widgets, dashboard.Metric("file-count", "Total files").
			Titles(map[string]string{"ru": "Всего файлов"}).
			Span(3).ForResource(demoAttachmentKey).Count())
	}
	shortcuts := []flint.WidgetItem{
		dashboard.Create("demo-products", "Add product", dashboard.Labels(map[string]string{"ru": "Добавить товар"})),
		dashboard.Create("demo-sellers", "Add seller", dashboard.Labels(map[string]string{"ru": "Добавить продавца"})),
		dashboard.Create("categories", "Add category", dashboard.Labels(map[string]string{"ru": "Добавить категорию"})),
		dashboard.Create(demoMessageKey, "New message", dashboard.Labels(map[string]string{"ru": "Новое сообщение"})),
	}
	if orderDashboard {
		status := dashboard.Distribution("order-status", "Orders by status").Titles(orderRU("Заказы по статусам")).Span(6)
		widgets = append(widgets, orderWidget(status).Rows(orderDistribution))
		shortcuts = append(shortcuts, dashboard.Create(demoOrdersKey, "New order", dashboard.Labels(orderRU("Создать заказ"))))
	}
	widgets = append(widgets, dashboard.Actions("quick-actions", "Quick actions").
		Titles(map[string]string{"ru": "Быстрые действия"}).Span(6).Items(shortcuts...))
	if orderDashboard {
		recent := dashboard.List("recent-orders", "Recent orders").Titles(orderRU("Последние заказы")).Span(12)
		widgets = append(widgets, orderWidget(recent).Rows(recentOrders))
	}
	return []flint.Module{
		flint.Workspace(flint.WorkspaceOptions{
			Grids:           map[string]string{galleryGridKey: "starter.ui-gallery"},
			DashboardWidths: env.Bool("FLINT_DASHBOARD_WIDTHS", true),
		}),
		flint.RecordNavigation(flint.RecordNavigationOptions{
			Resources: keys, BadgeInterval: time.Duration(env.Int("FLINT_BADGE_INTERVAL", 0)) * time.Second,
		}),
		flint.DashboardWidgets(widgets...),
	}
}

func orderWidget(widget dashboard.RowsSpec) dashboard.RowsSpec {
	// Both queries cover the entire active catalog. Require
	// a global list grant in addition to the order resource's navigation policy.
	return widget.ForResource(demoOrdersKey).Permission(flint.ResourcePermission(demoOrdersKey, resource.List)).
		EmptyState("No orders yet", orderRU("Заказов пока нет"))
}

func dashboardOrders(r *web.Request) *model.Builder[models.DemoOrder] {
	return demoCatalogScope(r, model.Query[models.DemoOrder]()).Scope((models.DemoOrder{}).Active)
}

func orderDistribution(r *web.Request) ([]flint.WidgetItem, error) {
	var rows []struct {
		Status string
		Total  int64
	}
	query := dashboardOrders(r).GroupBy(orderStatusKey).Select(orderStatusKey).SelectRaw("count(*) as total")
	if err := query.GetInto(r, &rows); err != nil || len(rows) == 0 {
		return nil, err
	}
	totals := make(map[string]int64, len(rows))
	for _, row := range rows {
		totals[row.Status] = row.Total
	}
	badges := orderStatusBadges()
	items := make([]flint.WidgetItem, 0, len(badges))
	const statusFilter crud.Key[string] = orderStatusKey
	for _, status := range []string{
		models.OrderDraft, models.OrderConfirmed, models.OrderProcessing, models.OrderCompleted, models.OrderCancelled,
	} {
		badge := badges[status]
		items = append(items, flint.WidgetItem{
			Label: badge.Label, Labels: badge.Labels, Value: totals[status],
			Link: flint.ResourceLink(demoOrdersKey).Filters(statusFilter.Set(status)),
		})
	}
	return items, nil
}

func recentOrders(r *web.Request) ([]flint.WidgetItem, error) {
	var orders []struct {
		ID     int64
		Status string
		Total  int64
	}
	query := dashboardOrders(r).OrderByDesc("id").Limit(4).Select("id", orderStatusKey, orderTotalKey)
	if err := query.GetInto(r, &orders); err != nil {
		return nil, err
	}
	badges := orderStatusBadges()
	items := make([]flint.WidgetItem, 0, len(orders))
	rubles := strings.NewReplacer(",", "\u00a0", ".", ",", " "+demoCurrency, "\u00a0₽")
	for _, order := range orders {
		badge := badges[order.Status]
		total := number.Cents(order.Total, demoCurrency)
		items = append(items, flint.WidgetItem{
			Label:   fmt.Sprintf("#%d · %s", order.ID, badge.Label),
			Labels:  orderRU(fmt.Sprintf("№%d · %s", order.ID, badge.Labels["ru"])),
			Detail:  strings.ReplaceAll(total, ",", ""),
			Details: orderRU(rubles.Replace(total)),
		})
	}
	return items, nil
}

// Limit this feed to recent changes of the team's last 20 categories. Removed
// categories and changes to categories outside this scope are never named.
func categoryActivity(r *web.Request) ([]flint.WidgetItem, error) {
	categories, err := policies.CategoryScope(r, model.Query[models.Category]()).OrderByDesc("id").Limit(20).Get(r)
	if err != nil || len(categories) == 0 {
		return nil, err
	}
	names := map[int64]string{}
	ids := make([]int64, 0, len(categories))
	for _, category := range categories {
		names[category.ID] = category.Name
		ids = append(ids, category.ID)
	}
	changes, err := model.Query[models.CategoryChange]().WhereIn("category_id", ids).OrderByDesc("id").Limit(5).Get(r)
	if err != nil {
		return nil, err
	}
	result := make([]flint.WidgetItem, 0, len(changes))
	for _, item := range changes {
		result = append(result, flint.WidgetItem{Label: names[item.CategoryID], Detail: item.Operation})
	}
	return result, nil
}

func categoryDistribution(r *web.Request) ([]flint.WidgetItem, error) {
	count := func(enabled bool) (int, error) {
		return policies.CategoryScope(r, model.Query[models.Category]()).WhereEq("enabled", enabled).Count(r)
	}
	active, err := count(true)
	if err != nil {
		return nil, err
	}
	inactive, err := count(false)
	if err != nil {
		return nil, err
	}
	return []flint.WidgetItem{
		{Label: "Active", Labels: map[string]string{"ru": "Активные"}, Value: int64(active)},
		{Label: "Inactive", Labels: map[string]string{"ru": "Отключённые"}, Value: int64(inactive)},
	}, nil
}
