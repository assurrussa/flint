package main_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/examples/starter/database/seeders"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/internal/appearance"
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
			checkThemeOverrides(t, persisted.ActingAs(&owner), persisted.ActingAs(&editor))
			persisted.ActingAs(&owner).Get(categoriesURL).AssertInertia("Flint/Resources/Index").AssertSee(category.Name)
		})
	}
}

func TestThemeOverridesUpgradesExistingProject(t *testing.T) {
	t.Parallel()
	options := databaseOptions(t, "sqlite")
	legacy := options
	legacy.Packages = nil
	client := laraveltest.New(t, legacy)
	ctx := client.Context()
	migrator := db.Migrator{DB: db.From(ctx), Migrations: []db.Migration{appearance.ProjectMigration}}
	if _, err := migrator.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("flint_appearance").WhereEq("id", 1).Update(ctx, db.Values{
		"palette": "graphite", "fill": "solid", "start_color": "#61718A", "revision": 8,
	}); err != nil {
		t.Fatal(err)
	}

	current := laraveltest.New(t, options)
	current.Command("migrate --force").AssertSuccessful()
	owner := &models.User{ID: 1, Admin: true, Email: seeders.DemoEmail}
	current.ActingAs(owner).Get(appearanceURL).AssertOK().
		AssertProp("appearance.project.palette", "graphite").AssertProp("appearance.project.fill", "solid").
		AssertProp("appearance.project.start", "#61718A").AssertProp("appearance.project.revision", "8").
		AssertPropMissing("appearance.project.light").AssertPropMissing("appearance.project.dark")
}

func checkThemeOverrides(t *testing.T, owner, editor *laraveltest.Client) {
	t.Helper()

	page := owner.Get(appearanceURL).AssertOK()
	baseline := page.Prop[projectAppearance]("appearance.project")
	theme := struct {
		projectAppearance
		Light *appearance.ModeTheme `json:"light"`
		Dark  *appearance.ModeTheme `json:"dark"`
	}{projectAppearance: baseline}
	theme.Light = &appearance.ModeTheme{
		Accent: "#345a8f", Link: "#264977",
		Background: &appearance.Background{Fill: "gradient", Start: "#ecefff", End: "#ffffff", Intensity: new(0)},
	}
	theme.Dark = &appearance.ModeTheme{Background: &appearance.Background{
		Fill: "solid", Start: "#1c2535", End: "#213b51", Intensity: new(100),
	}}
	editor.PatchJSON(appearanceURL, theme).AssertStatus(http.StatusForbidden)
	invalid := theme
	invalid.Light = &appearance.ModeTheme{
		Link: "#12", Background: &appearance.Background{Fill: "gradient", Start: "#FFFFFF", Intensity: new(-1)},
	}
	invalid.Dark = &appearance.ModeTheme{Background: &appearance.Background{Fill: "solid", Start: "#112233", Intensity: new(101)}}
	failed := owner.PatchJSON(appearanceURL, invalid).AssertStatus(http.StatusUnprocessableEntity).JSON[struct {
		ErrorCodes map[string]string `json:"errorCodes"`
	}]()
	if failed.ErrorCodes["light.link"] != "invalid_color" || failed.ErrorCodes["light.background.end"] != "invalid_color" {
		t.Fatalf("expected mode-specific color validation, got %v", failed.ErrorCodes)
	}
	for _, key := range []string{"light.background.intensity", "dark.background.intensity"} {
		if failed.ErrorCodes[key] != "invalid_background_intensity" {
			t.Fatalf("expected intensity validation for %s, got %v", key, failed.ErrorCodes)
		}
	}

	saved := owner.PatchJSON(appearanceURL, theme).AssertOK().
		AssertJSONPath("notification.type", "success").
		AssertJSONPath("project.light.accent", "#345A8F").AssertJSONPath("project.light.background.end", "#FFFFFF").
		AssertJSONPath("project.dark.background.start", "#1C2535").AssertJSONPath("project.dark.background.end", "")
	owner.PatchJSON(appearanceURL, theme).AssertStatus(http.StatusConflict).
		AssertJSONPath("project.light.link", "#264977").AssertJSONPath("project.dark.background.start", "#1C2535")
	owner.PatchJSON(appearanceURL, baseline).AssertStatus(http.StatusConflict).AssertJSONPath("project.light.link", "#264977")
	baseOnly := saved.JSON[appearanceResponse]().Project
	theme.Revision = baseOnly.Revision
	owner.PatchJSON(appearanceURL, theme).AssertOK().
		AssertJSONPath("project.revision", baseOnly.Revision).AssertDontSee(`"notification"`)
	owner.PatchJSON(appearanceURL, baseOnly).AssertOK().
		AssertJSONPath("project.revision", baseOnly.Revision).AssertDontSee(`"notification"`).
		AssertJSONPath("project.light.link", "#264977").AssertJSONPath("project.dark.background.start", "#1C2535")
	baseOnly.Palette = "emerald"
	owner.PatchJSON(appearanceURL, baseOnly).AssertOK().AssertJSONPath("project.light.link", "#264977")
	page = owner.Get(appearanceURL).AssertOK().AssertProp("appearance.project.palette", "emerald").
		AssertProp("appearance.project.dark.background.start", "#1C2535").
		AssertProp("appearance.project.light.background.intensity", 0).
		AssertProp("appearance.project.dark.background.intensity", 100)
	owner.PatchJSON(appearanceURL, map[string]any{
		"palette": "emerald", "fill": "palette", "revision": page.Prop[string]("appearance.project.revision"),
		"light": appearance.ModeTheme{Background: &appearance.Background{Fill: "solid", Start: "#ACCDEF"}},
	}).AssertOK()
	page = owner.Get(appearanceURL).AssertOK().AssertProp("appearance.project.light.background.start", "#ACCDEF").
		AssertPropMissing("appearance.project.light.background.intensity").
		AssertProp("appearance.project.dark.background.intensity", 100)
	owner.PatchJSON(appearanceURL, map[string]any{
		"palette": "ocean", "fill": "palette", "revision": page.Prop[string]("appearance.project.revision"),
		"light": map[string]any{}, "dark": map[string]any{},
	}).AssertOK()
	owner.Get(appearanceURL).AssertOK().AssertPropMissing("appearance.project.light").AssertPropMissing("appearance.project.dark")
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
	page.AssertProp("appearance.project.palette", "flint").
		AssertProp("appearance.project.fill", "palette").
		AssertProp("appearance.mode", "system").
		AssertProp("appearance.canEditProject", true)
	defaults := page.Prop[projectAppearance]("appearance.project")
	owner.PatchJSON(appearanceURL, defaults).AssertOK().
		AssertJSONPath("project.revision", defaults.Revision).AssertDontSee(`"notification"`)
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

	saved := owner.PatchJSON(appearanceURL, draft).AssertOK().
		AssertJSONPath("notification.type", "success").JSON[appearanceResponse]().Project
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
