package main_test

import (
	"fmt"
	"net/http"
	"strconv"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/examples/starter/bootstrap"
	"github.com/assurrussa/flint/examples/starter/database/seeders"
	"github.com/assurrussa/flint/examples/starter/models"
)

const adminProfilesURL = "/panel/admin-profiles"

func TestAdminProfileHostResource(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres", "mysql"} {
		t.Run(dialect, func(t *testing.T) {
			env := databaseOptions(t, dialect).Env.With(map[string]string{
				"FLINT_BASE_PATH": "/panel", "FLINT_DEMO_ADMIN_PROFILES": "true",
			})
			app := laraveltest.New(t, bootstrap.Options(env))
			app.Command("migrate --force").AssertSuccessful()
			app.Command("db:seed demo --force").AssertSuccessful()
			app.Command("db:seed demo-admin-profile --force").AssertSuccessful()
			checkAdminProfile(t, app)
		})
	}
}

func checkAdminProfile(t *testing.T, app *laraveltest.Client) {
	t.Helper()
	ctx := app.Context()
	owner, err := model.Query[models.User]().WhereEq("email", seeders.DemoEmail).First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	editor, err := model.Query[models.User]().WhereEq("email", "editor@example.test").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := model.Query[models.User]().WhereEq("email", "reader@example.test").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	profile, err := model.Query[models.AdminProfile]().WhereEq("user_id", editor.ID).First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	store, err := model.Query[models.DemoStore]().WhereEq("name", "Hilltop").First(ctx)
	if err != nil {
		t.Fatal(err)
	}

	recordURL := fmt.Sprintf("%s/%d", adminProfilesURL, profile.ID)
	rev := strconv.FormatInt(profile.Revision, 10)
	values := map[string]any{"store": strconv.FormatInt(store.ID, 10), "title": "Regional editor"}
	app.WithoutRedirects().Get(adminProfilesURL).AssertRedirect("/login")
	for _, user := range []*models.User{&editor, &reader} {
		denied := app.ActingAs(user)
		denied.Get(adminProfilesURL).AssertStatus(http.StatusForbidden)
		denied.Get(recordURL + "/edit").AssertStatus(http.StatusForbidden)
		denied.PatchJSON(recordURL, changes(rev, values)).AssertStatus(http.StatusForbidden)
	}
	manager := app.ActingAs(&owner)
	manager.Get(adminProfilesURL).AssertOK().AssertInertia("Flint/Resources/Index").
		AssertSee(editor.Email).AssertSee("Riverside").AssertDontSee(editor.Password)
	manager.Get(recordURL + "/edit").AssertOK().AssertInertia("Flint/Resources/Form").
		AssertSee("Catalog editor").AssertSee("Hilltop").AssertDontSee(editor.Password)
	manager.PostJSON(adminProfilesURL, changes("", values)).AssertStatus(http.StatusForbidden)
	manager.DeleteJSON(recordURL, changes(rev, nil)).AssertStatus(http.StatusForbidden)
	manager.PatchJSON(recordURL, changes(rev, map[string]any{"user_id": owner.ID})).
		AssertStatus(http.StatusUnprocessableEntity)
	manager.PatchJSON(recordURL, changes(rev, map[string]any{"store": "999999999"})).
		AssertStatus(http.StatusUnprocessableEntity)
	manager.WithHeader("X-Flint-Form", "1").WithHeader("X-Flint-Form-Id", "c0e3ee1b-60ba-4490-ae98-16a596984eb2").
		WithHeader("X-Inertia", "true").WithoutRedirects().
		PatchJSON(recordURL, changes(rev, values)).AssertStatus(http.StatusSeeOther).AssertRedirect(adminProfilesURL)
	manager.Get(recordURL + "/edit").AssertOK().AssertInertia("Flint/Resources/Form").AssertSee("Regional editor")
	manager.PatchJSON(recordURL, changes(rev, map[string]any{"title": "Stale"})).AssertStatus(http.StatusConflict)

	// A repeated seed must leave this profile alone even if the original store was trashed.
	originalStore := db.Table("demo_stores").WhereEq("id", profile.StoreID)
	if _, err := originalStore.Update(ctx, db.Values{"deleted_at": time.Now()}); err != nil {
		t.Fatal(err)
	}
	app.Command("db:seed demo-admin-profile --force").AssertSuccessful()
	current, err := model.Find[models.AdminProfile](ctx, profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	if current.StoreID != store.ID || current.UserID != editor.ID || current.Title != "Regional editor" ||
		current.Revision != profile.Revision+1 {
		t.Fatalf("unexpected saved profile after assignment and repeat seed: %+v", current)
	}
}

func TestAdminProfileIsOptInAndHostOnly(t *testing.T) {
	for _, independent := range []bool{false, true} {
		t.Run(fmt.Sprintf("independent=%t", independent), func(t *testing.T) {
			env := databaseOptions(t, "sqlite").Env.With(map[string]string{
				"FLINT_INDEPENDENT_AUTH":    strconv.FormatBool(independent),
				"FLINT_ACCESS":              "false",
				"FLINT_DEMO_ADMIN_PROFILES": strconv.FormatBool(independent),
			})
			app := laraveltest.New(t, bootstrap.Options(env))
			app.Command("migrate --force").AssertSuccessful()
			app.Command("route:list").AssertSuccessful().AssertOutputMissing("admin-profiles")
			app.Command("db:seed demo-admin-profile --force").AssertFailed()
			if exists, err := schema.HasTable(app.Context(), "admin_profiles"); err != nil || exists {
				t.Fatalf("profile table should not exist: exists=%t err=%v", exists, err)
			}
		})
	}
}
