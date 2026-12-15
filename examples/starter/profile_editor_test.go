package main_test

import (
	"context"
	"net/url"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint/examples/starter/bootstrap"
	"github.com/assurrussa/flint/examples/starter/models"
)

func TestStarterProfileEditor(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres", "mysql"} {
		t.Run(dialect, func(t *testing.T) {
			env := databaseEnv(t, dialect, "memory").With(map[string]string{
				"FLINT_DEMO_PROFILE_EDITOR": "true", "FLINT_BASE_PATH": "/office",
			})
			app := laraveltest.New(t, bootstrap.Options(env))
			app.Command("migrate --force").AssertSuccessful()
			user := models.User{ID: time.Now().UnixNano(), Admin: true, Email: "profile@example.test"}
			key := "laravel:" + user.AuthIdentifier()
			t.Cleanup(func() {
				_, err := db.Table("demo_profile_details").WhereEq("account_key", key).
					Delete(context.WithoutCancel(app.Context()))
				if err != nil {
					t.Error(err)
				}
			})
			const path = "/office/settings/profile"
			owner := app.ActingAs(&user).WithoutRedirects()
			page := owner.Get(path).AssertOK().AssertProp("profileForm.fields.1.value", "")
			token := page.Request.Session().Token()
			owner.Post(path, url.Values{
				"_token": {token}, "name": {"Alex"}, "patronymic": {"  Ivanovich  "}, "job_title": {"Editor"},
			}).AssertRedirect(path)
			owner.Get(path).AssertOK().AssertProp("profile.name", "Alex").AssertProp("profileForm.fields.1.value", "Ivanovich")
			owner.Post(path, url.Values{"_token": {token}, "patronymic": {""}}).AssertRedirect(path)
			owner.Get(path).AssertOK().AssertProp("profileForm.fields.1.value", "").
				AssertProp("profileForm.fields.2.value", "Editor").AssertProp("profile.name", "Alex")

			// Switch the extension off without migrating or changing the account.
			disabled := bootstrap.Options(env.With(map[string]string{"FLINT_DEMO_PROFILE_EDITOR": "false"}))
			laraveltest.New(t, disabled).ActingAs(&user).Get(path).AssertOK().AssertPropMissing("profileForm")
			stored, err := db.SelectOne[string](app.Context(), "SELECT job_title FROM demo_profile_details WHERE account_key = ?", key)
			if err != nil || stored != "Editor" {
				t.Fatalf("disabling the editor changed the stored title: %q, %v", stored, err)
			}
		})
	}
}
