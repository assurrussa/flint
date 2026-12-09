package main_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/bootstrap"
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
	options := bootstrap.Options(config.NewEnv(map[string]string{
		"APP_ENV": "testing", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "APP_URL": "http://127.0.0.1",
		"DATABASE_URL": dsn, "SESSION_DRIVER": "cookie", "FLINT_INDEPENDENT_AUTH": "true",
	}))
	setup := laraveltest.New(t, options)
	setup.Command("migrate --force").AssertSuccessful()
	setup.Command("migrate --force").AssertSuccessful()
	setup.Command("db:seed demo-catalog").AssertSuccessful()
	setup.Command("db:seed demo-catalog").AssertSuccessful()
	setup.Command("flint:admin:create "+independentEmail,
		laraveltest.Answer("Administrator password", independentSecret),
		laraveltest.Answer("Repeat the administrator password", independentSecret),
	).AssertSuccessful()
	panel, ok := options.Packages[0].(*flint.Panel)
	if !ok {
		t.Fatal("starter did not register its Flint panel")
	}
	browser := openStarterBrowser(t, options, panel)
	browser.get("/admin/demo-products").wantRedirect(t, adminLoginPath+"?return_to=%2Fadmin%2Fdemo-products")
	browser.loginAdmin("")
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
		"X-CSRF-TOKEN": {csrfMeta(t, create.body)},
	}
	payload := fmt.Sprintf(`{"values":{"name":"Fixture product","seller":"%d"}}`, seller.ID)
	browser.send(http.MethodPost, path, payload, h).wantStatus(t, http.StatusOK)
	product, err := model.Query[models.DemoProduct]().WhereEq("name", "Fixture product").First(setup.Context())
	if err != nil {
		t.Fatal(err)
	}
	record := fmt.Sprintf("%s/%d", path, product.ID)
	browser.send(http.MethodPatch, record, `{"revision":"1","values":{"name":"Renamed fixture product"}}`, h).
		wantStatus(t, http.StatusOK)
	browser.send(http.MethodDelete, record, `{"revision":"1"}`, h).wantStatus(t, http.StatusConflict)
	browser.send(http.MethodDelete, record, `{"revision":"2"}`, h).wantStatus(t, http.StatusOK)
	browser.get(record+"/edit").wantStatus(t, http.StatusNotFound)
	browser.send(http.MethodPatch, record+"/restore", `{"revision":"3"}`, h).wantStatus(t, http.StatusOK)
	browser.get(record+"/edit").wantStatus(t, http.StatusOK)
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
	match := initialPagePattern.FindStringSubmatch(response.body)
	if len(match) != 2 {
		t.Fatal("response did not contain the initial Inertia page")
	}
	var page struct {
		Props struct {
			Rows []catalogSearchRow `json:"rows"`
		} `json:"props"`
	}
	if err := json.Unmarshal([]byte(match[1]), &page); err != nil {
		t.Fatal(err)
	}
	return page.Props.Rows
}
