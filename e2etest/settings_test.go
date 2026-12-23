package e2etest_test

import (
	"encoding/base64"
	"net/http"
	"path/filepath"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/inertia"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	flintaccess "github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/profile"
	"github.com/assurrussa/flint/resource"
)

const (
	hubPath       = "/admin/settings"
	interfaceURL  = hubPath + "/interface"
	appearanceURL = hubPath + "/appearance"
	profileURL    = hubPath + "/profile"
	hubPage       = "Flint/Settings/Index"
)

func TestSettingsOptionalSections(t *testing.T) {
	cases := []struct {
		name          string
		contribution  flint.Module
		firstPage     string
		firstSection  string
		firstRenderer string
	}{
		{"theme", flint.PersonalTheme(), interfaceURL, "interface", "flint.settings.theme"},
		{"language", flint.Locale(), interfaceURL, "interface", "flint.settings.locale"},
		{"project appearance", flint.ProjectAppearance(nil), appearanceURL, "appearance", "flint.settings.appearance"},
		{"custom appearance", flint.Module{ID: "host.appearance", Settings: []flint.Setting{{
			ID: "host.appearance", Group: flint.SettingAppearance, Title: "Custom Appearance", Component: "host.first",
		}}}, appearanceURL, "appearance", "host.first"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := newSettingsClient(t, flint.Dashboard(), flint.Settings(), tc.contribution, flint.Breadcrumbs(), flint.Search())
			client.Command("migrate --force").AssertSuccessful()
			client.WithoutRedirects().Get(hubPath).AssertStatus(http.StatusFound).AssertRedirect(tc.firstPage)
			visit := client.WithHeader("X-Inertia", "true").WithoutRedirects()
			version := visit.Get(hubPath).AssertStatus(http.StatusConflict).Header.Get("X-Inertia-Version")
			visit.WithHeader("X-Inertia-Version", version).Get(hubPath).
				AssertStatus(http.StatusFound).AssertRedirect(tc.firstPage).AssertHeaderMissing("X-Inertia-Location")
			client.Get(tc.firstPage).AssertOK().AssertInertia(hubPage).AssertProp("settingsSection", tc.firstSection).
				AssertProp("settingsItems.0.component", tc.firstRenderer).AssertPropMissing("settingsItems.1").
				AssertProp("activeUrl", hubPath).AssertProp("navigation.1.url", hubPath).AssertPropMissing("navigation.2").
				AssertProp("breadcrumbs.0.url", "/admin").AssertProp("breadcrumbs.1.url", hubPath)
			client.Get(profileURL).AssertOK().AssertInertia("Flint/Settings/Profile").AssertProp("profile.settingsUrl", hubPath).
				AssertProp("activeUrl", "").AssertProp("breadcrumbs.1.title", "Profile").AssertProp("searchItems.1.url", profileURL)
			dashboard := client.Get("/admin").AssertOK().AssertInertia("Flint/Dashboard").
				AssertProp("activeUrl", "/admin").AssertPropMissing("settingsItems")
			if tc.firstSection == "appearance" {
				dashboard.AssertProp("appearanceSettingsUrl", appearanceURL)
			} else {
				dashboard.AssertPropMissing("appearanceSettingsUrl")
			}
		})
	}
}

func TestSettingsEmptyAndLegacy(t *testing.T) {
	t.Parallel()
	empty := newSettingsClient(t, flint.Settings())
	empty.Get(hubPath).AssertStatus(http.StatusNotFound)
	empty.Get(interfaceURL).AssertStatus(http.StatusNotFound)
	empty.Get(appearanceURL).AssertStatus(http.StatusNotFound)
	empty.Get(profileURL).AssertOK().AssertInertia("Flint/Settings/Profile").AssertPropMissing("profile.settingsUrl").
		AssertPropMissing("navigation.1").AssertProp("activeUrl", "")

	legacy := newSettingsClient(t, flint.Dashboard(), flint.ProjectAppearance(nil), flint.PersonalTheme(), flint.Locale())
	legacy.Command("migrate --force").AssertSuccessful()
	legacy.Get(hubPath).AssertStatus(http.StatusNotFound)
	legacy.Get(appearanceURL).AssertOK().AssertInertia("Flint/Settings/Appearance").AssertPropMissing("settingsItems").
		AssertProp("navigation.1.url", appearanceURL).AssertProp("activeUrl", appearanceURL)
	legacy.Get(profileURL).AssertOK().AssertProp("profile.settingsUrl", appearanceURL)
	legacy.Get("/admin").AssertOK().AssertProp("appearanceSettingsUrl", appearanceURL)
}

func TestSettingsDeniedAppearanceHasNoStandaloneFallback(t *testing.T) {
	t.Parallel()
	appearance := flint.ProjectAppearance(nil)
	appearance.Settings[0].Authorize = func(*web.Request) error { return resource.ErrForbidden }
	client := newSettingsClient(t, flint.Dashboard(), flint.Settings(), flint.Locale(), appearance)
	client.Command("migrate --force").AssertSuccessful()
	client.Get(appearanceURL).AssertStatus(http.StatusNotFound).AssertInertia("Flint/Error").AssertProp("activeUrl", "")
	client.Get(interfaceURL).AssertOK().AssertProp("settingsItems.0.id", "flint.settings.locale").
		AssertPropMissing("settingsItems.1").AssertPropMissing("navigation.2")
	client.WithoutRedirects().Get(hubPath).AssertRedirect(interfaceURL)
	client.Get("/admin").AssertOK().AssertPropMissing("appearanceSettingsUrl")
}

func TestDashboardUsesHostAppearanceDestination(t *testing.T) {
	t.Run("own destination", func(t *testing.T) {
		checkDashboardHostAppearance(t, "/settings/appearance")
	})
	t.Run("shared destination", func(t *testing.T) {
		checkDashboardHostAppearance(t, "/host/preferences")
	})
}

func checkDashboardHostAppearance(t *testing.T, navPath string) {
	t.Helper()
	const destination = "host.appearance"
	const path = "/settings/appearance"
	const page = "Flint/Settings/Appearance"
	cfg := panelConfig()
	cfg.BasePath = "/staff"
	ownerOnly := func(r *web.Request) error {
		if r.Header.Get("X-Test-Role") == "owner" {
			return nil
		}
		return resource.ErrForbidden
	}
	hostAppearance := flint.Module{
		ID: destination, Pages: []string{page},
		Routes: []flint.Route{{
			Method: http.MethodGet, Path: path, Page: page, Destination: destination,
			Handler: func(r *web.Request) *web.Response {
				if err := ownerOnly(r); err != nil {
					return web.Abort(http.StatusForbidden)
				}
				return inertia.Render(page)
			},
		}},
		Navigation: []flint.Navigation{{
			ID: destination, Path: navPath, Title: "Host appearance", Parent: flint.HomeDestination,
			Authorize: ownerOnly,
		}},
	}
	if navPath != path {
		navRoute := hostAppearance.Routes[0]
		navRoute.Path = navPath
		hostAppearance.Routes = append(hostAppearance.Routes, navRoute)
	}
	panel := flint.New(cfg, flint.Dashboard(), flint.Settings(), hostAppearance)
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "flint_"))
	client.Get("/staff").AssertOK().AssertInertia("Flint/Dashboard").AssertPropMissing("appearanceSettingsUrl")
	client.Get("/staff" + path).AssertStatus(http.StatusForbidden)
	owner := client.WithHeader("X-Test-Role", "owner")
	dashboard := owner.Get("/staff").AssertOK().AssertInertia("Flint/Dashboard")
	if navPath == path {
		dashboard.AssertProp("appearanceSettingsUrl", "/staff"+path)
	} else {
		dashboard.AssertPropMissing("appearanceSettingsUrl")
	}
	owner.Get("/staff" + path).AssertOK().AssertInertia(page)
}

func TestSettingsHostContributions(t *testing.T) {
	t.Parallel()
	const hostSecurity = "/auth/security?from=flint#password"
	ownerOnly := func(r *web.Request) error {
		if r.Header.Get("X-Test-Role") == "owner" {
			return nil
		}

		return resource.ErrForbidden
	}
	security := flint.Module{ID: "host.security", Settings: []flint.Setting{
		{ID: "host.security", Group: flint.SettingSecurity, Title: "Security", URL: hostSecurity, Authorize: ownerOnly},
	}}
	securityOnly := newSettingsClient(t, flint.Settings(), security)
	securityOnly.Get(profileURL).AssertOK().AssertPropMissing("profile.settingsUrl").AssertPropMissing("navigation.1")
	securityOnly.WithHeader("X-Test-Role", "owner").Get(profileURL).AssertOK().
		AssertProp("profile.settingsUrl", hubPath).AssertProp("navigation.1.url", hubPath)
	securityOnly.Get(hubPath).AssertStatus(http.StatusNotFound)
	securityOnly.WithHeader("X-Test-Role", "owner").WithoutRedirects().Get(hubPath).AssertRedirect(hostSecurity)

	controls := flint.Module{
		ID: "host.interface", Settings: []flint.Setting{
			{ID: "host.last", Group: flint.SettingInterface, Title: "Last", Component: "host.first", Order: 3},
			{ID: "host.middle", Group: flint.SettingInterface, Title: "Middle", Component: "host.first", Order: 3},
			{ID: "host.private", Group: flint.SettingInterface, Title: "Private", Component: "host.first", Authorize: ownerOnly},
		},
		Share: func(_ *web.Request, state *flint.PanelState) error {
			state.SlotProps["host.private"] = inertia.Props{"label": "Owner's control"}

			return nil
		},
	}
	client := newSettingsClient(t, controls, flint.Settings(), security)
	client.Get(interfaceURL).AssertOK().AssertProp("settingsItems.0.id", "host.last").
		AssertProp("settingsItems.1.id", "host.middle").AssertPropMissing("settingsItems.2").AssertPropMissing("slotProps")
	page := client.WithHeader("X-Test-Role", "owner").Get(interfaceURL).AssertOK()
	page.AssertProp("settingsItems.0.id", "host.private").AssertProp("settingsItems.1.url", hostSecurity)
	props := page.Prop[map[string]map[string]string]("slotProps")
	if props["host.private"]["label"] != "Owner's control" {
		t.Fatalf("missing control data: %v", props)
	}
}

func TestProjectSettingUsesPanelDestinationPolicy(t *testing.T) {
	t.Parallel()
	const target = "/admin/review"
	checks := 0
	review := flint.Module{
		ID: "catalog.review",
		Routes: []flint.Route{(flint.Route{
			Method: http.MethodGet, Path: "/review", Page: "Host/Report",
			Authorize: func(r *web.Request) error {
				checks++
				if r.Header.Get("X-Test-Role") == "owner" {
					return nil
				}
				return resource.ErrForbidden
			},
		}).WithNavigation(flint.Navigation{ID: "catalog.review", Title: "Review", Hidden: true})},
		Settings: []flint.Setting{{
			ID: "catalog.review", Group: flint.SettingProject, Title: "Review", URL: target,
		}},
	}
	client := newSettingsClient(t, review, flint.Settings())
	client.WithoutRedirects().Get(hubPath).AssertStatus(http.StatusNotFound)
	client.Get(profileURL).AssertOK().AssertPropMissing("profile.settingsUrl")
	client.Get(target).AssertStatus(http.StatusForbidden)
	checks = 0
	client.WithHeader("X-Test-Role", "owner").WithoutRedirects().Get(hubPath).AssertRedirect(target)
	if checks != 1 {
		t.Fatalf("expected one shared navigation decision, got %d", checks)
	}
}

func TestSettingsValidation(t *testing.T) {
	component := func(id, renderer string) flint.Setting {
		return flint.Setting{ID: id, Title: "Control", Group: flint.SettingInterface, Component: renderer}
	}
	for _, tc := range []struct {
		name  string
		items []flint.Setting
		want  string
	}{
		{
			"duplicate",
			[]flint.Setting{component("host.first", "host.first"), component("host.first", "host.last")},
			"duplicate setting",
		},
		{"missing renderer", []flint.Setting{component("host.missing", "host.missing")}, "requires settings component"},
		{"unknown group", []flint.Setting{{ID: "host.control", Title: "Control", Group: "unknown"}}, "unknown group"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			module := flint.Module{ID: "host.controls", Settings: tc.items}
			assertStartupError(t, flint.New(panelConfig(), flint.Settings(), module), tc.want)
			newSettingsClient(t, module).Get("/admin").AssertOK().AssertPropMissing("settingsItems")
		})
	}
	for _, target := range []string{
		"https://example.test", "//example.test", "/%2Fexample.test", "/%5Cexample.test",
		"javascript:alert(1)", "/admin/section/../settings?from=flint", "/%0d%0aLocation:example.test",
	} {
		t.Run(target, func(t *testing.T) {
			module := flint.Module{ID: "host.security", Settings: []flint.Setting{{
				ID: "host.security", Title: "Security", Group: flint.SettingSecurity, URL: target,
			}}}
			assertStartupError(t, flint.New(panelConfig(), flint.Settings(), module), "requires a local host URL")
		})
	}
}

func TestSettingIDCannotReuseShellSlotID(t *testing.T) {
	t.Parallel()
	module := flint.Module{
		ID:    "host.colliding",
		Slots: []flint.Slot{{ID: "host.first", Position: flint.SlotHeader}},
		Settings: []flint.Setting{{
			ID: "host.first", Title: "Restricted control", Group: flint.SettingInterface, Component: "host.last",
			Authorize: func(*web.Request) error { return resource.ErrForbidden },
		}},
	}
	assertStartupError(t, flint.New(panelConfig(), flint.Settings(), module), "collides with a shell slot ID")
	newSettingsClient(t, module).Get("/admin").AssertOK().AssertProp("slots.header.0.id", "host.first")
}

func newSettingsClient(t *testing.T, modules ...flint.Module) *laraveltest.Client {
	t.Helper()
	modules = append(modules, profile.Module(profile.Options{
		Identity: func(*web.Request) (profile.Identity, error) {
			return profile.Identity{Name: "Settings viewer", Email: "viewer@example.test"}, nil
		},
	}))

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{flint.New(panelConfig(), modules...)}, Drivers: []db.Driver{sqlite.Driver},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "settings.sqlite")}))
}

func TestRolePreviewUsesDeclaredReadOnlySettings(t *testing.T) {
	t.Parallel()
	owner := flint.Principal{Namespace: "staff", Subject: "owner"}
	cfg := panelConfig()
	cfg.ResolvePrincipal = func(*web.Request) (flint.Principal, bool, error) { return owner, true, nil }
	access := flintaccess.Module(flintaccess.Config{Headless: true, Source: readOnlyAccessSource{flintaccess.Snapshot{
		Generation: 1, Members: []flint.Principal{owner}, Superusers: []flint.Principal{owner},
		Roles: []flintaccess.Role{{ID: "reader", Name: "Reader"}},
	}}})
	// The host installs only a custom appearance control, not Flint's
	// project appearance module. Flint still owns the generated section route.
	controls := flint.Module{ID: "host.controls", Settings: []flint.Setting{
		{ID: "host.theme", Title: "Custom Appearance", Group: flint.SettingAppearance, Component: "host.first", ShowReadOnly: true},
		{ID: "host.security", Title: "Host security", Group: flint.SettingSecurity, URL: "/auth/security", ShowReadOnly: true},
	}}
	panel := flint.New(cfg, access, flint.Dashboard(), flint.Settings(), controls, flint.RolePreview())
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "flint_"))
	if err := panel.Access().Start(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)

	client.Get(appearanceURL).AssertOK().AssertProp("settingsItems.0.url", "/auth/security")
	base := "/admin/access/preview/view/reader/" + base64.RawURLEncoding.EncodeToString([]byte("/admin"))
	client.Get(base).AssertOK().AssertInertia("Flint/Dashboard").AssertProp("appearanceSettingsUrl", base+"/settings/appearance")
	client.WithoutRedirects().Get(base + "/settings").AssertRedirect(base + "/settings/appearance")
	client.Get(base+"/settings/appearance").AssertOK().AssertInertia(hubPage).
		AssertProp("settingsItems.0.component", "host.first").AssertPropMissing("settingsItems.1")
}
