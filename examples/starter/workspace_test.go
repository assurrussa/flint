package main_test

import (
	"net/http"
	"testing"
	"time"

	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint/examples/starter/bootstrap"
	"github.com/assurrussa/flint/examples/starter/database/seeders"
	"github.com/assurrussa/flint/examples/starter/models"
)

const workspaceURL = "/admin/settings/workspace"

func TestWorkspacePreferencesDatabaseMatrix(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres", "mysql"} {
		t.Run(dialect, func(t *testing.T) {
			client := databaseConsumer(t, dialect)
			client.Command("migrate --force").AssertSuccessful()
			key := time.Now().UnixNano()
			one := models.User{ID: key, Admin: true, Email: seeders.DemoEmail, TeamID: key}
			two := models.User{ID: key + 1, Admin: true, Email: "other@example.test", TeamID: key}
			client.PostJSON(workspaceURL, map[string]string{}).AssertStatus(http.StatusUnauthorized)
			owner, other := client.ActingAs(&one), client.ActingAs(&two)
			for _, key := range []string{"grid:unregistered", "grid:categories.edit", "grid:flint.access.administrators"} {
				owner.PostJSON(workspaceURL, map[string]any{
					"key": key, "revision": "0", "value": map[string]any{},
				}).AssertStatus(http.StatusForbidden)
			}
			prefs := map[string]any{"key": "grid:categories", "revision": "0", "value": map[string]any{
				"layout": map[string]string{"density": "compact"},
				"views":  []map[string]string{{"ID": "user:one", "Name": "Рабочий вид"}},
			}}
			owner.PostJSON(workspaceURL, prefs).AssertOK().AssertJSONPath("revision", "1").
				AssertJSONPath("value.views.0.id", "user:one")
			owner.PostJSON(workspaceURL, prefs).AssertStatus(http.StatusConflict).AssertJSONPath("revision", "1")
			other.PostJSON(workspaceURL, prefs).AssertOK().AssertJSONPath("revision", "1")
			prefs["revision"] = "1"
			prefs["value"] = map[string]any{"layout": map[string]string{"density": "unknown"}}
			owner.PostJSON(workspaceURL, prefs).AssertStatus(http.StatusUnprocessableEntity)
			prefs["value"] = map[string]any{"layout": map[string]string{"density": "spacious"}}
			owner.PostJSON(workspaceURL, prefs).AssertOK().AssertJSONPath("revision", "2")
			owner.Get(categoriesURL).AssertOK().AssertProp("workspace.entries.grid:categories.value.layout.density", "spacious")
			other.Get(categoriesURL).AssertOK().AssertProp("workspace.entries.grid:categories.value.layout.density", "compact").
				AssertProp("workspace.entries.grid:categories.value.views.0.name", "Рабочий вид")
		})
	}
}

func TestWorkspaceOptOut(t *testing.T) {
	env := databaseEnv(t, "sqlite", "memory")
	env = env.With(map[string]string{"FLINT_WORKSPACE": "false"})
	client := laraveltest.New(t, bootstrap.Options(env))
	client.Command("migrate --force").AssertSuccessful()
	user := models.User{ID: 11, Admin: true, Email: seeders.DemoEmail, TeamID: 11}
	client.ActingAs(&user).Get("/admin").AssertOK().AssertPropMissing("dashboardWidgets")
	client.ActingAs(&user).PostJSON(workspaceURL, map[string]string{}).AssertStatus(http.StatusNotFound)
}
