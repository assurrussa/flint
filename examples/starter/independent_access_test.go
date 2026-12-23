package main_test

import (
	"net/http"
	"path/filepath"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint/examples/starter/bootstrap"
)

// This tests the starter's actual independent module list on SQLite.
func TestIndependentStarterAccess(t *testing.T) {
	t.Parallel()
	url := "sqlite:" + filepath.Join(t.TempDir(), "starter.sqlite")
	options, panel := bootstrap.Build(config.NewEnv(map[string]string{
		"APP_ENV": "testing", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "APP_URL": "http://127.0.0.1",
		"BCRYPT_ROUNDS": "4", "DATABASE_URL": url, "SESSION_DRIVER": "cookie",
		"FLINT_INDEPENDENT_AUTH": "true", "FLINT_ACCESS": "true",
		"FLINT_ACCESS_DIRECTORY": "false", "FLINT_ROLE_PREVIEW": "false",
	}), bootstrap.DemoVideo{})
	setup := laraveltest.New(t, options)
	setup.Command("migrate --force").AssertSuccessful()
	setup.Command("flint:admin:create "+independentEmail,
		laraveltest.Answer("Administrator password", independentSecret),
		laraveltest.Answer("Repeat the administrator password", independentSecret),
	).AssertSuccessful()
	browser := openStarterBrowser(t, options, panel)
	browser.get("/admin/access").wantRedirect(t, adminLoginPath+"?return_to=%2Fadmin%2Faccess")
	browser.loginAdmin("")
	browser.get("/admin/access").wantStatus(t, http.StatusOK)
	browser.get("/admin/access/administrators").wantStatus(t, http.StatusNotFound)
	browser.get("/admin/access/preview").wantStatus(t, http.StatusNotFound)
	browser.get("/admin/categories").wantStatus(t, http.StatusNotFound)
}
