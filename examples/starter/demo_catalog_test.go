package main_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/bootstrap"
	"github.com/assurrussa/flint/examples/starter/database/migrations"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/internal/adminauth"
	panelmodel "github.com/assurrussa/flint/internal/panel"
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
		"FLINT_DEMO_VENUE_DRAFTS": "true",
		"DATABASE_URL":            dsn, "SESSION_DRIVER": "cookie", "FLINT_INDEPENDENT_AUTH": "true",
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
	checkVenueWizard(t, setup, browser, h, seller)
	checkDemoCollections(t, setup, browser, h, seller)
	checkClientCard(t, setup, browser, h)
	checkSellerProducts(t, setup, browser, h, seller)
	checkStoreRelations(t, setup, browser, h, product)
	checkDemoOrders(t, setup, browser, h, seller)
	checkDemoProductImport(t, setup, browser, h.Get("X-CSRF-Token"))
	checkProductSKUWrites(t, setup, browser, h, seller)
	checkProductApply(t, setup, browser, h.Get("X-CSRF-Token"), seller.ID)
	checkSellerSlugs(t, setup, browser, h)
}

type catalogWidget struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	Span  int    `json:"span"`
	Items []struct {
		URL     string            `json:"url"`
		Value   int64             `json:"value"`
		Label   string            `json:"label"`
		Detail  string            `json:"detail"`
		Details map[string]string `json:"details"`
	} `json:"items"`
}

func catalogWidgets(t *testing.T, browser starterBrowser) []catalogWidget {
	t.Helper()
	var page struct {
		Props struct {
			Widgets []catalogWidget `json:"dashboardWidgets"`
		} `json:"props"`
	}
	readCatalogPage(t, browser.get("/admin"), &page)
	return page.Props.Widgets
}

func checkProductMetric(t *testing.T, browser starterBrowser, want string) {
	t.Helper()
	widgets := catalogWidgets(t, browser)
	if len(widgets) != 7 || widgets[0].Key != "product-count" || widgets[0].Value != want ||
		widgets[1].Key != "order-count" || widgets[1].Value != "1" ||
		widgets[2].Key != "seller-count" || widgets[2].Value != "2" ||
		widgets[3].Key != "file-count" || widgets[3].Value != "0" ||
		widgets[4].Key != "quick-actions" || widgets[5].Key != "order-status" || widgets[6].Key != "recent-orders" {
		t.Fatalf("expected %s active products and quick actions, got %+v", want, widgets)
	}
	for i, span := range []int{3, 3, 3, 3, 6, 6, 12} {
		if widgets[i].Span != span {
			t.Fatalf("unexpected default span for %s: %d", widgets[i].Key, widgets[i].Span)
		}
	}
	statuses := widgets[5].Items
	if len(statuses) != 5 || statuses[0].URL != demoOrdersPath+"?filter.status=draft" || statuses[0].Value != 1 {
		t.Fatalf("expected one draft order: %+v", statuses)
	}
	actions := widgets[4].Items
	if len(actions) != 4 || actions[0].URL != "/admin/demo-products/create" ||
		actions[1].URL != "/admin/demo-sellers/create" || actions[2].URL != "/admin/demo-messages/create" ||
		actions[3].URL != demoOrdersPath+"/create" {
		t.Fatalf("unexpected independent owner shortcuts: %+v", actions)
	}
	recent := widgets[6].Items
	if len(recent) != 1 || recent[0].Detail != "3600.00 RUB" || recent[0].Details["ru"] != "3\u00a0600,00\u00a0₽" {
		t.Fatalf("expected the seeded order total: %+v", recent)
	}
}

func TestIndependentDashboard(t *testing.T) {
	for _, mode := range []string{"read-only", "catalog disabled", "messages disabled", "no grants"} {
		t.Run(mode, func(t *testing.T) {
			settings := map[string]string{
				"APP_ENV": "testing", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "APP_URL": "http://127.0.0.1",
				"APP_BASE_PATH": t.TempDir(), "BCRYPT_ROUNDS": "4", "SESSION_DRIVER": "cookie",
				"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "dashboard.sqlite"), "FLINT_INDEPENDENT_AUTH": "true",
			}
			switch mode {
			case "read-only":
				settings["FLINT_ACCESS"] = "false"
			case "catalog disabled":
				settings["FLINT_DEMO_CATALOG"] = "false"
			case "messages disabled":
				settings["FLINT_DEMO_MESSAGES"] = "false"
			}
			options, panel := bootstrap.Build(config.NewEnv(settings), bootstrap.DemoVideo{})
			app := laraveltest.New(t, options)
			app.Command("migrate --force").AssertSuccessful()
			if mode != "catalog disabled" {
				app.Command("db:seed demo-catalog").AssertSuccessful()
			}
			create := func(email string) {
				t.Helper()
				app.Command("flint:admin:create "+email,
					laraveltest.Answer("Administrator password", independentSecret),
					laraveltest.Answer("Repeat the administrator password", independentSecret)).AssertSuccessful()
			}
			email := independentEmail
			create(email)
			if mode == "no grants" {
				email = "no-catalog-access@example.test"
				create(email)
				addDashboardMember(t, app, panel, email)
			}
			var browser starterBrowser
			if mode == "read-only" {
				browser = openStarterBrowser(t, options)
			} else {
				browser = openStarterBrowser(t, options, panel)
			}
			login := browser.get(adminLoginPath)
			browser.postForm(adminLoginPath, url.Values{
				"email": {email}, "password": {independentSecret}, "_token": {formToken(t, login.body)},
			}).wantRedirect(t, "/admin")
			switch mode {
			case "messages disabled":
				checkOrderWidgets(t, app, browser)
			case "catalog disabled":
				widgets := catalogWidgets(t, browser)
				if len(widgets) != 2 || widgets[0].Key != "file-count" || widgets[1].Key != "quick-actions" ||
					len(widgets[1].Items) != 1 || widgets[1].Items[0].URL != "/admin/demo-messages/create" {
					t.Fatalf("unexpected widgets with catalog off: %+v", widgets)
				}
			case "no grants":
				browser.get(demoOrdersPath).wantStatus(t, http.StatusForbidden)
				fallthrough
			case "read-only":
				if widgets := catalogWidgets(t, browser); len(widgets) != 0 {
					t.Fatalf("ungranted widgets: %+v", widgets)
				}
			}
		})
	}
}

func addDashboardMember(t *testing.T, app *laraveltest.Client, panel *flint.Panel, email string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(app.Context(), 3*time.Second)
	defer cancel()
	if err := panel.Access().Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer panel.Access().Stop()
	if err := panel.Access().WaitReady(ctx); err != nil {
		t.Fatal(err)
	}
	principal := func(address string) flint.Principal {
		t.Helper()
		account, err := adminauth.FindEmail(ctx, address)
		if err != nil {
			t.Fatal(err)
		}
		return flint.Principal{Namespace: panelmodel.AdminNamespace, Subject: strconv.FormatInt(account.ID, 10)}
	}
	_, err := panel.Access().Change(flint.WithPrincipal(ctx, principal(independentEmail)), flint.AccessChange{
		Operation: flint.AccessAddMember, Principal: principal(email), ExpectedGeneration: panel.Access().Status().Generation,
	})
	if err != nil {
		t.Fatal(err)
	}
}

func checkOrderWidgets(t *testing.T, app *laraveltest.Client, browser starterBrowser) {
	t.Helper()
	seed, err := model.Query[models.DemoOrder]().First(app.Context())
	if err != nil {
		t.Fatal(err)
	}
	statuses := []string{
		models.OrderDraft, models.OrderConfirmed, models.OrderProcessing, models.OrderCompleted, models.OrderCancelled,
	}
	ids := make([]int64, len(statuses))
	ids[0] = seed.ID
	for i, status := range statuses[1:] {
		// The last kopeck would be lost if the widget rounded through float64.
		order := models.DemoOrder{
			Status: status, SellerID: seed.SellerID, Fulfillment: "pickup", Revision: 1, Total: 9_007_199_254_740_993,
		}
		if err := model.Create(app.Context(), &order); err != nil {
			t.Fatal(err)
		}
		ids[i+1] = order.ID
	}
	now := time.Now()
	trashed := models.DemoOrder{SellerID: seed.SellerID, Fulfillment: "pickup", Revision: 1, DeletedAt: &now}
	if err := model.Create(app.Context(), &trashed); err != nil {
		t.Fatal(err)
	}
	widgets := catalogWidgets(t, browser)
	if len(widgets) != 7 || widgets[1].Key != "order-count" || widgets[1].Value != "5" ||
		widgets[3].Key != "store-count" || widgets[3].Value != "2" || widgets[4].Key != "quick-actions" ||
		widgets[5].Key != "order-status" || len(widgets[5].Items) != 5 ||
		widgets[6].Key != "recent-orders" || len(widgets[6].Items) != 4 {
		t.Fatalf("unexpected dashboard without messages: %+v", widgets)
	}
	for i, status := range widgets[5].Items {
		rows := catalogResult(t, browser.get(status.URL))
		if status.Value != 1 || len(rows) != 1 || rows[0].ID != strconv.FormatInt(ids[i], 10) ||
			rows[0].Values["status"] != statuses[i] {
			t.Fatalf("expected %s order #%d at %s, got %+v", statuses[i], ids[i], status.URL, rows)
		}
	}
	for i, recent := range widgets[6].Items {
		if !strings.HasPrefix(recent.Label, fmt.Sprintf("#%d · ", ids[len(ids)-1-i])) ||
			recent.Detail != "90071992547409.93 RUB" || recent.Details["ru"] != "90\u00a0071\u00a0992\u00a0547\u00a0409,93\u00a0₽" {
			t.Fatalf("unexpected recent order: %+v", recent)
		}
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
	ID     string         `json:"id"`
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
