package main_test

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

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
			grid := map[string]any{"key": "grid:sample-stock", "revision": "0", "value": map[string]any{
				"layout": map[string]string{"density": "compact"},
				"views":  []map[string]string{{"id": "user:warehouse", "name": "Warehouse", "sort": "-stock"}},
			}}
			owner.PostJSON(workspaceURL, grid).AssertOK()
			owner.PostJSON(workspaceURL, grid).AssertStatus(http.StatusConflict)
			const gridPath = "workspace.entries.grid:sample-stock.value.views.0.name"
			owner.Get("/admin/ui-gallery").AssertOK().AssertProp(gridPath, "Warehouse")
			other.Get("/admin/ui-gallery").AssertOK().AssertPropMissing(gridPath)
			owner.Get(categoriesURL).AssertOK().AssertPropMissing(gridPath)
			prefs := map[string]any{"key": "grid:categories", "revision": "0", "value": map[string]any{
				"layout": map[string]string{"density": "compact"},
				"views":  []map[string]string{{"ID": "user:one", "Name": "Work view"}},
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
				AssertProp("workspace.entries.grid:categories.value.views.0.name", "Work view")
		})
	}
}

func TestWorkspaceOptOut(t *testing.T) {
	t.Parallel()
	env := databaseEnv(t, "sqlite", "memory")
	env = env.With(map[string]string{"FLINT_WORKSPACE": "false"})
	client := laraveltest.New(t, bootstrap.Options(env))
	client.Command("migrate --force").AssertSuccessful()
	user := models.User{ID: 11, Admin: true, Email: seeders.DemoEmail, TeamID: 11}
	client.ActingAs(&user).Get("/admin").AssertOK().AssertPropMissing("dashboardWidgets")
	client.ActingAs(&user).PostJSON(workspaceURL, map[string]string{}).AssertStatus(http.StatusNotFound)
}

func dashboardChange(revision string, spans map[string]int) map[string]any {
	value := map[string]any{"order": []string{"product-count", "category-activity"}, "hidden": []string{}}
	if spans != nil {
		value["spans"] = spans
	}
	return map[string]any{"key": "dashboard", "revision": revision, "value": value}
}

func dashboardMatrix(t *testing.T, check func(*testing.T, string, int64)) {
	t.Helper()
	for _, dialect := range []string{"sqlite", "postgres", "mysql"} {
		t.Run(dialect, func(t *testing.T) {
			check(t, dialect, time.Now().UnixNano())
		})
	}
}

func TestDashboardWidthsDatabaseMatrix(t *testing.T) {
	dashboardMatrix(t, func(t *testing.T, dialect string, id int64) {
		t.Helper()
		client := databaseConsumer(t, dialect)
		one := client.ActingAs(&models.User{ID: id, Admin: true, TeamID: id})
		two := client.ActingAs(&models.User{ID: id + 1, Admin: true, TeamID: id})
		one.Get("/admin").AssertOK().AssertProp("workspace.dashboardWidths", true)
		one.Get(categoriesURL).AssertOK().AssertPropMissing("workspace.dashboardWidths")
		one.PostJSON(workspaceURL, dashboardChange("0", nil)).AssertOK().AssertJSONMissingPath("value.spans")
		one.PostJSON(workspaceURL, dashboardChange("1", map[string]int{"product-count": 13})).
			AssertStatus(http.StatusUnprocessableEntity).AssertJSONPath("code", "invalid_workspace")
		one.PostJSON(workspaceURL, map[string]any{
			"key": "dashboard", "revision": "1",
			"value": map[string]any{"order": []string{"product-count"}, "Order": []string{"category-activity"}},
		}).AssertStatus(http.StatusUnprocessableEntity).AssertJSONPath("code", "invalid_workspace")
		one.PostJSON(workspaceURL, dashboardChange("1", map[string]int{"product-count": 6})).
			AssertOK().AssertJSONPath("revision", "2")
		two.PostJSON(workspaceURL, dashboardChange("0", map[string]int{"product-count": 12})).
			AssertOK().AssertJSONPath("revision", "1")
		const beforeRace, afterRace = "3", "4"
		one.PostJSON(workspaceURL, dashboardChange("2", nil)).
			AssertOK().AssertJSONPath("revision", beforeRace).AssertJSONPath("value.spans.product-count", 6)
		checkConcurrentDashboardSave(t, one, beforeRace, afterRace)
		one.PostJSON(workspaceURL, dashboardChange(afterRace, map[string]int{})).AssertOK().AssertJSONPath("revision", "5")
		one.Get("/admin").AssertOK().AssertPropMissing("workspace.entries.dashboard.value.spans.product-count")
		two.Get("/admin").AssertOK().AssertProp("workspace.entries.dashboard.value.spans.product-count", 12).
			AssertProp("workspace.entries.dashboard.revision", "1")
	})
}

func checkConcurrentDashboardSave(t *testing.T, client *laraveltest.Client, before, after string) {
	t.Helper()
	// Race a client that only knows order and visibility against a width edit.
	start := make(chan struct{})
	var writes sync.WaitGroup
	var responses [2]*webtest.Response
	for index, widths := range []map[string]int{nil, {"product-count": 8}} {
		writes.Go(func() {
			<-start
			responses[index] = client.PostJSON(workspaceURL, dashboardChange(before, widths))
		})
	}
	close(start)
	writes.Wait()
	winner, width := 0, 6
	if responses[1].Status == http.StatusOK {
		winner, width = 1, 8
	}
	responses[winner].AssertOK()
	responses[1-winner].AssertStatus(http.StatusConflict)
	for _, response := range responses {
		response.AssertJSONPath("revision", after).AssertJSONPath("value.spans.product-count", width)
	}
	client.Get("/admin").AssertOK().AssertProp("workspace.entries.dashboard.value.spans.product-count", width)
}

func TestDashboardWidthSwitches(t *testing.T) {
	dashboardMatrix(t, func(t *testing.T, dialect string, id int64) {
		t.Helper()
		env := databaseEnv(t, dialect, "memory")
		user := models.User{ID: id, Admin: true, TeamID: id}
		start := func(flags map[string]string) *laraveltest.Client {
			client := laraveltest.New(t, bootstrap.Options(env.With(flags)))
			client.Command("migrate --force").AssertSuccessful()
			return client.ActingAs(&user)
		}
		start(nil).PostJSON(workspaceURL, dashboardChange("0", map[string]int{"product-count": 7})).AssertOK()
		disabled := start(map[string]string{"FLINT_DASHBOARD_WIDTHS": "false"})
		disabled.Get("/admin").AssertOK().AssertPropMissing("workspace.dashboardWidths").
			AssertPropMissing("workspace.entries.dashboard.value.spans").AssertProp("dashboardWidgets.1.span", 3)
		disabled.PostJSON(workspaceURL, dashboardChange("1", map[string]int{})).AssertStatus(http.StatusUnprocessableEntity)
		disabled.PostJSON(workspaceURL, dashboardChange("1", nil)).AssertOK().AssertJSONMissingPath("value.spans")
		disabled.PostJSON(workspaceURL, dashboardChange("1", nil)).
			AssertStatus(http.StatusConflict).AssertJSONMissingPath("value.spans")
		off := start(map[string]string{"FLINT_WORKSPACE": "false", "FLINT_DASHBOARD_WIDTHS": "true"})
		off.Get("/admin").AssertOK().AssertPropMissing("workspace").AssertPropMissing("dashboardWidgets")
		off.PostJSON(workspaceURL, dashboardChange("2", nil)).AssertStatus(http.StatusNotFound)
		start(nil).Get("/admin").AssertOK().AssertProp("workspace.entries.dashboard.revision", "2").
			AssertProp("workspace.entries.dashboard.value.spans.product-count", 7)
	})
}

func TestDashboardLegacyMergeSizeLimit(t *testing.T) {
	dashboardMatrix(t, func(t *testing.T, dialect string, id int64) {
		t.Helper()
		client := databaseConsumer(t, dialect).ActingAs(&models.User{ID: id, Admin: true, TeamID: id})
		keys := make([]string, 100)
		spans := make(map[string]int, len(keys))
		for i := range keys {
			keys[i] = fmt.Sprintf("%03d%s", i, strings.Repeat("x", 250))
			spans[keys[i]] = 6
		}
		client.PostJSON(workspaceURL, dashboardChange("0", spans)).AssertOK()
		// Each value fits the limit on its own. Combining the two would exceed it.
		client.PostJSON(workspaceURL, map[string]any{
			"key": "dashboard", "revision": "1", "value": map[string]any{"order": keys, "hidden": keys},
		}).AssertStatus(http.StatusUnprocessableEntity).AssertJSONPath("code", "workspace_too_large")
		client.PostJSON(workspaceURL, dashboardChange("1", nil)).AssertOK().
			AssertJSONPath("value.spans."+keys[99], 6).AssertJSONPath("revision", "2")
	})
}
