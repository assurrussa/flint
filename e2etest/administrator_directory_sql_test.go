package e2etest_test

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/adminauth"
)

func TestAdministratorDirectoryDatabases(t *testing.T) {
	t.Parallel()
	for _, target := range []struct {
		dialect string
		driver  db.Driver
		env     string
	}{
		{"sqlite", nil, ""},
		{"postgres", postgres.Driver, "FLINT_TEST_DIRECTORY_POSTGRES_URL"},
		{"mysql", mysql.Driver, "FLINT_TEST_DIRECTORY_MYSQL_URL"},
	} {
		t.Run(target.dialect, func(t *testing.T) {
			t.Parallel()
			dsn := ""
			if target.env != "" {
				dsn = os.Getenv(target.env)
				if dsn == "" {
					t.Skip("set " + target.env + " to a disposable empty database")
				}
			}
			checkAdministratorDirectorySQL(t, target.driver, dsn)
		})
	}
}

func checkAdministratorDirectorySQL(t *testing.T, driver db.Driver, dsn string) {
	t.Helper()
	panel := flint.New(flint.Config{BasePath: "/panel"},
		adminauth.Module(),
		access.Module(access.Config{Administrators: true}),
	)
	options := appearanceAppOptions(t, panel, "dir_sql_")
	env := map[string]string{
		"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4", "SESSION_DRIVER": "cookie",
	}
	if dsn == "" {
		env["DATABASE_URL"] = "sqlite:" + filepath.Join(t.TempDir(), "directory.sqlite")
	} else {
		options.Drivers = []db.Driver{driver}
		env["DATABASE_URL"] = dsn
	}
	app := laraveltest.New(t, options, laraveltest.Env(env))
	app.Command("migrate --force").AssertSuccessful()
	app.Command("flint:admin:create "+recoveryEmail,
		laraveltest.Answer("Administrator password", recoveryPassword),
		laraveltest.Answer("Repeat the administrator password", recoveryPassword),
	).AssertSuccessful()
	ctx := app.Context()
	accounts := db.Table("dir_sql_admin_accounts")
	for i := range 26 {
		if err := accounts.Insert(ctx, db.Values{
			"email":         fmt.Sprintf("directory-fixture-%02d@example.test", i),
			"password_hash": "non-authenticating-test-row",
			"display_name":  fmt.Sprintf("Test account %02d", i),
		}); err != nil {
			t.Fatal(err)
		}
	}
	startInvitationTestAccess(t, ctx, panel)

	client := app.Client.WithoutRedirects()
	const path = "/panel/access/administrators"
	sendAdminCookieRequest(t, client, http.MethodGet, path+"?page=2", nil).AssertStatus(http.StatusFound)
	owner := signInForInvitation(t, client, recoveryEmail, recoveryPassword)

	for _, invalid := range []string{"?page=0", "?page=1&page=2", "?filter.search=%zz", "?filter.other=value"} {
		sendAdminCookieRequest(t, client, http.MethodGet, path+invalid, nil, owner).AssertStatus(http.StatusBadRequest)
	}

	sendAdminCookieRequest(t, client, http.MethodGet, path+"?page=2", nil, owner).AssertOK().
		AssertInertia("Flint/Access/AdministratorGrid").
		AssertProp("page", 2).AssertProp("total", 27).AssertPropMissing("rows.2")

	sendAdminCookieRequest(t, client, http.MethodGet, path+"?filter.search=TEST+ACCOUNT&unrelated=hidden", nil, owner).AssertOK().
		AssertProp("gridPager.next", path+"?filter.search=TEST+ACCOUNT&page=2")

	sendAdminCookieRequest(t, client, http.MethodGet, path+"?filter.search=TEST+ACCOUNT&page=3", nil, owner).AssertOK().
		AssertProp("gridPager.refresh", path+"?filter.search=TEST+ACCOUNT&page=2").AssertPropMissing("rows.0")

	filtered := sendAdminCookieRequest(t, client, http.MethodGet, path+"?filter.search=TEST+ACCOUNT+25", nil, owner).AssertOK().
		AssertProp("total", 1).
		AssertProp("rows.0.values.email", "directory-fixture-25@example.test").
		AssertPropMissing("rows.0.values.password_hash")
	if filtered.Prop[string]("rows.0.id") == "" {
		t.Fatal("missing administrator row id")
	}

	for _, term := range []string{"%25", "_", "%21"} {
		sendAdminCookieRequest(t, client, http.MethodGet, path+"?filter.search="+term, nil, owner).AssertOK().
			AssertProp("total", 0).AssertPropMissing("rows.0")
	}
}
