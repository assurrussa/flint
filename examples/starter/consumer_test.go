package main_test

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"github.com/assurrussa/flint/examples/starter/bootstrap"
	"github.com/assurrussa/flint/examples/starter/models"
)

const categoriesURL = "/admin/categories"

func TestCategoryDatabaseMatrix(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres", "mysql"} {
		t.Run(dialect, func(t *testing.T) {
			client := databaseConsumer(t, dialect)
			f := newFixture(t, client)
			t.Run("routing and authorization", f.checkRouting)
			t.Run("typed filters and grouped scope", f.checkFilters)
			t.Run("Inertia action notification", f.checkInertiaFeedback)
			t.Run("form return across tabs", f.checkFormReturn)
			t.Run("CRUD and rollback", f.checkCRUD)
			t.Run("concurrent stale writes", f.checkConcurrent)
			t.Run("sorting before pagination", f.checkSort)
		})
	}
}

func databaseConsumer(t *testing.T, dialect string) *laraveltest.Client {
	t.Helper()

	client := laraveltest.New(t, databaseOptions(t, dialect))
	client.Command("migrate --force").AssertSuccessful()

	return client
}

func databaseOptions(t *testing.T, dialect string) laravel.Options {
	t.Helper()

	return bootstrap.Options(databaseEnv(t, dialect, "memory"))
}

func databaseEnv(t *testing.T, dialect, driver string) *config.Env {
	t.Helper()

	databaseURL := "sqlite:" + filepath.Join(t.TempDir(), "starter.sqlite")
	if dialect != "sqlite" {
		env := "FLINT_TEST_" + strings.ToUpper(dialect) + "_URL"
		databaseURL = os.Getenv(env)
		if databaseURL == "" {
			t.Skipf("%s points to the disposable %s test database", env, dialect)
		}
	}

	return config.NewEnv(map[string]string{
		"APP_KEY":                   crypt.GenerateKey(crypt.AES256CBC),
		"APP_ENV":                   "testing",
		"APP_URL":                   "http://example.com",
		"DATABASE_URL":              databaseURL,
		"SESSION_DRIVER":            driver,
		"FLINT_INDEPENDENT_AUTH":    "false",
		"FLINT_TEST_AUDIT_FAILURE":  "true",
		"FLINT_TEST_EXTRA_RESOURCE": "true",
	})
}

func TestCookieSessionUsesJSONResourceActions(t *testing.T) {
	client := laraveltest.New(t, bootstrap.Options(databaseEnv(t, "sqlite", "cookie")))
	client.Command("migrate --force").AssertSuccessful()
	fixture := newFixture(t, client)
	fixture.client.Get(categoriesURL+"/create").AssertOK().AssertProp("nativeForms", false)
	fixture.client.PostJSON(categoriesURL, changes("", map[string]any{"description": "No name"})).
		AssertStatus(http.StatusUnprocessableEntity).AssertJSONPath("notification.type", "warning")
}

type fixture struct {
	client   *laraveltest.Client
	team     int64
	other    models.Category
	locked   models.Category
	ordinary models.User
}

func newFixture(t *testing.T, client *laraveltest.Client) fixture {
	t.Helper()

	team := time.Now().UnixNano()
	f := fixture{
		team: team,
		client: client.ActingAs(&models.User{
			ID: 1, TeamID: team, Admin: true,
		}),
		ordinary: models.User{ID: 2, TeamID: team},
		locked:   models.Category{TeamID: team, Name: "Restricted", Locked: true, Revision: 1},
		other:    models.Category{TeamID: -team, Name: "Other team", Revision: 1},
	}
	if err := model.Create(client.Context(), &f.locked); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(client.Context(), &f.other); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// Restrict cleanup to rows created under the two fixture teams.
		ctx := context.WithoutCancel(client.Context())
		rows, err := model.Query[models.Category]().WhereIn("team_id", []int64{team, -team}).Get(ctx)
		if err != nil {
			t.Error(err)

			return
		}
		for _, row := range rows {
			if _, err := model.Query[models.CategoryChange]().Where("category_id", "=", row.ID).Delete(ctx); err != nil {
				t.Error(err)
			}
		}
		if _, err := model.Query[models.Category]().WhereIn("team_id", []int64{team, -team}).Delete(ctx); err != nil {
			t.Error(err)
		}
	})

	return f
}

func (f fixture) checkRouting(_ *testing.T) {
	pages := f.client
	list := pages.Get(categoriesURL).AssertOK().AssertInertia("Flint/Resources/Index")
	list.AssertSee("Restricted").AssertDontSee("Other team")
	pages.Get(categoriesURL+"?filter.name=Restricted").AssertOK().
		AssertProp("rows.0.values.name", "Restricted").
		AssertProp("rows.0.editUrl", categoryURL(f.locked.ID)+"/edit").
		AssertPropMissing("rows.0.deleteUrl").AssertPropMissing("rows.0.revision")
	pages.Get(categoriesURL + "?filter.name=Missing").AssertOK().AssertDontSee("Restricted")

	wrongVersion := pages.WithHeader("X-Inertia", "true").WithHeader("X-Inertia-Version", "starter:host-react")
	wrongVersion.Get(categoriesURL).AssertStatus(http.StatusConflict).AssertHeaderPresent("X-Inertia-Location")
	pages.ActingAs(&f.ordinary).Get(categoriesURL).AssertStatus(http.StatusForbidden)
	pages.Get(categoryURL(f.other.ID) + "/edit").AssertStatus(http.StatusNotFound)
	pages.PatchJSON(categoryURL(f.other.ID), changes("1", map[string]any{"name": "Forbidden"})).
		AssertStatus(http.StatusNotFound)
	pages.DeleteJSON(categoryURL(f.other.ID), changes(revision(f.other), nil)).AssertStatus(http.StatusNotFound)
	pages.DeleteJSON(categoryURL(f.locked.ID), changes("1", nil)).AssertStatus(http.StatusForbidden)
}

func (f fixture) checkFilters(_ *testing.T) {
	const archive = "/admin/archived-categories"
	pages := f.client
	pages.Get(categoriesURL + "?filter.active=false").AssertOK().AssertSee("Restricted")
	pages.Get(categoriesURL + "?filter.active=true").AssertOK().AssertDontSee("Restricted")
	pages.Get(archive+"?filter.enabled=false").AssertOK().AssertProp("total", 1).
		AssertSee("Restricted").AssertDontSee("Other team")
	pages.Get(archive+"?filter.enabled=true").AssertOK().AssertProp("total", 0)
	pages.Get(archive+"?filter.revision=0").AssertOK().AssertProp("total", 0)
	queries := []string{
		"filter.name=Restricted", "filter.unknown=1", "filter.enabled=maybe", "filter.enabled=true&filter.enabled=false",
	}
	for _, query := range queries {
		pages.Get(archive+"?"+query).AssertStatus(http.StatusBadRequest).AssertInertia("Flint/Error").
			AssertProp("resetUrl", archive)
		pages.GetJSON(archive+"?"+query).AssertStatus(http.StatusBadRequest).
			AssertJSONPath("code", "invalid_filters")
	}
}

func (f fixture) checkSort(t *testing.T) {
	insert := func(name string, team int64, enabled bool) string {
		t.Helper()
		row := models.Category{TeamID: team, Name: name, Enabled: enabled, Revision: 1}
		if err := model.Create(f.client.Context(), &row); err != nil {
			t.Fatal(err)
		}
		return strconv.FormatInt(row.ID, 10)
	}

	last := insert("Zulu fixture", f.team, true)
	equal := make([]string, 26)
	for i := range equal {
		equal[i] = insert("Middle fixture", f.team, true)
	}
	first := insert("Alpha fixture", f.team, true)
	insert("Middle fixture", f.team, false)
	insert("Middle fixture", -f.team, true)

	const active = categoriesURL + "?filter.active=true"
	f.client.Get(active).AssertOK().AssertPropMissing("sort").AssertProp("rows.0.id", last)
	for _, tt := range []struct {
		param, direction, lead, tail string
	}{
		{"name", "ascending", first, last},
		{"-name", "descending", last, first},
	} {
		target := active + "&sort=" + tt.param
		one := f.client.Get(target).AssertOK().AssertProp("total", 28).AssertProp("page", 1).
			AssertProp("sort.key", "name").AssertProp("sort.direction", tt.direction).
			AssertProp("resource.fields.0.sortable", true).
			AssertProp("rows.0.id", tt.lead)
		for i, id := range equal[:24] {
			one.AssertProp(fmt.Sprintf("rows.%d.id", i+1), id)
		}
		f.client.Get(target+"&page=2").AssertOK().AssertProp("page", 2).
			AssertProp("rows.0.id", equal[24]).AssertProp("rows.1.id", equal[25]).
			AssertProp("rows.2.id", tt.tail).AssertPropMissing("rows.3.id")
	}

	for _, sort := range []string{"description", "display_name", "search_name", "", "-", "name&sort=-name"} {
		f.client.GetJSON(categoriesURL + "?sort=" + sort).AssertStatus(http.StatusBadRequest)
	}
	f.client.GetJSON("/admin/archived-categories?sort=name").AssertStatus(http.StatusBadRequest)
	f.client.ActingAs(&f.ordinary).Get(categoriesURL + "?sort=name").AssertStatus(http.StatusForbidden)
}

func (f fixture) checkCRUD(t *testing.T) {
	api := f.client
	api.PostJSON(categoriesURL, changes("", map[string]any{"description": "No name"})).
		AssertStatus(http.StatusUnprocessableEntity).AssertSee("name").
		AssertJSONPath("notification.type", "warning")
	api.PostJSON(categoriesURL, changes("", map[string]any{
		"name": "New category", "description": "Retain description", "enabled": true,
	})).AssertSuccessful().AssertJSONPath("location", categoriesURL).
		AssertJSONPath("notification.message", "Record created.")

	record := f.find(t, "New category")
	url := categoryURL(record.ID)
	api.Get(categoriesURL+"?filter.name=New+category").AssertOK().
		AssertProp("rows.0.deleteUrl", url).AssertProp("rows.0.revision", revision(record)).
		AssertPropMissing("rows.0.values.team_id").AssertPropMissing("rows.0.values.search_name")
	api.Get(url + "/edit").AssertOK().AssertInertia("Flint/Resources/Form").
		AssertSee("New category").AssertDontSee("search_name")
	for _, values := range []map[string]any{{}, {"name": record.Name, "enabled": record.Enabled}} {
		api.PatchJSON(url, changes(revision(record), values)).AssertOK().
			AssertJSONPath("location", categoriesURL).AssertJSONMissingPath("notification")
	}
	if current := f.find(t, record.Name); current.Revision != record.Revision {
		t.Fatalf("unchanged fields advanced revision from %d to %d", record.Revision, current.Revision)
	}
	f.checkJournal(t, record.ID, 1)
	api.PatchJSON(url, changes(revision(record), map[string]any{"name": "Invalid", "team_id": 2})).
		AssertStatus(http.StatusUnprocessableEntity)
	api.PatchJSON(url, changes(revision(record), map[string]any{"name": "Rollback example"})).
		AssertStatus(http.StatusInternalServerError)
	if after := f.find(t, record.Name); after.Revision != record.Revision {
		t.Fatalf("failed participant advanced revision from %d to %d", record.Revision, after.Revision)
	}
	f.checkJournal(t, record.ID, 1)

	api.PatchJSON(url, changes(revision(record), map[string]any{"name": "EDITED", "enabled": false})).AssertOK().
		AssertJSONPath("notification.message", "Record updated.")
	updated := f.find(t, "EDITED")
	if updated.Enabled || updated.Description != "Retain description" || updated.SearchName != "edited" {
		t.Fatalf("partial write or model hook failed: %+v", updated)
	}
	if updated.Revision != record.Revision+1 {
		t.Fatalf("update advanced revision from %d to %d, want an increment of one", record.Revision, updated.Revision)
	}
	f.checkJournal(t, record.ID, 2)

	api.PatchJSON(url, changes(revision(record), map[string]any{"name": updated.Name})).
		AssertStatus(http.StatusConflict).AssertJSONPath("code", "record_changed")
	api.DeleteJSON(url, changes(revision(record), nil)).AssertStatus(http.StatusConflict).
		AssertJSONPath("code", "record_changed").AssertJSONPath("record.revision", revision(updated))
	api.Get(categoriesURL+"?filter.name=EDITED").AssertOK().
		AssertProp("rows.0.deleteUrl", url).AssertProp("rows.0.revision", revision(updated))
	api.DeleteJSON(url, changes(revision(updated), nil)).AssertSuccessful()
	t.Cleanup(func() {
		if _, err := model.Query[models.CategoryChange]().Where("category_id", "=", record.ID).
			Delete(context.WithoutCancel(f.client.Context())); err != nil {
			t.Error(err)
		}
	})
	f.checkJournal(t, record.ID, 3)
	api.Get(url + "/edit").AssertStatus(http.StatusNotFound)
	api.DeleteJSON(url, changes(revision(updated), nil)).AssertStatus(http.StatusNotFound).
		AssertJSONPath("notification.type", "error")
}

func (f fixture) checkInertiaFeedback(t *testing.T) {
	pages := f.client
	pages.Get(categoriesURL).AssertOK().AssertFlashMissing("notification").
		Reload().AssertOK().AssertFlashMissing("notification")
	refresh := pages.WithHeader("X-Flint-Refresh", "1")
	refresh.Get(categoriesURL).AssertOK().AssertFlashMissing("notification").
		Reload().AssertOK().AssertFlash("notification.type", "info").
		AssertFlash("notification.message", "Data refreshed.").AssertPropMissing("notification")
	refresh.Get(categoriesURL + "?page=999").AssertOK().Reload().AssertOK().
		AssertFlashMissing("notification")

	const formID = "c0e3ee1b-60ba-4490-ae98-16a596984eb2"
	visit := pages.WithHeader("X-Flint-Form", "1").WithHeader("X-Flint-Form-Id", formID)
	form := visit.WithHeader("X-Inertia", "true").WithoutRedirects()
	createPage := visit.Get(categoriesURL + "/create").AssertOK()
	listPage := visit.Get(categoriesURL).AssertOK()
	form.PostJSON(categoriesURL, changes("", map[string]any{"description": "No name"})).
		AssertStatus(http.StatusSeeOther).AssertRedirect(categoriesURL + "/create")
	pages.Get(categoriesURL + "/create").AssertOK().AssertFlashMissing("flintForm").AssertPropMissing("errors.name")
	createPage.Reload().AssertOK().AssertInertia("Flint/Resources/Form").
		AssertProp("errors.name", "This field is required.").
		AssertFlash("flintForm.formId", formID).AssertFlash("notification.type", "warning")

	form.PostJSON(categoriesURL, changes("", map[string]any{"name": "Inertia form fixture"})).
		AssertStatus(http.StatusSeeOther).AssertRedirect(categoriesURL)
	pages.Get(categoriesURL).AssertOK().AssertFlashMissing("notification").AssertFlashMissing("flintForm")
	listPage.Reload().AssertOK().AssertSee("Inertia form fixture").
		AssertFlash("flintForm.formId", formID).AssertFlash("flintForm.success", true).
		AssertFlash("notification.message", "Record created.")
	listPage.Reload().AssertOK().AssertFlashMissing("notification").AssertFlashMissing("flintForm")

	record := f.find(t, "Inertia form fixture")
	form.PatchJSON(categoryURL(record.ID), changes(revision(record), map[string]any{"name": record.Name})).
		AssertStatus(http.StatusSeeOther).AssertRedirect(categoriesURL)
	listPage.Reload().AssertOK().AssertFlash("flintForm.formId", formID).AssertFlash("flintForm.success", true).
		AssertFlashMissing("notification")
}

func (f fixture) checkFormReturn(t *testing.T) {
	const first = "?filter.active=true&sort=-name"
	const second = "?filter.name=Two+words&page=2"
	const create = categoriesURL + "/create"
	f.client.Get(create+first).AssertOK().AssertProp("initialValues.enabled", true).
		AssertProp("backUrl", categoriesURL+first).AssertProp("submitUrl", categoriesURL)
	f.client.Get(create).AssertOK().AssertPropMissing("backUrl")
	const id = "X-Flint-Form-Id"
	visit := f.client.WithHeader("X-Flint-Form", "1")
	one := visit.WithHeader(id, "first")
	two := visit.WithHeader(id, "second")
	tabOne := one.Get(create + first).AssertOK()
	tabTwo := two.Get(create + second).AssertOK()
	wrong := one.Get(create + second).AssertOK()
	invalid := changes("", map[string]any{"enabled": false})
	one.WithHeader("X-Inertia", "true").WithoutRedirects().PostJSON(categoriesURL+first, invalid).
		AssertStatus(http.StatusSeeOther).AssertRedirect(create + first)
	two.WithHeader("X-Inertia", "true").WithoutRedirects().PostJSON(categoriesURL+second, invalid).
		AssertStatus(http.StatusSeeOther).AssertRedirect(create + second)
	wrong.Reload().AssertOK().AssertFlashMissing("flintForm").AssertPropMissing("errors.name")
	tabTwo.Reload().AssertOK().AssertFlash("flintForm.formId", "second").AssertProp("errors.name", "This field is required.")
	tabOne.Reload().AssertOK().AssertFlash("flintForm.formId", "first").AssertProp("errors.name", "This field is required.")
	tabTwo.Reload().AssertOK().AssertFlashMissing("flintForm")
	tabOne.Reload().AssertOK().AssertFlashMissing("flintForm")

	// Only the form uses the suggestion. An omitted API field keeps its zero value.
	f.client.PostJSON(categoriesURL+first, changes("", map[string]any{"name": "Outside selection"})).
		AssertOK().AssertJSONPath("location", categoriesURL+first)
	record := f.find(t, "Outside selection")
	if record.Enabled {
		t.Fatal("initial value applied to a direct create request")
	}
	path := categoryURL(record.ID)
	f.client.Get(path+"/edit"+first).AssertOK().AssertPropMissing("initialValues").
		AssertProp("record.values.enabled", false).AssertProp("backUrl", categoriesURL+first).
		AssertProp("submitUrl", path).AssertProp("deleteUrl", path)
	f.client.PatchJSON(path+second, changes(revision(record), map[string]any{"name": record.Name})).
		AssertOK().AssertJSONPath("location", categoriesURL+second).AssertJSONMissingPath("notification")
}

func (f fixture) checkConcurrent(t *testing.T) {
	f.client.PostJSON(categoriesURL, changes("", map[string]any{"name": "Concurrent"})).AssertSuccessful()
	record := f.find(t, "Concurrent")

	var responses [2]*webtest.Response
	start := make(chan struct{})
	var workers sync.WaitGroup
	for index, description := range []string{"first", "second"} {
		workers.Go(func() {
			<-start
			responses[index] = f.client.PatchJSON(categoryURL(record.ID),
				changes(revision(record), map[string]any{"description": description}))
		})
	}
	close(start)
	workers.Wait()

	ok, stale := 0, 0
	for _, res := range responses {
		switch res.Status {
		case http.StatusOK:
			ok++
		case http.StatusConflict:
			stale++
			res.AssertSee("revision").AssertHeaderMissing("X-Inertia-Location")
		default:
			t.Errorf("unexpected concurrent response %d: %s", res.Status, res.Body)
		}
	}
	if ok != 1 || stale != 1 {
		t.Fatalf("concurrent writes: %d commits, %d stale conflicts", ok, stale)
	}
	f.checkJournal(t, record.ID, 2)
}

func (f fixture) find(t *testing.T, name string) models.Category {
	t.Helper()

	record, err := model.Query[models.Category]().Where("team_id", "=", f.team).
		Where("display_name", "=", name).First(f.client.Context())
	if err != nil {
		t.Fatalf("load category %q: %v", name, err)
	}

	return record
}

func (f fixture) checkJournal(t *testing.T, id int64, expected int) {
	t.Helper()

	count, err := model.Query[models.CategoryChange]().Where("category_id", "=", id).Count(f.client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if count != expected {
		t.Fatalf("category %d has %d journal entries, want %d", id, count, expected)
	}
}

func revision(record models.Category) string {
	return strconv.FormatInt(record.Revision, 10)
}

func categoryURL(id int64) string {
	return fmt.Sprintf("%s/%d", categoriesURL, id)
}

func changes(revision string, values map[string]any) map[string]any {
	body := map[string]any{}
	if values != nil {
		body["values"] = values
	}
	if revision != "" {
		body["revision"] = revision
	}

	return body
}
