package main_test

import (
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/examples/starter/bootstrap"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/resource"
)

const clientsPath = "/admin/demo-clients"

func TestClientCardOptOut(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	env := map[string]string{
		"APP_ENV": "testing", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "APP_BASE_PATH": dir,
		"DATABASE_URL": "sqlite:" + filepath.Join(dir, "clients.sqlite"), "SESSION_DRIVER": "cookie",
		"FLINT_INDEPENDENT_AUTH": "true", "FLINT_ACCESS": "true", "FLINT_DEMO_CLIENTS": "false",
	}
	open := func() *laraveltest.Client {
		t.Helper()
		app := laraveltest.New(t, bootstrap.Options(config.NewEnv(env)))
		app.Command("migrate --force").AssertSuccessful()
		return app
	}
	assertTable(t, open(), "demo_clients", false)
	delete(env, "FLINT_DEMO_CLIENTS")
	app := open()
	app.Command("route:list").AssertSuccessful().AssertOutputContains("admin/demo-clients")
	app.Command("db:seed demo-clients").AssertSuccessful()
	env["FLINT_DEMO_CLIENTS"] = "false"
	disabled := open()
	disabled.Command("route:list").AssertSuccessful().AssertOutputMissing("admin/demo-clients")
	if n, err := model.Query[models.DemoClient]().Count(disabled.Context()); err != nil || n != 1 {
		t.Fatalf("existing customer data did not survive opt-out: %d, %v", n, err)
	}
}

// The catalogue matrix supplies separate SQLite, PostgreSQL and MySQL fixtures.
func checkClientCard(t *testing.T, app *laraveltest.Client, browser starterBrowser, headers http.Header) {
	t.Helper()
	app.Command("db:seed demo-clients").AssertSuccessful()
	f := orderFixture{app, browser, headers}
	customer := func() models.DemoClient {
		t.Helper()
		row, err := model.Query[models.DemoClient]().First(app.Context())
		if err != nil {
			t.Fatal(err)
		}
		return row
	}
	first := customer()
	path := clientsPath + "/" + strconv.FormatInt(first.ID, 10)
	get := func() map[string]resource.SectionDescriptor {
		t.Helper()
		var page struct {
			Props struct {
				SectionState struct {
					Sections map[string]resource.SectionDescriptor
				}
			}
		}
		readCatalogPage(t, browser.get(path+"/edit"), &page)
		return page.Props.SectionState.Sections
	}
	initial := get()
	car := initial["car"]
	if car.SaveURL != path+"/sections/car" || car.Snapshot == "" || car.Values["year"] != "2013" ||
		len(car.Relations["model"]) != 1 {
		t.Fatalf("missing car section: %+v", car)
	}
	patch := func(group resource.SectionDescriptor, fields map[string]string, status int) {
		t.Helper()
		f.send(t, http.MethodPatch, group.SaveURL, map[string]any{"snapshot": group.Snapshot, "values": fields}, status)
	}
	vehicle, err := model.Query[models.CarModel]().WhereEq("name", "Sportage").First(app.Context())
	if err != nil {
		t.Fatal(err)
	}
	makeID := strconv.FormatInt(vehicle.MakeID, 10)
	modelID := strconv.FormatInt(vehicle.ID, 10)
	lookup := map[string]any{"snapshot": car.Snapshot, "values": map[string]string{"make": makeID}, "field": "model", "term": "S"}
	choices := f.send(t, http.MethodPost, car.SaveURL+"/choices", lookup, http.StatusOK)
	if strings.Contains(choices.body, "Santa Fe") || !strings.Contains(choices.body, "Sportage") {
		t.Fatalf("unscoped model choices: %s", choices.body)
	}
	lookup["values"] = map[string]string{"name": "other"}
	f.send(t, http.MethodPost, car.SaveURL+"/choices", lookup, http.StatusBadRequest)
	patch(car, map[string]string{"make": makeID}, http.StatusUnprocessableEntity)
	patch(car, map[string]string{"model": modelID}, http.StatusUnprocessableEntity)
	patch(car, map[string]string{"make": makeID, "model": modelID, "year": "1450"}, http.StatusUnprocessableEntity)
	patch(car, map[string]string{"name": "wrong section"}, http.StatusUnprocessableEntity)
	if row := customer(); row.Revision != first.Revision || row.MakeID != first.MakeID ||
		row.ModelID != first.ModelID || row.Year != first.Year {
		t.Fatalf("partially committed car: %+v", row)
	}
	patch(car, map[string]string{"make": makeID, "model": modelID, "year": "2022"}, http.StatusOK)
	patch(car, map[string]string{"year": "2024"}, http.StatusConflict)
	patch(initial["note"], map[string]string{"note": strings.Repeat("я", 301)}, http.StatusUnprocessableEntity)
	patch(initial["note"], map[string]string{"note": "Line 1\nLine 2"}, http.StatusOK)
	patch(initial["quality"], map[string]string{"quality": "6"}, http.StatusUnprocessableEntity)
	patch(initial["quality"], map[string]string{"quality": "4"}, http.StatusOK)
	patch(initial["quality"], map[string]string{"quality": "5"}, http.StatusConflict)
	locked := get()["quality"]
	if !locked.LockedRatings["quality"] {
		t.Fatal("already rated item reopened for editing")
	}
	patch(locked, map[string]string{"quality": "5"}, http.StatusForbidden)
	f.send(t, http.MethodPatch, path, map[string]any{
		"revision": strconv.FormatInt(customer().Revision, 10), "values": map[string]string{"quality": "5"},
	}, http.StatusForbidden)
	patch(initial["service"], map[string]string{"service": "1"}, http.StatusOK)
	patch(get()["service"], map[string]string{"service": "2"}, http.StatusOK)
	patch(initial["review"], map[string]string{"review": "3"}, http.StatusOK)
	if _, err := db.Table("demo_clients").WhereEq("id", first.ID).Update(app.Context(), db.Values{"rate_before": 0}); err != nil {
		t.Fatal(err)
	}
	patch(initial["follow_up"], map[string]string{"follow_up": "3"}, http.StatusForbidden)
	app.Command("db:seed demo-clients").AssertSuccessful()
	if row := customer(); row.Year != 2022 || row.ModelID != vehicle.ID || row.MakeID != vehicle.MakeID ||
		row.Note != "Line 1\nLine 2" || row.Quality != 4 || row.Service != 2 || row.Review != 3 || row.FollowUp != 0 {
		t.Fatalf("unexpected state after client updates: %+v", row)
	}
}
