package main

import (
	"context"
	"net/http"
	"path/filepath"
	"strconv"
	"testing"

	"example.test/flint-consumer/database/migrations"
	"example.test/flint-consumer/extensions/sellers"
	"example.test/flint-consumer/extensions/stores"
	"example.test/flint-consumer/models"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/dashboard"
	"github.com/assurrussa/flint/resource"
)

func TestConsumerModuleResources(t *testing.T) {
	t.Parallel()
	for _, client := range []flint.Client{flint.React, flint.Vue} {
		t.Run(string(client), func(t *testing.T) {
			t.Parallel()
			database := laraveltest.Env(map[string]string{
				"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "catalog.sqlite"),
			})
			owner := flint.Principal{Namespace: "consumer", Subject: "owner"}
			start := func(span int, modules ...flint.Module) (*flint.Panel, *laraveltest.Client) {
				widgets := flint.DashboardWidgets(
					dashboard.Widget{
						Key: "greeting", Title: "Welcome", Span: 6, Kind: dashboard.MetricWidget,
						Load: func(*web.Request) (dashboard.WidgetData, error) { return dashboard.WidgetData{Value: "Hello"}, nil },
					},
					dashboard.Metric("seller-count", "Sellers").Span(span).ForResource("sellers").Count(),
					dashboard.Activity("seller-activity", "Seller activity").Span(3).ForResource("sellers").
						EmptyState("No changes yet", map[string]string{"ru": "Изменений пока нет"}).
						Rows(func(*web.Request) ([]dashboard.WidgetItem, error) { return nil, nil }),
				)
				modules = append(modules, flint.Dashboard(), widgets)
				panel := flint.New(flint.Config{
					Client: client, ClientFS: consumerClientFS(client), BasePath: "/office", Authorize: allowPanel,
					ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) { return owner, true, nil },
				}, modules...)
				return panel, openConsumer(t, panel, migrations.All, database)
			}

			sellerModule := sellers.Module(ownerResource[models.DemoSeller]())
			storeModule := stores.Module(ownerResource[models.DemoStore]())
			crud := flint.CRUD(consumerCategories())
			widths := flint.Workspace(flint.WorkspaceOptions{DashboardWidths: true})
			panel, first := start(3, sellerModule, crud, storeModule, widths)
			ctx := flint.WithPrincipal(first.Context(), owner)
			seller := models.DemoSeller{Name: "Before edit", Revision: 1}
			if err := model.Create(ctx, &seller); err != nil {
				t.Fatal(err)
			}
			id := strconv.FormatInt(seller.ID, 10)
			const workspaceURL = "/office/settings/workspace"
			first.Get("/office").AssertOK().AssertProp("dashboardWidgets.0.value", "Hello").
				AssertProp("dashboardWidgets.1.value", "1").AssertProp("dashboardWidgets.1.span", 3).
				AssertProp("dashboardWidgets.2.emptyState.text", "No changes yet").
				AssertProp("dashboardWidgets.2.emptyState.translations.ru", "Изменений пока нет").
				AssertProp("workspace.url", workspaceURL).AssertProp("workspace.dashboardWidths", true)
			first.PostJSON(workspaceURL, map[string]any{
				"key": "dashboard", "revision": "0", "value": map[string]any{
					"order": []string{"seller-count", "greeting"}, "hidden": []string{},
					"spans": map[string]int{"seller-count": 3},
				},
			}).AssertOK().AssertJSONPath("revision", "1")
			first.Get("/office/categories").AssertOK()
			first.Get("/office/stores").AssertOK().AssertInertia("Flint/Resources/Index").
				AssertProp("total", 0).
				AssertProp("resource.presentation.grid.emptyState.text", "No stores to show yet").
				AssertProp("resource.presentation.grid.emptyState.translations.ru", "Пока нет доступных магазинов")
			first.Get("/office/sellers").AssertOK().AssertInertia("Flint/Resources/Index").
				AssertPropMissing("resource.presentation.grid.emptyState").
				AssertProp("rows.0.values.name", seller.Name)
			detail, err := panel.Records().Read(ctx, "sellers", id)
			if err != nil || detail.ID != id || len(detail.Values) != 1 || detail.Values["name"] != seller.Name {
				t.Fatalf("seller detail = %+v, %v", detail, err)
			}
			_, err = panel.Records().Read(asAccount(first.Context(), "editor"), "sellers", id)
			requireError(t, err, resource.ErrForbidden)
			first.Get("/office/sellers/" + id + "/edit").AssertOK().AssertInertia("Flint/Resources/Form")
			current, err := panel.Records().ReadForUpdate(ctx, "sellers", id)
			if err != nil {
				t.Fatal(err)
			}
			cmd := resource.UpdateCommand{Revision: current.Revision, Values: map[string]any{"name": "Saved seller"}}
			_, err = panel.Records().Update(asAccount(first.Context(), "editor"), "sellers", id, cmd)
			requireError(t, err, resource.ErrForbidden)
			if _, err := panel.Records().Update(ctx, "sellers", id, cmd); err != nil {
				t.Fatal(err)
			}

			panel, disabled := start(6, storeModule, crud, flint.Workspace())
			disabled.Get("/office").AssertOK().AssertProp("dashboardWidgets.0.value", "Hello").
				AssertPropMissing("dashboardWidgets.1").AssertPropMissing("workspace.dashboardWidths").
				AssertPropMissing("workspace.entries.dashboard.value.spans")
			disabled.PostJSON(workspaceURL, map[string]any{
				"key": "dashboard", "revision": "1", "value": map[string]any{
					"order": []string{"seller-count", "greeting"}, "hidden": []string{"greeting"},
				},
			}).AssertOK().AssertJSONPath("revision", "2").AssertJSONMissingPath("value.spans")
			disabled.Get("/office/sellers").AssertStatus(http.StatusNotFound)
			disabled.Get("/office/stores").AssertOK()
			disabled.Get("/office/categories").AssertOK()
			disabledOwner := flint.WithPrincipal(disabled.Context(), owner)
			_, err = panel.Records().Read(disabledOwner, "sellers", id)
			requireError(t, err, flint.ErrOperationUnavailable)
			_, err = panel.Records().Update(disabledOwner, "sellers", id, cmd)
			requireError(t, err, flint.ErrOperationUnavailable)

			panel, restored := start(6, storeModule, crud, sellerModule, widths)
			restored.Get("/office").AssertOK().AssertProp("dashboardWidgets.1.value", "1").
				AssertProp("dashboardWidgets.1.span", 6).AssertProp("workspace.entries.dashboard.value.spans.seller-count", 3).
				AssertProp("workspace.entries.dashboard.value.hidden.0", "greeting")
			detail, err = panel.Records().Read(flint.WithPrincipal(restored.Context(), owner), "sellers", id)
			if err != nil || detail.ID != id || detail.Values["name"] != "Saved seller" {
				t.Fatalf("restored seller detail = %+v, %v", detail, err)
			}
			restored.Get("/office/sellers").AssertOK().AssertProp("rows.0.id", id).
				AssertProp("rows.0.values.name", detail.Values["name"])
		})
	}
}

func ownerResource[T any]() func(*flint.Resource[T]) {
	return func(res *flint.Resource[T]) {
		res.Scope = func(_ context.Context, query *model.Builder[T]) *model.Builder[T] { return query }
		res.Authorize = func(ctx context.Context, _ resource.Operation, _ *T) error {
			if principal, ok := flint.PrincipalFrom(ctx); ok && principal.Subject == "owner" {
				return nil
			}
			return resource.ErrForbidden
		}
	}
}
