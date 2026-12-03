package main_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/examples/starter/database/seeders"
	"github.com/assurrussa/flint/examples/starter/models"
)

const (
	appearanceURL = "/admin/settings/appearance"
	modeURL       = appearanceURL + "/mode"
)

type projectAppearance struct {
	Palette  string `json:"palette"`
	Fill     string `json:"fill"`
	Start    string `json:"start"`
	End      string `json:"end"`
	Revision string `json:"revision"`
}

type appearanceResponse struct {
	Project projectAppearance `json:"project"`
}

type personalAppearance struct {
	Mode         string `json:"mode"`
	ModeRevision string `json:"modeRevision"`
}

func TestAppearanceDatabaseMatrix(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres", "mysql"} {
		t.Run(dialect, func(t *testing.T) {
			options := databaseOptions(t, dialect)
			original := options
			original.Packages = nil
			legacy := laraveltest.New(t, original)
			legacy.Command("migrate --force").AssertSuccessful()
			key := time.Now().UnixNano()
			category := seedPreexistingCategory(t, legacy, key)

			client := laraveltest.New(t, options)
			client.Command("migrate --force").AssertSuccessful()
			client.PostJSON(modeURL, map[string]string{"mode": "dark"}).AssertStatus(http.StatusUnauthorized)
			owner := models.User{ID: key, Admin: true, Email: seeders.DemoEmail, TeamID: key}
			editor := models.User{ID: key + 1, Admin: true, Email: "editor@example.test", TeamID: key}
			project := exerciseProjectAppearance(t, client.ActingAs(&owner), client.ActingAs(&editor))
			persisted := laraveltest.New(t, options)
			persisted.Command("migrate --force").AssertSuccessful()
			checkPersistedAppearance(t, persisted.ActingAs(&owner), persisted.ActingAs(&editor), project)
			persisted.ActingAs(&owner).Get(categoriesURL).AssertInertia("Flint/Resources/Index").AssertSee(category.Name)
		})
	}
}

func seedPreexistingCategory(t *testing.T, client *laraveltest.Client, team int64) models.Category {
	t.Helper()

	category := models.Category{TeamID: team, Name: "Category before Flint appearance", Enabled: true, Revision: 1}
	if err := model.Create(client.Context(), &category); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := model.Delete(context.WithoutCancel(client.Context()), &category); err != nil {
			t.Error(err)
		}
	})

	return category
}

func exerciseProjectAppearance(t *testing.T, owner, editor *laraveltest.Client) projectAppearance {
	t.Helper()

	page := owner.Get("/admin").AssertOK().AssertInertia("Flint/Dashboard")
	page.AssertProp("appearance.project.palette", "ocean").
		AssertProp("appearance.project.fill", "palette").
		AssertProp("appearance.mode", "system").
		AssertProp("appearance.canEditProject", true)
	defaults := page.Prop[projectAppearance]("appearance.project")
	owner.Get(appearanceURL).AssertOK().AssertInertia("Flint/Settings/Index").AssertProp("settingsSection", "appearance")
	editor.Get(appearanceURL).AssertOK().AssertProp("appearance.canEditProject", false)

	draft := projectAppearance{
		Palette: "violet", Fill: "gradient", Start: "#1a2b3c", End: "#4d5e6f", Revision: defaults.Revision,
	}
	editor.PatchJSON(appearanceURL, draft).AssertStatus(http.StatusForbidden)
	invalid := draft
	invalid.Start = "#zzzzzz"
	owner.PatchJSON(appearanceURL, invalid).AssertStatus(http.StatusUnprocessableEntity)
	invalid = draft
	invalid.Revision = "01"
	owner.PatchJSON(appearanceURL, invalid).AssertStatus(http.StatusUnprocessableEntity)

	saved := owner.PatchJSON(appearanceURL, draft).AssertOK().JSON[appearanceResponse]().Project
	if saved.Palette != "violet" || saved.Fill != "gradient" || saved.Start != "#1A2B3C" || saved.End != "#4D5E6F" ||
		saved.Revision == defaults.Revision {
		t.Fatalf("unexpected normalized project after PATCH: %+v", saved)
	}
	stale := owner.PatchJSON(appearanceURL, draft).AssertStatus(http.StatusConflict).
		AssertHeaderMissing("X-Inertia-Location").JSON[appearanceResponse]().Project
	if stale != saved {
		t.Fatalf("stale revision returns %+v, want current project %+v", stale, saved)
	}
	mode := editor.PostJSON(modeURL, map[string]string{"mode": "dark"}).AssertOK().JSON[personalAppearance]()
	if mode != (personalAppearance{Mode: "dark", ModeRevision: "1"}) {
		t.Fatalf("unexpected first mode write: %+v", mode)
	}
	editor.PostJSON(modeURL, map[string]string{"mode": "sepia"}).AssertStatus(http.StatusUnprocessableEntity)
	editor.Get("/admin").AssertProp("appearance.mode", "dark").AssertProp("appearance.project.fill", "gradient")
	owner.Get("/admin").AssertProp("appearance.mode", "system")

	return saved
}

func checkPersistedAppearance(t *testing.T, owner, editor *laraveltest.Client, expected projectAppearance) {
	t.Helper()

	page := editor.Get("/admin").AssertOK().AssertProp("appearance.mode", "dark").
		AssertProp("appearance.modeRevision", "1")
	if actual := page.Prop[projectAppearance]("appearance.project"); actual != expected {
		t.Fatalf("migrate rerun changed committed appearance to %+v, want %+v", actual, expected)
	}
	editor.PostJSON(modeURL, map[string]string{"mode": "system"}).AssertOK()
	editor.Get("/admin").AssertProp("appearance.mode", "system").AssertProp("appearance.modeRevision", "2")

	fill := owner.PatchJSON(appearanceURL, projectAppearance{
		Palette: "ocean", Fill: "palette", Start: expected.Start, End: expected.End, Revision: expected.Revision,
	}).AssertOK().JSON[appearanceResponse]().Project
	if fill != (projectAppearance{Palette: "ocean", Fill: "palette", Revision: fill.Revision}) {
		t.Fatalf("palette fill reset retained a custom color: %+v", fill)
	}
}
