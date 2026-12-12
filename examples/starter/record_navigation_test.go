package main_test

import (
	"net/http"
	"strconv"
	"testing"

	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint/examples/starter/bootstrap"
)

func TestRecordNavigationRecentsUseListScope(t *testing.T) {
	options := bootstrap.Options(databaseEnv(t, "sqlite", "memory").With(map[string]string{"FLINT_BASE_PATH": "/staff"}))
	client := laraveltest.New(t, options)
	client.Command("migrate --force").AssertSuccessful()
	f := newFixture(t, client)
	own := strconv.FormatInt(f.locked.ID, 10)
	other := strconv.FormatInt(f.other.ID, 10)
	const url = "/staff/navigation/records"
	// The out-of-scope category must not contribute to the dashboard.
	f.client.Get("/staff").AssertOK().AssertProp("dashboardWidgets.2.key", "category-state").
		AssertProp("dashboardWidgets.2.items.1.value", 1)
	f.client.PostJSON("/staff/settings/workspace", map[string]any{
		"key": "navigation", "revision": "0",
		"value": map[string]any{"recent": []map[string]string{
			{"resource": "categories", "id": other}, {"resource": "categories", "id": own},
		}},
	}).AssertOK()
	f.client.Get(url).AssertOK().AssertJSONPath("items.0.title", f.locked.Name).AssertDontSee(f.other.Name)
	f.client.Get(url+"/categories/"+own).AssertOK().AssertInertia("Flint/Resources/Index").
		AssertProp("openRecord.values.name", f.locked.Name).AssertProp("resource.url", "/staff/categories")
	f.client.Get(url + "/categories/" + other).AssertStatus(http.StatusNotFound)
}
