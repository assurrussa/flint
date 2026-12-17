package main_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/examples/starter/bootstrap"
	"github.com/assurrussa/flint/examples/starter/database/migrations"
	"github.com/assurrussa/flint/examples/starter/models"
)

func TestStarterDemoCatalogDatabases(t *testing.T) {
	for _, engine := range []string{"SQLITE", "POSTGRES", "MYSQL"} {
		t.Run(engine, func(t *testing.T) {
			dsn := "sqlite:" + filepath.Join(t.TempDir(), "catalog.sqlite")
			if engine != "SQLITE" {
				dsn = os.Getenv("FLINT_TEST_STARTER_CATALOG_" + engine + "_URL")
				if dsn == "" {
					t.Skip("set a dedicated disposable database URL")
				}
			}
			checkStarterDemoCatalog(t, dsn)
		})
	}
}

func checkStarterDemoCatalog(t *testing.T, dsn string) {
	t.Helper()
	options, panel := bootstrap.Build(config.NewEnv(map[string]string{
		"APP_ENV": "testing", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "APP_URL": "http://127.0.0.1",
		"APP_BASE_PATH": t.TempDir(), "BCRYPT_ROUNDS": "4", "FLINT_DEMO_PRODUCT_UPLOADS": "true",
		"DATABASE_URL": dsn, "SESSION_DRIVER": "cookie", "FLINT_INDEPENDENT_AUTH": "true",
	}), bootstrap.DemoVideo{})
	// This is the store schema used before the resource gained its own CRUD.
	upgrade := slices.IndexFunc(migrations.All, func(m db.Migration) bool {
		return m.Name == "2026_12_12_150000_add_demo_store_lifecycle"
	})
	if upgrade < 0 {
		t.Fatal("the store lifecycle migration is missing")
	}
	legacy := laraveltest.New(t, laravel.Options{
		Env: options.Env, Drivers: options.Drivers, Migrations: slices.Clone(migrations.All[:upgrade]),
	})
	legacy.Command("migrate --force").AssertSuccessful()
	for _, statement := range []string{
		"INSERT INTO demo_stores (id, name) VALUES (11, 'Riverside')",
		"INSERT INTO demo_sellers (id, name) VALUES (11, 'Original seller')",
		"INSERT INTO demo_products (id, name, seller_id) VALUES (11, 'Original product', 11)",
	} {
		if _, err := db.Exec(legacy.Context(), statement); err != nil {
			t.Fatal(err)
		}
	}
	createLegacyOrder(t, options)
	checkLegacySKUs(t, legacy)
	setup := laraveltest.New(t, options)
	setup.Command("migrate --force").AssertSuccessful()
	setup.Command("migrate --force").AssertSuccessful()
	checkLegacyOrder(t, setup)
	checkMigratedSKUs(t, setup)
	if store, err := model.Find[models.DemoStore](setup.Context(), 11); err != nil ||
		store.Name != "Riverside" || store.Revision != 1 || store.DeletedAt != nil {
		t.Fatalf("existing store after upgrade: %+v, %v", store, err)
	}
	if seller, err := model.Find[models.DemoSeller](setup.Context(), 11); err != nil ||
		seller.Name != "Original seller" || seller.Slug != nil || seller.Revision != 1 {
		t.Fatalf("existing seller after upgrade: %+v, %v", seller, err)
	}
	if product, err := model.Find[models.DemoProduct](setup.Context(), 11); err != nil ||
		product.SellerID != 11 || product.Price != 0 || product.Revision != 1 {
		t.Fatalf("existing product after upgrade: %+v, %v", product, err)
	}
	setup.Command("db:seed demo-catalog").AssertSuccessful()
	setup.Command("db:seed demo-catalog").AssertSuccessful()
	setup.Command("flint:admin:create "+independentEmail,
		laraveltest.Answer("Administrator password", independentSecret),
		laraveltest.Answer("Repeat the administrator password", independentSecret),
	).AssertSuccessful()
	browser := openStarterBrowser(t, options, panel)
	browser.get("/admin/demo-products").wantRedirect(t, adminLoginPath+"?return_to=%2Fadmin%2Fdemo-products")
	browser.loginAdmin("")
	// Two active legacy products, the case-variant SKU and three seeded products. Retired stock is in the trash.
	checkProductMetric(t, browser, "6")
	products := browser.get("/admin/demo-products")
	products.wantStatus(t, http.StatusOK)
	for _, value := range []string{"Signal Lamp", "Northwind Works", "DEMO-LAMP", "Riverside", "Hilltop", "Desk Mat", "Cable Clip"} {
		if !strings.Contains(products.body, value) {
			t.Fatalf("catalog did not project %s", value)
		}
	}
	sellers := browser.get("/admin/demo-sellers")
	sellers.wantStatus(t, http.StatusOK)
	if !strings.Contains(sellers.body, "Signal Lamp") {
		t.Fatal("seller resource did not project its products")
	}
	checkDemoCatalogSearch(t, browser)
	const path = "/admin/demo-products"
	create := browser.get(path + "/create")
	create.wantStatus(t, http.StatusOK)
	seller, err := model.Query[models.DemoSeller]().WhereEq("name", "Northwind Works").First(setup.Context())
	if err != nil {
		t.Fatal(err)
	}
	h := http.Header{
		"Content-Type": {"application/json"}, "Accept": {"application/json"},
	}
	h.Set("X-CSRF-Token", csrfMeta(t, create.body))
	payload := fmt.Sprintf(`{"values":{"name":"Fixture product","seller":"%d"}}`, seller.ID)
	browser.send(http.MethodPost, path, payload, h).wantStatus(t, http.StatusOK)
	checkProductMetric(t, browser, "7")
	product, err := model.Query[models.DemoProduct]().WhereEq("name", "Fixture product").First(setup.Context())
	if err != nil {
		t.Fatal(err)
	}
	record := fmt.Sprintf("%s/%d", path, product.ID)
	browser.send(http.MethodPatch, record, `{"revision":"1","values":{"name":"Renamed fixture product"}}`, h).
		wantStatus(t, http.StatusOK)
	browser.send(http.MethodDelete, record, `{"revision":"1"}`, h).wantStatus(t, http.StatusConflict)
	browser.send(http.MethodDelete, record, `{"revision":"2"}`, h).wantStatus(t, http.StatusOK)
	checkProductMetric(t, browser, "6")
	browser.get(record+"/edit").wantStatus(t, http.StatusNotFound)
	browser.send(http.MethodPatch, record+"/restore", `{"revision":"3"}`, h).wantStatus(t, http.StatusOK)
	checkProductMetric(t, browser, "7")
	browser.get(record+"/edit").wantStatus(t, http.StatusOK)
	checkDemoCollections(t, setup, browser, h, seller)
	checkSellerProducts(t, setup, browser, h, seller)
	checkStoreRelations(t, setup, browser, h, product)
	checkDemoOrders(t, setup, browser, h, seller)
	checkDemoProductImport(t, setup, browser, h.Get("X-CSRF-Token"))
	checkProductSKUWrites(t, setup, browser, h, seller)
	checkProductApply(t, setup, browser, h.Get("X-CSRF-Token"), seller.ID)
	checkSellerSlugs(t, setup, browser, h)
}

func checkProductMetric(t *testing.T, browser starterBrowser, want string) {
	t.Helper()
	var page struct {
		Props struct {
			Widgets []struct {
				Key   string `json:"key"`
				Value string `json:"value"`
				Items []struct {
					URL string `json:"url"`
				} `json:"items"`
			} `json:"dashboardWidgets"`
		} `json:"props"`
	}
	readCatalogPage(t, browser.get("/admin"), &page)
	widgets := page.Props.Widgets
	if len(widgets) != 4 || widgets[0].Key != "product-count" || widgets[0].Value != want ||
		widgets[1].Key != "order-count" || widgets[1].Value != "1" ||
		widgets[2].Key != "file-count" || widgets[2].Value != "0" || widgets[3].Key != "quick-actions" {
		t.Fatalf("expected %s active products and quick actions, got %+v", want, widgets)
	}
	actions := widgets[3].Items
	if len(actions) != 3 || actions[0].URL != "/admin/demo-products/create" ||
		actions[1].URL != "/admin/demo-sellers/create" || actions[2].URL != "/admin/demo-messages/create" {
		t.Fatalf("unexpected independent owner shortcuts: %+v", actions)
	}
}

func checkDemoCatalogSearch(t *testing.T, browser starterBrowser) {
	t.Helper()
	const catalog = "/admin/demo-products"
	for _, query := range []string{"?filter.search=Riverside", "?filter.stores.name=Riverside", "?filter.search=DEMO-LAMP"} {
		page := browser.get(catalog + query)
		page.wantStatus(t, http.StatusOK)
		rows := catalogResult(t, page)
		if len(rows) != 1 || rows[0].Values["name"] != "Signal Lamp" {
			t.Fatalf("expected only Signal Lamp for %s, got %+v", query, rows)
		}
	}

	missing := browser.get(catalog + "?filter.search=Riverside&filter.stores.name=Missing")
	missing.wantStatus(t, http.StatusOK)
	if len(catalogResult(t, missing)) != 0 {
		t.Fatal("general search bypassed the exact relation filter")
	}
	browser.get(catalog+"?filter.unknown.name=Riverside").wantStatus(t, http.StatusBadRequest)
}

type catalogSearchRow struct {
	Values map[string]any `json:"values"`
}

func catalogResult(t *testing.T, response starterResponse) []catalogSearchRow {
	t.Helper()
	var page struct {
		Props struct {
			Rows []catalogSearchRow `json:"rows"`
		} `json:"props"`
	}
	readCatalogPage(t, response, &page)
	return page.Props.Rows
}

func readCatalogPage(t *testing.T, response starterResponse, page any) {
	t.Helper()
	response.wantStatus(t, http.StatusOK)
	match := initialPagePattern.FindStringSubmatch(response.body)
	if len(match) != 2 {
		t.Fatal("response did not contain the initial Inertia page")
	}
	if err := json.Unmarshal([]byte(match[1]), page); err != nil {
		t.Fatal(err)
	}
}
