package office_test

import (
	"errors"
	"net/http"
	"path/filepath"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/testdata/docs/office"
	"github.com/assurrussa/flint/inbox"
)

func TestOfficeFeedback(t *testing.T) {
	for _, client := range []flint.Client{flint.React, flint.Vue} {
		t.Run(string(client), func(t *testing.T) {
			env := config.NewEnv(map[string]string{
				"APP_ENV":      "testing",
				"APP_KEY":      crypt.GenerateKey(crypt.AES256CBC),
				"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "office.sqlite"),
			})
			recipient := flint.Principal{Namespace: "fixture", Subject: "employee"}
			start := func(enabled bool) (*laraveltest.Client, *flint.Panel) {
				posts := office.Posts(func(*web.Request) *web.Response { return web.NoContent() },
					func(*web.Request) error { return nil })
				modules := flint.Shell(posts)
				if enabled {
					modules = append(modules, inbox.Module())
				}
				panel := flint.New(officeConfig(client), modules...)
				app := laraveltest.New(t, laravel.Options{
					Env: env, Packages: []laravel.Package{panel}, Drivers: []db.Driver{sqlite.Driver},
				})
				app.Command("migrate --force").AssertSuccessful()
				return app, panel
			}
			const summary = "/office/notifications/summary"
			app, panel := start(true)
			app.Get("/office/posts/create").AssertOK().AssertProp("form.success", "Post created.")
			app.PostJSON("/office/posts", map[string]string{"title": "One"}).AssertStatus(http.StatusNoContent)
			app.GetJSON(summary).AssertOK().AssertJSONPath("unread", 0)
			for range 2 {
				if err := office.ExportReady(app.Context(), panel, recipient, "42"); err != nil {
					t.Fatal(err)
				}
			}
			app.GetJSON(summary).AssertOK().AssertJSONPath("unread", 1)
			offline, disabled := start(false)
			offline.Get("/office/posts").AssertOK().AssertPropMissing("notificationCenter")
			offline.GetJSON(summary).AssertStatus(http.StatusNotFound)
			if err := office.ExportReady(offline.Context(), disabled, recipient, "43"); !errors.Is(err, flint.ErrOperationUnavailable) {
				t.Fatalf("unexpected delivery result while disabled: %v", err)
			}
			restarted, _ := start(true)
			restarted.GetJSON(summary).AssertOK().AssertJSONPath("unread", 1)
			restarted.GetJSON("/office/notifications/items").AssertOK().AssertJSONPath("items.0.title", "Post export ready")
		})
	}
}
