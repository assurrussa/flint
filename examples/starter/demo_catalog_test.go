package main_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/bootstrap"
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
	browser.get("/admin/demo-products/create").wantStatus(t, http.StatusForbidden)
}
