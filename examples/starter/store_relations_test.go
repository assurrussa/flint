package main_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/examples/starter/bootstrap"
	"github.com/assurrussa/flint/examples/starter/database/migrations"
	"github.com/assurrussa/flint/examples/starter/models"
)

const storesPath = "/admin/demo-stores"

func relationRows(t *testing.T, browser starterBrowser, path string) []catalogSearchRow {
	t.Helper()
	response := browser.get(path)
	response.wantStatus(t, http.StatusOK)
	var page struct {
		Rows []catalogSearchRow `json:"rows"`
	}
	if err := json.Unmarshal([]byte(response.body), &page); err != nil {
		t.Fatal(err)
	}
	return page.Rows
}

func checkNameConflict(t *testing.T, browser starterBrowser, headers http.Header, collection, record, name string) {
	t.Helper()
	for _, request := range []struct{ method, path, payload string }{
		{http.MethodPost, collection, fmt.Sprintf(`{"values":{"name":%q}}`, name)},
		{http.MethodPatch, record, fmt.Sprintf(`{"revision":"1","values":{"name":%q}}`, name)},
	} {
		response := browser.send(request.method, request.path, request.payload, headers)
		response.wantStatus(t, http.StatusUnprocessableEntity)
		var result struct {
			Errors map[string]string `json:"errors"`
		}
		if err := json.Unmarshal([]byte(response.body), &result); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(result.Errors["name"], "already exists") {
			t.Fatalf("%s %s did not identify the duplicate name: %+v", request.method, request.path, result)
		}
	}
}

func checkSellerProducts(
	t *testing.T, setup *laraveltest.Client, browser starterBrowser, headers http.Header, seller models.DemoSeller,
) {
	t.Helper()
	ctx := setup.Context()
	const sellers = "/admin/demo-sellers"
	browser.send(http.MethodPost, sellers, `{"values":{"name":"Second seller"}}`, headers).wantStatus(t, http.StatusOK)
	checkNameConflict(t, browser, headers, sellers, fmt.Sprintf("%s/%d", sellers, seller.ID), "Second seller")
	collection := fmt.Sprintf("/admin/demo-sellers/%d/relations/products", seller.ID)
	records := collection + "/records"
	browser.get(collection+"/create").wantStatus(t, http.StatusOK)
	browser.send(http.MethodPost, records, `{"values":{"name":"Shelf"}}`, headers).wantStatus(t, http.StatusOK)
	product, err := model.Query[models.DemoProduct]().WhereEq("name", "Shelf").First(ctx)
	if err != nil || product.SellerID != seller.ID {
		t.Fatalf("wrong seller for created product: %+v, %v", product, err)
	}
	record := fmt.Sprintf("%s/%d", records, product.ID)
	browser.get(record+"/edit").wantStatus(t, http.StatusOK)
	checkNameConflict(t, browser, headers, records, record, "Signal Lamp")
	edit := `{"revision":"1","values":{"name":"Bookshelf"}}`
	photo := fixturePhotoPNG(t, 71)
	token := headers.Get("X-CSRF-Token")
	starterPhotoRequest(t, browser, http.MethodPatch, record, token, edit, photo).wantStatus(t, http.StatusOK)
	checkPhotoResponse(t, browser, fmt.Sprintf("/admin/demo-products/%d/files/photo", product.ID), photo)
	browser.send(http.MethodPatch, record, edit, headers).wantStatus(t, http.StatusConflict)
	rows := relationRows(t, browser, collection+"?filter.search=Bookshelf")
	if len(rows) != 1 || rows[0].Values["name"] != "Bookshelf" {
		t.Fatalf("filtered seller products: %+v", rows)
	}
	unchanged, err := model.Find[models.DemoSeller](ctx, seller.ID)
	if err != nil || unchanged.Revision != seller.Revision {
		t.Fatalf("parent changed when editing its products: %+v, %v", unchanged, err)
	}
}

func checkStoreRelations(
	t *testing.T, setup *laraveltest.Client, browser starterBrowser, headers http.Header, product models.DemoProduct,
) {
	t.Helper()
	ctx := setup.Context()
	browser.get(storesPath).wantStatus(t, http.StatusOK)
	const newStore = `{"values":{"name":"Outlet"}}`
	browser.send(http.MethodPost, storesPath, newStore, headers).wantStatus(t, http.StatusOK)
	store, err := model.Query[models.DemoStore]().WhereEq("name", "Outlet").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	record := fmt.Sprintf("%s/%d", storesPath, store.ID)
	checkNameConflict(t, browser, headers, storesPath, record, "Riverside")
	browser.send(http.MethodPatch, record, `{"revision":"1","values":{"name":"Outlet East"}}`, headers).
		wantStatus(t, http.StatusOK)
	base := fmt.Sprintf("/admin/demo-products/%d/relations", product.ID)
	checkRelatedProducts(t, setup, browser, headers, product)
	stores := base + "/stores"
	link := fmt.Sprintf(`{"ids":["%d"]}`, store.ID)
	browser.send(http.MethodPost, stores+"/attach", link, headers).wantStatus(t, http.StatusOK)
	if rows := relationRows(t, browser, stores+"/candidates?filter.search=Outlet"); len(rows) != 0 {
		t.Fatal("already linked store remained a candidate")
	}
	rows := relationRows(t, browser, record+"/relations/products")
	if len(rows) != 1 || rows[0].Values["name"] != "Renamed fixture product" {
		t.Fatalf("reverse store relationship: %+v", rows)
	}

	checkStoreTrash(t, browser, headers, record, stores)
	browser.send(http.MethodDelete, fmt.Sprintf("%s/records/%d", stores, store.ID), "", headers).wantStatus(t, http.StatusOK)
	if rows := relationRows(t, browser, stores); len(rows) != 0 {
		t.Fatalf("detached store is still linked: %+v", rows)
	}
	current, err := model.Find[models.DemoStore](ctx, store.ID)
	if err != nil || current.Name != "Outlet East" || current.DeletedAt != nil || current.Revision != 4 {
		t.Fatalf("detaching changed the store: %+v, %v", current, err)
	}
	saved, err := model.Find[models.DemoProduct](ctx, product.ID)
	if err != nil || saved.Revision != 4 {
		t.Fatalf("managing links changed the product: %+v, %v", saved, err)
	}
	checkStoreAssignment(t, setup, browser, headers, current)
}

func checkRelatedProducts(
	t *testing.T, setup *laraveltest.Client, browser starterBrowser, headers http.Header, product models.DemoProduct,
) {
	t.Helper()
	other, err := model.Query[models.DemoProduct]().WhereEq("name", "Signal Lamp").First(setup.Context())
	if err != nil {
		t.Fatal(err)
	}
	tab := fmt.Sprintf("/admin/demo-products/%d/relations/related_products", product.ID)
	if rows := relationRows(t, browser, tab+"/candidates?filter.search=Renamed"); len(rows) != 0 {
		t.Fatalf("product offered as its own related product: %+v", rows)
	}
	invalid := fmt.Sprintf(`{"ids":["%d","%d"]}`, other.ID, product.ID)
	browser.send(http.MethodPost, tab+"/attach", invalid, headers).wantStatus(t, http.StatusNotFound)
	if len(relationRows(t, browser, tab)) != 0 {
		t.Fatal("invalid selection attached a subset")
	}
	link := fmt.Sprintf(`{"ids":["%d"]}`, other.ID)
	browser.send(http.MethodPost, tab+"/attach", link, headers).wantStatus(t, http.StatusOK)
	if rows := relationRows(t, browser, tab); len(rows) != 1 || rows[0].Values["name"] != other.Name {
		t.Fatalf("related products: %+v", rows)
	}
	browser.send(http.MethodDelete, fmt.Sprintf("%s/records/%d", tab, other.ID), "", headers).wantStatus(t, http.StatusOK)
}

func checkStoreTrash(t *testing.T, browser starterBrowser, headers http.Header, record, stores string) {
	t.Helper()
	browser.send(http.MethodDelete, record, `{"revision":"1"}`, headers).wantStatus(t, http.StatusConflict)
	browser.send(http.MethodDelete, record, `{"revision":"2"}`, headers).wantStatus(t, http.StatusOK)
	browser.get(record+"/edit").wantStatus(t, http.StatusNotFound)
	if len(relationRows(t, browser, stores)) != 0 || len(relationRows(t, browser, stores+"/candidates?filter.search=Outlet")) != 0 {
		t.Fatal("trashed store displayed in a relation or offered for attachment")
	}
	const query = "/admin/demo-products?filter.stores.name=Outlet+East"
	if len(catalogResult(t, browser.get(query))) != 0 {
		t.Fatal("a trashed store matched the product filter")
	}
	browser.send(http.MethodPatch, record+"/restore", `{"revision":"3"}`, headers).wantStatus(t, http.StatusOK)
	if rows := relationRows(t, browser, stores); len(rows) != 1 || rows[0].Values["name"] != "Outlet East" {
		t.Fatalf("restoring a store lost its product links: %+v", rows)
	}
	if len(catalogResult(t, browser.get(query))) != 1 {
		t.Fatal("restored store did not match the product filter")
	}
}

func checkStoreAssignment(
	t *testing.T, setup *laraveltest.Client, browser starterBrowser, headers http.Header, store models.DemoStore,
) {
	t.Helper()
	ctx := setup.Context()
	// Simulate data left by an earlier installation of the optional host profile module.
	if err := migrations.AdminProfile().Run(ctx); err != nil {
		t.Fatal(err)
	}
	user := models.User{Email: "store-test@example.test", Admin: true, TeamID: 1}
	if err := model.Create(ctx, &user); err != nil {
		t.Fatal(err)
	}
	profile := models.AdminProfile{StoreID: store.ID, UserID: user.ID, Title: "Manager", Revision: 1}
	if err := model.Create(ctx, &profile); err != nil {
		t.Fatal(err)
	}
	record := fmt.Sprintf("%s/%d", storesPath, store.ID)
	browser.send(http.MethodDelete, record, `{"revision":"4"}`, headers).wantStatus(t, http.StatusUnprocessableEntity)
	current, err := model.Find[models.DemoStore](ctx, store.ID)
	if err != nil || current.DeletedAt != nil || current.Revision != store.Revision {
		t.Fatalf("assigned store moved to the trash: %+v, %v", current, err)
	}
}

func TestHostCatalogRelationsAreReadOnlyAndOptional(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		t.Run(fmt.Sprintf("enabled=%t", enabled), func(t *testing.T) {
			env := databaseEnv(t, "sqlite", "memory").With(map[string]string{
				"FLINT_DEMO_CATALOG": strconv.FormatBool(enabled), "FLINT_BASE_PATH": "/office",
			})
			app := laraveltest.New(t, bootstrap.Options(env))
			app.Command("migrate --force").AssertSuccessful()
			app.Command("db:seed demo-catalog --force").AssertSuccessful()
			user := models.User{ID: 1, Email: "staff@example.test", Admin: true}
			staff := app.ActingAs(&user)
			const stores = "/office/demo-stores"
			const related = "/office/demo-sellers/1/relations/products"
			const orders = "/office/demo-orders"
			const sellerOrders = "/office/demo-sellers/1/relations/orders"
			staff.PostJSON(orders+"/1/actions/confirm", orderCommand("1", nil)).AssertStatus(http.StatusNotFound)
			staff.PostJSON(orders+"/bulk-actions/confirm", map[string]any{}).AssertStatus(http.StatusNotFound)
			staff.PostJSON("/office/demo-products/import/preview", map[string]any{}).AssertStatus(http.StatusNotFound)
			if !enabled {
				staff.Get("/office").AssertOK().
					AssertProp("dashboardWidgets.0.key", "category-activity").
					AssertProp("dashboardWidgets.1.key", "category-state").
					AssertProp("dashboardWidgets.2.key", "quick-actions").
					AssertProp("dashboardWidgets.2.items.0.url", "/office/categories/create").
					AssertPropMissing("dashboardWidgets.2.items.1").
					AssertPropMissing("dashboardWidgets.3")
				for _, path := range []string{stores, "/office/demo-products", "/office/demo-sellers", related, orders, sellerOrders} {
					staff.Get(path).AssertStatus(http.StatusNotFound)
				}
				if n, err := model.Query[models.DemoStore]().Count(app.Context()); err != nil || n != 2 {
					t.Fatalf("disabling the catalogue lost stores: %d, %v", n, err)
				}
				if n, err := model.Query[models.DemoOrderItem]().Count(app.Context()); err != nil || n != 2 {
					t.Fatalf("disabling the catalogue lost order items: %d, %v", n, err)
				}
				return
			}
			staff.Get("/office/demo-products").AssertOK().AssertPropMissing("importPreviewUrl").
				AssertProp("resource.presentation.grid.emptyState.text", "No products to show yet").
				AssertProp("resource.presentation.grid.emptyState.translations.ru", "Пока нет доступных товаров").
				AssertProp("resource.presentation.grid.views.0.id", "by-name").
				AssertProp("resource.presentation.grid.views.0.layout.density", "compact")
			staff.Get(orders).AssertOK().AssertProp("total", 1).AssertPropMissing("rows.0.editUrl").
				AssertPropMissing("recordActions").AssertPropMissing("rows.0.recordActions")
			staff.GetJSON(sellerOrders).AssertOK().AssertJSONPath("total", 1)
			staff.GetJSON(orders+"/1/repeater").AssertOK().AssertJSONPath("rows.items.0.values.product", "Desk Mat")
			staff.Get(orders + "/1/edit").AssertStatus(http.StatusForbidden)
			staff.PostJSON(orders+"/create/preview", changes("", map[string]any{})).AssertStatus(http.StatusForbidden)
			if _, err := db.Exec(app.Context(), "UPDATE demo_orders SET deleted_at = CURRENT_TIMESTAMP WHERE id = 1"); err != nil {
				t.Fatal(err)
			}
			staff.Get(orders).AssertOK().AssertProp("total", 0)
			staff.GetJSON(orders + "/1/repeater").AssertStatus(http.StatusNotFound)
			staff.Get(stores).AssertOK().AssertProp("total", 2).AssertPropMissing("rows.0.editUrl")
			staff.GetJSON(related).AssertOK().AssertJSONPath("total", 3)
			staff.Get(stores + "/1/edit").AssertStatus(http.StatusForbidden)
			staff.PostJSON(related+"/records", changes("", map[string]any{"name": "New"})).AssertStatus(http.StatusForbidden)
		})
	}
}
