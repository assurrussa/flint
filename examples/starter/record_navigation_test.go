package main_test

import (
	"net/http"
	"strconv"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/examples/starter/bootstrap"
	"github.com/assurrussa/flint/examples/starter/models"
)

func TestRecordNavigationRecentsUseListScope(t *testing.T) {
	t.Parallel()
	options := bootstrap.Options(databaseEnv(t, "sqlite", "memory").With(map[string]string{"FLINT_BASE_PATH": "/staff"}))
	client := laraveltest.New(t, options)
	client.Command("migrate --force").AssertSuccessful()
	f := newFixture(t, client)
	own := strconv.FormatInt(f.locked.ID, 10)
	other := strconv.FormatInt(f.other.ID, 10)
	const url = "/staff/navigation/records"
	// The out-of-scope category must not contribute to the dashboard.
	addChange := func(id int64) {
		t.Helper()
		change := models.CategoryChange{CategoryID: id, Operation: "update"}
		if err := model.Create(client.Context(), &change); err != nil {
			t.Fatal(err)
		}
	}
	addChange(f.other.ID)
	f.client.Get("/staff").AssertOK().
		AssertProp("dashboardWidgets.0.emptyState.text", "No category changes yet").
		AssertProp("dashboardWidgets.0.emptyState.translations.ru", "Изменений категорий пока нет").
		AssertPropMissing("dashboardWidgets.0.items")
	addChange(f.locked.ID)
	f.client.Get("/staff").AssertOK().
		AssertProp("dashboardWidgets.0.key", "category-activity").
		AssertProp("dashboardWidgets.0.span", 6).
		AssertPropMissing("dashboardWidgets.0.emptyState").
		AssertProp("dashboardWidgets.0.items.0.label", f.locked.Name).
		AssertProp("dashboardWidgets.0.items.0.detail", "update").
		AssertPropMissing("dashboardWidgets.0.items.1").
		AssertProp("dashboardWidgets.1.key", "product-count").
		AssertProp("dashboardWidgets.1.span", 3).
		AssertProp("dashboardWidgets.1.value", "0").
		AssertProp("dashboardWidgets.1.titles.ru", "Всего товаров").
		AssertProp("dashboardWidgets.2.key", "category-state").
		AssertProp("dashboardWidgets.2.span", 3).
		AssertProp("dashboardWidgets.2.items.1.value", 1).
		AssertProp("dashboardWidgets.3.key", "quick-actions").
		AssertProp("dashboardWidgets.3.span", 6).
		AssertProp("dashboardWidgets.3.items.0.url", "/staff/categories/create").
		AssertProp("dashboardWidgets.3.items.0.labels.ru", "Добавить категорию").
		AssertPropMissing("dashboardWidgets.3.items.1")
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
