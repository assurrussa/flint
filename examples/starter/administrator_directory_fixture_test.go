package main_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint/examples/starter/bootstrap"
)

func TestSeedAdministratorDirectoryBrowserFixture(t *testing.T) {
	dir := os.Getenv("FLINT_TEST_DIRECTORY_FIXTURE")
	if dir == "" {
		t.Skip("only used by the disposable browser harness")
	}
	if !filepath.IsAbs(dir) || !strings.HasPrefix(filepath.Base(dir), "flint-browser.") {
		t.Fatal("directory fixture requires a disposable browser directory")
	}
	app := laraveltest.New(t, bootstrap.Options(config.NewEnv(map[string]string{
		"APP_ENV": "testing", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "APP_URL": "http://127.0.0.1",
		"DATABASE_URL":           "sqlite:" + filepath.Join(dir, "starter.sqlite"),
		"FLINT_INDEPENDENT_AUTH": "true", "FLINT_ACCESS": "true", "FLINT_ACCESS_DIRECTORY": "true",
	})))
	const password = "directory-fixture-password"
	for _, email := range []string{"directory-owner@example.test", "directory-member@example.test"} {
		app.Command("flint:admin:create "+email,
			laraveltest.Answer("Administrator password", password),
			laraveltest.Answer("Repeat the administrator password", password),
		).AssertSuccessful()
	}
}
