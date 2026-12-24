package main_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint/examples/starter/bootstrap"
)

func browserFixtureDSN(t *testing.T) string {
	t.Helper()
	key := os.Getenv("FLINT_TEST_SQL_FIXTURE")
	switch key {
	case "FLINT_TEST_SECTIONS_REACT_POSTGRES_URL", "FLINT_TEST_SECTIONS_VUE_POSTGRES_URL",
		"FLINT_TEST_SECTIONS_REACT_MYSQL_URL", "FLINT_TEST_SECTIONS_VUE_MYSQL_URL",
		"FLINT_TEST_ACTION_FORMS_REACT_POSTGRES_URL", "FLINT_TEST_ACTION_FORMS_VUE_POSTGRES_URL",
		"FLINT_TEST_ACTION_FORMS_REACT_MYSQL_URL", "FLINT_TEST_ACTION_FORMS_VUE_MYSQL_URL",
		"FLINT_TEST_BATCH_EDIT_REACT_POSTGRES_URL", "FLINT_TEST_BATCH_EDIT_VUE_POSTGRES_URL",
		"FLINT_TEST_BATCH_EDIT_REACT_MYSQL_URL", "FLINT_TEST_BATCH_EDIT_VUE_MYSQL_URL":
	default:
		t.Fatal("invalid SQL browser fixture")
	}
	dsn := os.Getenv(key)
	if dsn == "" || dsn != os.Getenv("DATABASE_URL") {
		t.Fatal("missing SQL browser fixture")
	}
	return dsn
}

// Reject nonempty targets before the browser harness runs any migrations or seeds.
func TestCheckBrowserDatabase(t *testing.T) {
	if os.Getenv("FLINT_TEST_CHECK_BROWSER_DB") != "1" {
		t.Skip("only used by the disposable SQL browser harness")
	}
	dsn := browserFixtureDSN(t)
	driver := postgres.Driver
	query := "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema NOT IN ('information_schema', 'pg_catalog')"
	if strings.HasPrefix(dsn, "mysql:") {
		driver = mysql.Driver
		query = "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE()"
	}
	conn, err := db.Open(db.Config{URL: dsn}, driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	count, err := db.SelectOne[int](conn.Context(t.Context()), query)
	if err != nil || count != 0 {
		t.Fatalf("browser tests require an empty database, found %d tables: %v", count, err)
	}
}

func TestSeedAdministratorDirectoryBrowserFixture(t *testing.T) {
	dir := os.Getenv("FLINT_TEST_DIRECTORY_FIXTURE")
	if dir == "" {
		t.Skip("only used by the disposable browser harness")
	}
	if !filepath.IsAbs(dir) || !strings.HasPrefix(filepath.Base(dir), "flint-browser.") {
		t.Fatal("directory fixture requires a disposable browser directory")
	}
	dsn := "sqlite:" + filepath.Join(dir, "starter.sqlite")
	if os.Getenv("FLINT_TEST_SQL_FIXTURE") != "" {
		dsn = browserFixtureDSN(t)
	}
	app := laraveltest.New(t, bootstrap.Options(config.NewEnv(map[string]string{
		"APP_ENV": "testing", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "APP_URL": "http://127.0.0.1",
		"BCRYPT_ROUNDS": "4", "DATABASE_URL": dsn,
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
