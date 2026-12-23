package flint_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type facadeScope struct{}

func (facadeScope) FeatureScope() string { return "facade:1" }

type facadeChild struct {
	ID       int64  `db:"id,pk"`
	ParentID int64  `db:"parent_id"`
	Name     string `db:"name"`
}

type facadeActionInput struct {
	Reason string
}

func TestPublicFacadeHelpersAndResourceOptions(t *testing.T) {
	t.Parallel()

	if got := flint.ActionLocale(t.Context()); got != "en" {
		t.Fatalf("ActionLocale default = %q, want en", got)
	}
	if scope := flint.FeatureScopeFor[facadeScope](nil); scope != nil {
		t.Fatal("FeatureScopeFor(nil) must return nil")
	}

	_ = flint.ModelScope(func(q *model.Builder[aliasArticle]) *model.Builder[aliasArticle] { return q })
	_ = flint.HasOne[aliasArticle, facadeChild](
		"child", "Child", "Child",
		func(_ context.Context, q *model.Builder[facadeChild]) *model.Builder[facadeChild] { return q },
		func(c facadeChild) string { return c.Name },
	)
	_ = flint.MorphTo[aliasArticle]("target", "Target", "Target", func(any) string { return "item" })
	morphTarget := flint.MorphOption[facadeChild](
		"child", "Child",
		func(_ context.Context, q *model.Builder[facadeChild]) *model.Builder[facadeChild] { return q },
		func(c facadeChild) string { return c.Name },
	)
	_ = flint.MorphToSelect[aliasArticle]("subject", "Subject", "Subject", []flint.MorphTarget{morphTarget})

	_ = flint.FormAction[aliasArticle, facadeActionInput]("approve", "Approve")
	_ = flint.EffectAction[aliasArticle]("notify", "Notify")
	_ = flint.Computed[aliasArticle, string](
		"summary", []string{"title"},
		func(context.Context, flint.Draft[aliasArticle]) (string, error) { return "ok", nil },
	)
	_ = flint.DynamicChoices[aliasArticle](
		"status", []string{"title"},
		func(context.Context, flint.Draft[aliasArticle]) ([]resource.Choice, error) { return nil, nil },
	)
	_ = flint.DependentRelation[aliasArticle, facadeChild](
		"child_id", []string{"status"},
		func(_ context.Context, _ flint.Draft[aliasArticle], q *model.Builder[facadeChild]) *model.Builder[facadeChild] {
			return q
		},
	)
	_ = flint.Repeater[aliasArticle, facadeChild]("children", "Children")

	inline := flint.Inline("meta", "Meta", "title")
	if !inline.SaveIndependently || !inline.Inline {
		t.Fatalf("Inline section flags = %+v, want SaveIndependently & Inline", inline)
	}
	trans := flint.Translations(func(field, locale string) string { return field + "_" + locale }, "en", "ru")
	if len(trans.Locales) != 2 {
		t.Fatalf("Translations locales = %v, want 2", trans.Locales)
	}

	// Verify Resource.WithOptions copies every optional field cleanly.
	res := (flint.Resource[aliasArticle]{
		Key: "articles", Title: "Articles", Fields: []flint.Field{fields.Text("title", "Title")},
	}).WithOptions(flint.ModelOptions[aliasArticle]{
		Translations:          trans,
		Wizard:                &flint.Wizard[aliasArticle]{},
		MediaScope:            func(q *model.Builder[aliasArticle]) *model.Builder[aliasArticle] { return q },
		AuthorizeFields:       func(context.Context) (resource.FieldPolicy, error) { return resource.FieldPolicy{}, nil },
		AuthorizeRecordFields: func(context.Context, aliasArticle) (resource.FieldPolicy, error) { return resource.FieldPolicy{}, nil },
		DefaultFilters:        map[string]string{"status": "draft"},
		ListScope: func(context.Context, map[string]string) (crud.Predicate[aliasArticle], error) {
			return func(q *model.Builder[aliasArticle]) *model.Builder[aliasArticle] { return q }, nil
		},
		RelationManagers: []flint.RelationManager[aliasArticle]{},
		Reactive:         []flint.Reaction[aliasArticle]{},
		Repeaters:        []flint.Group[aliasArticle]{},
	})
	if res.Translations == nil || res.Wizard == nil || res.MediaScope == nil ||
		res.AuthorizeFields == nil || res.AuthorizeRecordFields == nil ||
		res.DefaultFilters["status"] != "draft" || res.ListScope == nil ||
		res.RelationManagers == nil || res.Reactive == nil || res.Repeaters == nil {
		t.Fatalf("WithOptions did not preserve optional resource fields: %+v", res)
	}

	// Direct page descriptor helpers fail closed on nil request.
	if _, err := flint.DescribeAction(nil, "articles", "approve", nil); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("DescribeAction(nil) = %v, want ErrForbidden", err)
	}
	if _, err := flint.DescribeBatchEdit(nil, "articles", nil); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("DescribeBatchEdit(nil) = %v, want ErrForbidden", err)
	}
}

func TestConfigIconsUploadProfilesAndValidation(t *testing.T) {
	t.Parallel()

	// Valid custom icons and upload profiles are cloned defensively and shared in Inertia props.
	mediaTypes := []string{"image/png"}
	cfg := panelConfig()
	cfg.UploadProfiles = map[string]resource.Upload{
		"images": {Directory: "uploads", MediaTypes: mediaTypes},
	}
	cfg.Icons = map[string]flint.IconSpec{
		"spark": {ViewBox: "0 0 24 24", Paths: []string{"M12 2L14 10L22 12L14 14L12 22Z"}},
	}
	panel := flint.New(cfg)
	mediaTypes[0] = "application/octet-stream"

	app := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{panel}})
	app.Get("/admin").AssertOK().AssertProp("icons.spark.viewBox", "0 0 24 24")

	// Invalid icon configurations fail closed at startup.
	invalidIcons := []struct {
		name  string
		icons map[string]flint.IconSpec
		want  string
	}{
		{"blank name", map[string]flint.IconSpec{"  ": {Paths: []string{"M0 0"}}}, "invalid icon name"},
		{"short viewbox", map[string]flint.IconSpec{"a": {ViewBox: "0 0 24", Paths: []string{"M0 0"}}}, "invalid viewBox"},
		{"non-numeric viewbox", map[string]flint.IconSpec{"a": {ViewBox: "0 0 24 px", Paths: []string{"M0 0"}}}, "invalid viewBox"},
		{"empty paths", map[string]flint.IconSpec{"a": {ViewBox: "0 0 24 24"}}, "1–32 SVG paths"},
		{"invalid path data", map[string]flint.IconSpec{"a": {Paths: []string{"<script>alert(1)</script>"}}}, "invalid SVG path"},
	}
	for _, tc := range invalidIcons {
		bad := panelConfig()
		bad.Icons = tc.icons
		assertStartupError(t, flint.New(bad), tc.want)
	}

	// Duplicate NotificationPreferences, multiple IndependentAuth configs, and non-local URLs fail closed.
	assertStartupError(t, flint.New(
		panelConfig(),
		flint.NotificationPreferences(flint.NotificationPreferencesConfig{}),
		flint.NotificationPreferences(flint.NotificationPreferencesConfig{}),
	), "duplicate NotificationPreferences")

	assertStartupError(t, flint.New(
		panelConfig(),
		flint.IndependentAuth(flint.IndependentAuthConfig{}, flint.IndependentAuthConfig{}),
	), "at most one IndependentAuthConfig")

	badHome := panelConfig()
	badHome.HomeURL = "https://external.example/home"
	assertStartupError(t, flint.New(badHome), "local absolute paths")

	// Invalid table prefix via environment fails closed at Register.
	badPrefixPanel := flint.New(panelConfig())
	if _, err := laravel.New(laravel.Options{
		Env:      config.NewEnv(map[string]string{"APP_ENV": "testing", "FLINT_TABLE_PREFIX": "bad-prefix!"}),
		Packages: []laravel.Package{badPrefixPanel},
	}); err == nil {
		t.Fatal("expected invalid FLINT_TABLE_PREFIX to fail startup")
	}
}

func TestInstallAndLocalClientAssetResolution(t *testing.T) {
	// Subtest uses t.Setenv for FLINT_UI_DIST, so keep this test sequential.
	installDir := t.TempDir()
	written, err := flint.Install(t.Context(), flint.InstallOptions{
		Client:   flint.React,
		Auth:     "host",
		BasePath: "/admin",
		Dir:      installDir,
		Package:  "admin",
	})
	if err != nil {
		t.Fatalf("Install failed: %v", err)
	}
	if len(written) == 0 {
		t.Fatal("Install returned no written files")
	}

	// Unsupported client with nil ClientFS fails with actionable flint-assets guidance.
	unsupported := flint.New(flint.Config{
		Client:    flint.Client("custom-missing"),
		Authorize: func(context.Context, flint.Principal) error { return nil },
	})
	assertStartupError(t, unsupported, "no client assets configured")

	// FLINT_UI_DIST resolves a local react dist directory when ClientFS is nil.
	distRoot := t.TempDir()
	reactDir := filepath.Join(distRoot, "react")
	if err := os.MkdirAll(reactDir, 0o750); err != nil {
		t.Fatal(err)
	}
	manifest := `{"client":"react","contract":9,"components":[],` +
		`"pages":["Flint/Root","Flint/Error","Flint/Dashboard"],` +
		`"slots":[],"capabilities":[],"entry":"app.js"}`
	if err := os.WriteFile(filepath.Join(reactDir, "flint-manifest.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(reactDir, "app.js"), []byte("console.log('ok');\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(reactDir, "style.css"), []byte("body{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FLINT_UI_DIST", distRoot)

	distPanel := flint.New(flint.Config{
		Client:    flint.React,
		Authorize: func(context.Context, flint.Principal) error { return nil },
	})
	app := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{distPanel}})
	user := exampleUser("99")
	body := app.ActingAs(&user).Get("/admin").AssertOK().Body
	if !strings.Contains(body, "/vendor/flint/app.js") {
		t.Fatalf("expected FLINT_UI_DIST asset in response:\n%s", body)
	}
}
