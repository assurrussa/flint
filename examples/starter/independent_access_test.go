package main_test

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/bootstrap"
)

// Use separate, empty fixture databases. This tests the starter's actual module list.
func TestIndependentStarterAccess(t *testing.T) {
	for _, tc := range []struct{ name, env string }{
		{"sqlite", ""},
		{"postgres", "FLINT_TEST_STARTER_ACCESS_POSTGRES_URL"},
		{"mysql", "FLINT_TEST_STARTER_ACCESS_MYSQL_URL"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			url := "sqlite:" + filepath.Join(t.TempDir(), "starter.sqlite")
			if tc.env != "" {
				url = os.Getenv(tc.env)
				if url == "" {
					t.Skip("set " + tc.env + " to a disposable empty database")
				}
			}
			options := bootstrap.Options(config.NewEnv(map[string]string{
				"APP_ENV": "testing", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "APP_URL": "http://127.0.0.1",
				"DATABASE_URL": url, "SESSION_DRIVER": "cookie",
				"FLINT_INDEPENDENT_AUTH": "true", "FLINT_ACCESS": "true",
				"FLINT_ACCESS_DIRECTORY": "false", "FLINT_ROLE_PREVIEW": "false",
			}))
			setup := laraveltest.New(t, options)
			setup.Command("migrate --force").AssertSuccessful()
			setup.Command("flint:admin:create "+independentEmail,
				laraveltest.Answer("Administrator password", independentSecret),
				laraveltest.Answer("Repeat the administrator password", independentSecret),
			).AssertSuccessful()
			panel, ok := options.Packages[0].(*flint.Panel)
			if !ok {
				t.Fatal("starter did not register its Flint panel")
			}
			browser := openStarterBrowser(t, options, panel)
			browser.get("/admin/access").wantRedirect(t, adminLoginPath+"?return_to=%2Fadmin%2Faccess")
			browser.loginAdmin("")
			browser.get("/admin/access").wantStatus(t, http.StatusOK)
			browser.get("/admin/access/administrators").wantStatus(t, http.StatusNotFound)
			browser.get("/admin/access/preview").wantStatus(t, http.StatusNotFound)
			browser.get("/admin/categories").wantStatus(t, http.StatusNotFound)
		})
	}
}
