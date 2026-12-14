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
	for _, client := range []flint.Client{flint.React, flint.Vue} {
		t.Run(string(client), func(t *testing.T) {
			database := laraveltest.Env(map[string]string{
				"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "catalog.sqlite"),
			})
			owner := flint.Principal{Namespace: "consumer", Subject: "owner"}
			widgets := flint.DashboardWidgets(
				flint.DashboardWidget{
					Key: "greeting", Title: "Welcome", Span: 6, Kind: flint.MetricWidget,
					Load: func(*web.Request) (flint.WidgetData, error) { return flint.WidgetData{Value: "Hello"}, nil },
				},
				dashboard.Metric("seller-count", "Sellers").Span(3).ForResource("sellers").Count(),
			)
			start := func(modules ...flint.Module) (*flint.Panel, *laraveltest.Client) {
				modules = append(modules, flint.Dashboard(), widgets)
				panel := flint.NewWithModules(flint.Config{
					Client: client, BasePath: "/office", AuthorizePrincipal: allowPanel,
					ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) { return owner, true, nil },
				}, modules...)
				return panel, openConsumer(t, panel, migrations.All, database)
			}

			sellerModule := sellers.Module(ownerResource[models.DemoSeller]())
			storeModule := stores.Module(ownerResource[models.DemoStore]())
			crud := flint.CRUD(consumerCategories())
			panel, first := start(sellerModule, crud, storeModule)
			ctx := flint.WithPrincipal(first.Context(), owner)
			seller := models.DemoSeller{Name: "Before edit", Revision: 1}
			if err := model.Create(ctx, &seller); err != nil {
				t.Fatal(err)
			}
			id := strconv.FormatInt(seller.ID, 10)
			first.Get("/office").AssertOK().AssertProp("dashboardWidgets.0.value", "Hello").
				AssertProp("dashboardWidgets.1.value", "1")
			first.Get("/office/categories").AssertOK()
			first.Get("/office/stores").AssertOK()
			first.Get("/office/sellers").AssertOK().AssertInertia("Flint/Resources/Index").
				AssertProp("rows.0.values.name", seller.Name)
			detail, err := panel.ReadRecord(ctx, "sellers", id)
			if err != nil || detail.ID != id || len(detail.Values) != 1 || detail.Values["name"] != seller.Name {
				t.Fatalf("seller detail = %+v, %v", detail, err)
			}
			_, err = panel.ReadRecord(asAccount(first.Context(), "editor"), "sellers", id)
			requireError(t, err, resource.ErrForbidden)
			first.Get("/office/sellers/" + id + "/edit").AssertOK().AssertInertia("Flint/Resources/Form")
			current, err := panel.ReadRecordForUpdate(ctx, "sellers", id)
			if err != nil {
				t.Fatal(err)
			}
			cmd := resource.UpdateCommand{Revision: current.Revision, Values: map[string]any{"name": "Saved seller"}}
			_, err = panel.UpdateRecord(asAccount(first.Context(), "editor"), "sellers", id, cmd)
			requireError(t, err, resource.ErrForbidden)
			if _, err := panel.UpdateRecord(ctx, "sellers", id, cmd); err != nil {
				t.Fatal(err)
			}

			panel, disabled := start(storeModule, crud)
			disabled.Get("/office").AssertOK().AssertProp("dashboardWidgets.0.value", "Hello").
				AssertPropMissing("dashboardWidgets.1")
			disabled.Get("/office/sellers").AssertStatus(http.StatusNotFound)
			disabled.Get("/office/stores").AssertOK()
			disabled.Get("/office/categories").AssertOK()
			disabledOwner := flint.WithPrincipal(disabled.Context(), owner)
			_, err = panel.ReadRecord(disabledOwner, "sellers", id)
			requireError(t, err, flint.ErrOperationUnavailable)
			_, err = panel.UpdateRecord(disabledOwner, "sellers", id, cmd)
			requireError(t, err, flint.ErrOperationUnavailable)

			panel, restored := start(storeModule, crud, sellerModule)
			restored.Get("/office").AssertOK().AssertProp("dashboardWidgets.1.value", "1")
			detail, err = panel.ReadRecord(flint.WithPrincipal(restored.Context(), owner), "sellers", id)
			if err != nil || detail.ID != id || detail.Values["name"] != "Saved seller" {
				t.Fatalf("restored seller detail = %+v, %v", detail, err)
			}
			restored.Get("/office/sellers").AssertOK().AssertProp("rows.0.id", id).
				AssertProp("rows.0.values.name", detail.Values["name"])
		})
	}
}

func ownerResource[T any]() flint.ModelOptions[T] {
	return flint.ModelOptions[T]{
		Scope: func(_ context.Context, query *model.Builder[T]) *model.Builder[T] { return query },
		Authorize: func(ctx context.Context, _ resource.Operation, _ *T) error {
			if principal, ok := flint.PrincipalFrom(ctx); ok && principal.Subject == "owner" {
				return nil
			}
			return resource.ErrForbidden
		},
	}
}
