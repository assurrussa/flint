package main_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/database/seeders"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/examples/starter/policies"
	"github.com/assurrussa/flint/integrations/locks"
	"github.com/assurrussa/flint/resource"
)

const architectureLocaleURL = "/admin/locale"

func replaceStarterPanel(t *testing.T, options *laravel.Options, replacement *flint.Panel) {
	t.Helper()
	for index, pkg := range options.Packages {
		if _, ok := pkg.(*flint.Panel); ok {
			options.Packages[index] = replacement
			return
		}
	}
	t.Fatal("starter did not register its Flint panel")
}

func TestCustomTablePrefixDatabaseMatrix(t *testing.T) {
	const prefix = "staff_"

	for _, dialect := range []string{"sqlite", "postgres", "mysql"} {
		t.Run(dialect, func(t *testing.T) {
			options := databaseOptions(t, dialect)
			options.Env = options.Env.With(map[string]string{"FLINT_TABLE_PREFIX": prefix})
			replaceStarterPanel(t, &options, flint.New(flint.Config{Authorize: policies.PanelPrincipal},
				flint.ProjectAppearance(policies.AppearancePrincipal), flint.PersonalTheme(), flint.Locale()))

			var client *laraveltest.Client
			if dialect == "sqlite" {
				client = laraveltest.New(t, options)
				client.Command("migrate --force").AssertSuccessful()
				client.Command("migrate --force").AssertSuccessful()
			} else {
				// Migration IDs are shared with the default-prefix tests. Let Laravel
				// derive a separate fixture database for this installation.
				client = laraveltest.New(t, options, laraveltest.RefreshDatabase)
			}

			for _, suffix := range []string{"appearance", "user_appearance", "user_locale"} {
				assertTable(t, client, prefix+suffix, true)
				assertTable(t, client, "flint_"+suffix, false)
			}
			assertTable(t, client, "users", true)
			assertTable(t, client, prefix+"users", false)
			assertTable(t, client, "migrations", true)
			assertTable(t, client, prefix+"migrations", false)

			owner := client.ActingAs(&models.User{ID: 42, Admin: true, Email: seeders.DemoEmail})
			current := owner.Get(appearanceURL).AssertOK().Prop[projectAppearance]("appearance.project")
			current.Palette = "graphite"
			owner.PatchJSON(appearanceURL, current).AssertOK().AssertJSONPath("project.palette", "graphite")
			owner.PostJSON(modeURL, map[string]string{"mode": "dark"}).AssertOK().AssertJSONPath("modeRevision", "1")
			owner.PostJSON(architectureLocaleURL, map[string]string{"locale": "ru"}).AssertOK().AssertJSONPath("localeRevision", "1")
			owner.Get(appearanceURL).AssertOK().AssertProp("appearance.project.palette", "graphite").
				AssertProp("appearance.mode", "dark").AssertProp("locale", "ru")
		})
	}
}

func TestTablePrefixConfigOverridesEnvironment(t *testing.T) {
	t.Parallel()
	options := databaseOptions(t, "sqlite")
	options.Packages = append([]laravel.Package{locks.Package{}}, options.Packages...)
	options.Env = options.Env.With(map[string]string{"FLINT_TABLE_PREFIX": "environment_"})
	replaceStarterPanel(t, &options, flint.New(
		flint.Config{Authorize: policies.PanelPrincipal, TablePrefix: "configured_"},
		flint.Locale(),
	))
	client := laraveltest.New(t, options)
	if locks.From(client.Context()) == nil {
		t.Fatal("expected the host locks package to remain registered")
	}
	client.Command("migrate --force").AssertSuccessful()
	assertTable(t, client, "configured_user_locale", true)
	assertTable(t, client, "environment_user_locale", false)
}

func TestTablePrefixValidationWithoutStorageModules(t *testing.T) {
	cases := []struct {
		name   string
		prefix string
		want   string
	}{
		{name: "empty environment uses default"},
		{name: "longest portable prefix", prefix: strings.Repeat("p", 43)},
		{name: "reserved space for constraint", prefix: strings.Repeat("p", 44), want: "identifier limit"},
		{name: "quoted leading space", prefix: `" flint_"`, want: "invalid table prefix"},
		{name: "quoted trailing space", prefix: `"flint_ "`, want: "invalid table prefix"},
	}
	for _, scenario := range cases {
		t.Run(scenario.name, func(t *testing.T) {
			options := databaseOptions(t, "sqlite")
			options.Env = options.Env.With(map[string]string{"FLINT_TABLE_PREFIX": scenario.prefix})
			replaceStarterPanel(t, &options, flint.New(flint.Config{Authorize: policies.PanelPrincipal}))
			_, err := laravel.Migrations(options)
			if scenario.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), scenario.want) {
				t.Fatalf("migration registration returned %v, want error containing %q", err, scenario.want)
			}
		})
	}
}

func TestPrincipalKeepsLegacyPreferencesIsolated(t *testing.T) {
	t.Parallel()
	const subject = "42"
	options := databaseOptions(t, "sqlite")
	modules := make([]flint.Module, 0, 3)
	modules = append(modules, flint.PersonalTheme(), flint.Locale())
	replaceStarterPanel(t, &options, flint.New(flint.Config{Authorize: policies.PanelPrincipal}, modules...))
	legacy := laraveltest.New(t, options)
	legacy.Command("migrate --force").AssertSuccessful()

	// Insert rows in the pre-Principal key format with preexisting revisions.
	legacyDigest := sha256.Sum256([]byte(subject))
	legacyKey := hex.EncodeToString(legacyDigest[:])
	insertLegacyPreferences(t, legacy, legacyKey)
	account := &models.User{ID: 42, Admin: true}

	config := flint.Config{
		ResolvePrincipal: func(r *web.Request) (flint.Principal, bool, error) {
			return flint.Principal{Namespace: r.Header.Get("X-Test-Namespace"), Subject: subject}, true, nil
		},
		Authorize: func(ctx context.Context, principal flint.Principal) error {
			inCtx, ok := flint.PrincipalFrom(ctx)
			if !ok || inCtx != principal || principal.Subject != subject {
				return resource.ErrForbidden
			}
			return nil
		},
	}
	profile := flint.Profile(flint.ProfileOptions{
		Identity: func(r *web.Request) (flint.ProfileIdentity, error) {
			principal, ok := flint.PrincipalFrom(r)
			if !ok {
				return flint.ProfileIdentity{}, resource.ErrForbidden
			}
			return flint.ProfileIdentity{Name: principal.Namespace}, nil
		},
	})
	replaceStarterPanel(t, &options, flint.New(config, append(modules, profile)...))
	configured := laraveltest.New(t, options).ActingAs(account)
	staff := configured.WithHeader("X-Test-Namespace", "staff")
	editor := configured.WithHeader("X-Test-Namespace", "editor")

	staff.Get("/admin").AssertOK().AssertProp("profile.name", "staff").
		AssertProp("localeRevision", "0").AssertProp("appearance.modeRevision", "0")
	staff.PostJSON(architectureLocaleURL, map[string]string{"locale": "ru"}).AssertOK()
	staff.PostJSON(modeURL, map[string]string{"mode": "light"}).AssertOK()
	editor.Get("/admin").AssertOK().AssertProp("profile.name", "editor").
		AssertProp("locale", "en").AssertProp("appearance.mode", "system")
	editor.PostJSON(modeURL, map[string]string{"mode": "dark"}).AssertOK()
	staff.Get("/admin").AssertOK().AssertProp("locale", "ru").AssertProp("appearance.mode", "light")
	legacy.ActingAs(account).Get("/admin").AssertOK().AssertProp("locale", "ru").AssertProp("localeRevision", "7").
		AssertProp("appearance.mode", "dark").AssertProp("appearance.modeRevision", "9")
}

func insertLegacyPreferences(t *testing.T, client *laraveltest.Client, key string) {
	t.Helper()

	ctx := client.Context()
	if err := db.Table("flint_user_locale").Insert(ctx, db.Values{"user_key": key, "locale": "ru", "revision": 7}); err != nil {
		t.Fatal(err)
	}
	if err := db.Table("flint_user_appearance").Insert(ctx, db.Values{"user_key": key, "mode": "dark", "revision": 9}); err != nil {
		t.Fatal(err)
	}
}
