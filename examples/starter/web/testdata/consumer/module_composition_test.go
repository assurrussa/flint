package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"example.test/flint-consumer/database/seeders"
	"example.test/flint-consumer/models"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
)

func TestConsumerModuleCompositionHTTP(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres", "mysql"} {
		t.Run(engine, func(t *testing.T) {
			dsn := "sqlite:" + filepath.Join(t.TempDir(), "module-composition.sqlite")
			if engine != "sqlite" {
				key := "FLINT_TEST_MODULE_COMPOSITION_" + strings.ToUpper(engine) + "_DSN"
				dsn = os.Getenv(key)
				if dsn == "" {
					t.Skipf("%s requires a fresh disposable database", key)
				}
			}
			checkCompositionHTTP(t, dsn)
		})
	}
}

func checkCompositionHTTP(t *testing.T, dsn string) {
	t.Helper()
	host, _ := compositionOptions(config.NewEnv(map[string]string{
		"APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "APP_ENV": "testing", "APP_URL": "http://example.test",
		"DATABASE_URL": dsn, "SESSION_DRIVER": "memory",
	}))
	client := laraveltest.New(t, host)
	client.Command("migrate --force").AssertSuccessful()
	client.Command("db:seed --force").AssertSuccessful()
	client.Get("/healthz").AssertStatus(http.StatusNoContent)
	ctx := client.Context()
	foreign := models.Category{TeamID: 2, Name: "Confidential locked change", Locked: true, Revision: 1}
	if err := model.Create(ctx, &foreign); err != nil {
		t.Fatal(err)
	}
	restricted, err := model.Query[models.Category]().WhereEq("team_id", int64(1)).WhereEq("locked", true).First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	edit := reviewPath + "/" + strconv.FormatInt(restricted.ID, 10)
	otherEdit := reviewPath + "/" + strconv.FormatInt(foreign.ID, 10)
	owner := model.Query[models.User]().WhereEq("email", seeders.DemoEmail)
	user, err := owner.First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	editor, err := model.Query[models.User]().WhereEq("email", "editor@example.test").First(ctx)
	if err != nil {
		t.Fatal(err)
	}

	client.WithoutRedirects().Get(reviewPath).AssertRedirect("/login")
	allowed := client.ActingAs(&user)
	denied := client.ActingAs(&editor)
	allowed.Get(compositionBase).AssertOK().AssertProp("resources.0.title", "Owner review inbox")
	denied.Get(compositionBase).AssertOK().AssertPropMissing("resources.0")
	settings := compositionBase + "/settings/interface"
	allowed.Get(settings).AssertOK().AssertSee("Catalog access review")
	denied.Get(settings).AssertOK().AssertDontSee("Catalog access review")
	// Only the browser fixture installs the extension with notes and the approval action.
	allowed.Get(reviewPath).AssertOK().AssertProp("rows.0.values.name", "Restricted").AssertPropMissing("rows.1").
		AssertPropMissing("rows.0.values.description").AssertPropMissing("rows.0.rowActions")
	denied.Get(reviewPath).AssertStatus(http.StatusForbidden)
	denied.Get(edit + "/edit").AssertStatus(http.StatusForbidden)
	allowed.Get(otherEdit + "/edit").AssertStatus(http.StatusNotFound)
	patch := map[string]any{"revision": strconv.FormatInt(restricted.Revision, 10), "values": map[string]bool{"enabled": true}}
	allowed.PatchJSON(otherEdit, patch).AssertStatus(http.StatusNotFound)
	denied.PatchJSON(edit, patch).AssertStatus(http.StatusForbidden)
	allowed.PatchJSON(edit, patch).AssertOK()
	saved, err := model.Find[models.Category](ctx, restricted.ID)
	if err != nil || !saved.Enabled || saved.Revision <= restricted.Revision {
		t.Fatalf("approval was not persisted to the host model: %+v (%v)", saved, err)
	}
	unchanged, err := model.Find[models.Category](ctx, foreign.ID)
	if err != nil || unchanged.Enabled || unchanged.Revision != foreign.Revision {
		t.Fatalf("other team's locked record was changed: %+v (%v)", unchanged, err)
	}
}
