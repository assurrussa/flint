package main_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/bootstrap"
)

func TestAdministratorDirectoryFiltersAndPaginatesOnTheServer(t *testing.T) {
	for _, target := range []struct{ dialect, env string }{
		{"sqlite", ""},
		{"postgres", "FLINT_TEST_DIRECTORY_POSTGRES_URL"},
		{"mysql", "FLINT_TEST_DIRECTORY_MYSQL_URL"},
	} {
		t.Run(target.dialect, func(t *testing.T) {
			dsn := "sqlite:" + filepath.Join(t.TempDir(), "directory.sqlite")
			if target.env != "" {
				dsn = os.Getenv(target.env)
				if dsn == "" {
					t.Skip("set " + target.env + " to a disposable empty database")
				}
			}
			exerciseAdministratorDirectory(t, dsn)
		})
	}
}

func exerciseAdministratorDirectory(t *testing.T, dsn string) {
	t.Helper()
	options := bootstrap.Options(config.NewEnv(map[string]string{
		"APP_ENV": "testing", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "APP_URL": "http://127.0.0.1",
		"DATABASE_URL": dsn, "SESSION_DRIVER": "cookie", "FLINT_BASE_PATH": "/panel",
		"FLINT_INDEPENDENT_AUTH": "true", "FLINT_ACCESS": "true", "FLINT_ACCESS_DIRECTORY": "true",
	}))
	setup := laraveltest.New(t, options)
	setup.Command("migrate --force").AssertSuccessful()
	setup.Command("flint:admin:create "+independentEmail,
		laraveltest.Answer("Administrator password", independentSecret),
		laraveltest.Answer("Repeat the administrator password", independentSecret),
	).AssertSuccessful()
	ctx := setup.Context()
	accounts := db.Table("flint_admin_accounts")
	for i := range 26 {
		if err := accounts.Insert(ctx, db.Values{
			"email":         fmt.Sprintf("directory-fixture-%02d@example.test", i),
			"password_hash": "non-authenticating-test-row", "display_name": fmt.Sprintf("Test account %02d", i),
		}); err != nil {
			t.Fatal(err)
		}
	}

	panel, ok := options.Packages[0].(*flint.Panel)
	if !ok {
		t.Fatal("starter did not register its Flint panel")
	}
	browser := openStarterBrowser(t, options, panel)
	const path = "/panel/access/administrators"
	browser.get(path+"?page=2").wantStatus(t, http.StatusFound)
	const login = "/panel/login"
	signIn := browser.get(login)
	signIn.wantStatus(t, http.StatusOK)
	response := browser.postForm(login, map[string][]string{
		"_token": {formToken(t, signIn.body)}, "email": {independentEmail}, "password": {independentSecret},
	})
	response.wantRedirect(t, "/panel")
	for _, invalid := range []string{"?page=0", "?page=1&page=2", "?filter.search=%zz", "?filter.other=value"} {
		browser.get(path+invalid).wantStatus(t, http.StatusBadRequest)
	}

	type listPage struct {
		Component string `json:"component"`
		Props     struct {
			Page  int `json:"page"`
			Total int `json:"total"`
			Pager struct {
				Next     string `json:"next"`
				Previous string `json:"previous"`
				Refresh  string `json:"refresh"`
			} `json:"gridPager"`
			Rows []struct {
				ID     string            `json:"id"`
				Values map[string]string `json:"values"`
			} `json:"rows"`
		} `json:"props"`
	}
	read := func(query string) listPage {
		t.Helper()
		r := browser.get(path + query)
		r.wantStatus(t, http.StatusOK)
		var page listPage
		match := initialPagePattern.FindStringSubmatch(r.body)
		if len(match) != 2 {
			t.Fatal("response lacks the initial Inertia page")
		}
		if err := json.Unmarshal([]byte(match[1]), &page); err != nil {
			t.Fatal(err)
		}
		if page.Component != "Flint/Access/AdministratorGrid" {
			t.Fatalf("directory did not select the advertised DataGrid page: %s", page.Component)
		}
		return page
	}

	paged := read("?page=2")
	if paged.Props.Page != 2 || paged.Props.Total != 27 || len(paged.Props.Rows) != 2 {
		t.Fatalf("second page incorrect: %+v", paged.Props)
	}
	firstSearchPage := read("?filter.search=TEST+ACCOUNT&unrelated=hidden")
	if firstSearchPage.Props.Pager.Next != path+"?filter.search=TEST+ACCOUNT&page=2" {
		t.Fatalf("filtered link did not retain the search and configured panel path: %+v", firstSearchPage.Props.Pager)
	}
	lastSearchPage := read("?filter.search=TEST+ACCOUNT&page=3")
	if len(lastSearchPage.Props.Rows) != 0 || lastSearchPage.Props.Pager.Refresh != path+"?filter.search=TEST+ACCOUNT&page=2" {
		t.Fatalf("missing recovery link for an exhausted page: %+v", lastSearchPage.Props)
	}
	filtered := read("?filter.search=TEST+ACCOUNT+25")
	if filtered.Props.Total != 1 || len(filtered.Props.Rows) != 1 ||
		filtered.Props.Rows[0].Values["email"] != "directory-fixture-25@example.test" {
		t.Fatalf("display name search incorrect: %+v", filtered.Props)
	}
	for _, term := range []string{"%25", "_", "%21"} {
		if actual := read("?filter.search=" + term); actual.Props.Total != 0 || len(actual.Props.Rows) != 0 {
			t.Fatalf("literal search %q expanded to unrelated accounts", term)
		}
	}
	row := filtered.Props.Rows[0]
	if values := row.Values; len(values) != 6 || row.ID == "" || values["id"] != row.ID ||
		values["identity"] != "flint-admin/"+row.ID || values["password_hash"] != "" {
		t.Fatalf("directory projected unexpected fields: %v", values)
	}
}
