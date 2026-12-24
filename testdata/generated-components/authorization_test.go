package components

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/dashboard"
	"github.com/assurrussa/flint/resource"
)

type directory struct{}

func (directory) Load(context.Context) (access.Snapshot, error) {
	manager := flint.Principal{Namespace: "staff", Subject: "manager"}
	return access.Snapshot{
		Generation: 1,
		Members:    []flint.Principal{manager, {Namespace: "staff", Subject: "reader"}},
		Roles: []access.Role{{ID: "editor", Name: "Editor", Permissions: []string{
			"app.forecast.view", "app.widget.stats.view",
		}}},
		Assignments: []access.Assignment{{Principal: manager, RoleID: "editor"}},
	}, nil
}

func TestComponentPolicies(t *testing.T) {
	t.Chdir(os.Getenv("FLINT_GENERATED_APP"))
	if !errors.Is(InsightsPage(nil).Routes[0].Authorize(nil), resource.ErrForbidden) ||
		!errors.Is(PulseWidget(nil).Authorize(nil), resource.ErrForbidden) {
		t.Fatal("a missing host policy must deny access")
	}
	if os.Getenv("FLINT_TEST_GENERATED_COMPONENTS") == "1" {
		if err := os.MkdirAll("flint-ui", 0o755); err != nil {
			t.Fatal(err)
		}
		for _, client := range []flint.Client{flint.React, flint.Vue} {
			t.Run(string(client), func(t *testing.T) {
				t.Parallel()
				exercise(t, client, buildClient(t, client), true)
			})
		}
		return
	}
	// The regular Go suite needs no Node installation.
	exercise(t, flint.React, fstest.MapFS{
		"app.js": {Data: []byte("// stub")}, "style.css": {Data: []byte("/* stub */")},
		"flint-manifest.json": {Data: []byte(`{"client":"react","contract":9,"components":[],
			"pages":["Flint/Root","Flint/Error","Flint/Dashboard","Insights","Forecast","Guide"],
			"slots":["flint.sidebar","app.widget.pulse","app.widget.stats","app.widget.welcome"]}`)},
	}, false)
}

func exercise(t *testing.T, client flint.Client, assets fs.FS, browser bool) {
	t.Helper()
	var documents, widgets, actions int
	authorize := func(r *web.Request) error {
		if member, ok := flint.PrincipalFrom(r.Context()); ok && member.Subject == "manager" {
			return nil
		}
		return resource.ErrForbidden
	}
	api := func(path string) flint.Route {
		return flint.Route{Method: http.MethodGet, Path: path, Handler: func(*web.Request) *web.Response {
			actions++
			return web.JSON(map[string]bool{"ok": true})
		}}
	}
	pages := []flint.Module{InsightsPage(authorize, api("/insights/data")), ForecastPage(api("/forecast/data"))}
	for _, page := range pages {
		load := page.Routes[0].Handler
		page.Routes[0].Handler = func(r *web.Request) *web.Response {
			documents++
			return load(r)
		}
	}
	items := []dashboard.Widget{PulseWidget(authorize), StatsWidget()}
	for i := range items {
		load := items[i].Load
		items[i].Load = func(r *web.Request) (dashboard.WidgetData, error) {
			widgets++
			return load(r)
		}
	}
	panel := flint.New(flint.Config{
		Client: client, ClientFS: assets, BasePath: "/office",
		ResolvePrincipal: func(r *web.Request) (flint.Principal, bool, error) {
			subject := r.Header.Get("X-Test-Viewer")
			return flint.Principal{Namespace: "staff", Subject: subject}, subject != "", nil
		},
		Authorize: func(_ context.Context, p flint.Principal) error {
			if p.Subject == "outsider" {
				return resource.ErrForbidden
			}
			return nil
		},
	}, access.Module(access.Config{Headless: true, Source: directory{}}),
		flint.Dashboard(), flint.Sidebar(), pages[0], pages[1], GuidePage(api("/guide/data")),
		flint.DashboardWidgets(append(items, WelcomeWidget())...))
	app, err := laravel.New(laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_ENV": "testing", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "SESSION_DRIVER": "cookie",
		}),
		Packages: []laravel.Package{panel},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	if err := panel.Access().Start(app.Context(t.Context())); err != nil {
		t.Fatal(err)
	}
	defer panel.Access().Stop()
	ready, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if err := panel.Access().WaitReady(ready); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"app.forecast.view", "app.widget.stats.view"} {
		if !slices.Contains(panel.Access().Permissions(), key) {
			t.Fatalf("missing registered permission %s", key)
		}
	}
	guest := webtest.New(t, app)
	outsider := guest.WithHeader("X-Test-Viewer", "outsider")
	for _, path := range []string{"/office", "/office/guide", "/office/guide/data"} {
		guest.GetJSON(path).AssertStatus(http.StatusUnauthorized)
		outsider.GetJSON(path).AssertForbidden()
	}
	reader := guest.WithHeader("X-Test-Viewer", "reader")
	reader.Get("/office").AssertOK().AssertProp("dashboardWidgets.0.key", "welcome").
		AssertPropMissing("dashboardWidgets.1").AssertProp("navigation.1.id", "app.guide").AssertPropMissing("navigation.2")
	for _, path := range []string{"/office/insights", "/office/forecast"} {
		reader.Get(path).AssertForbidden()
		reader.GetJSON(path + "/data").AssertForbidden()
	}
	if documents != 0 || widgets != 0 || actions != 0 {
		t.Fatalf("denied request ran a loader or endpoint (%d, %d, %d)", documents, widgets, actions)
	}
	reader.Get("/office/guide").AssertOK()
	reader.GetJSON("/office/guide/data").AssertOK()
	manager := guest.WithHeader("X-Test-Viewer", "manager")
	manager.Get("/office").AssertOK().AssertProp("dashboardWidgets.0.key", "pulse").AssertProp("dashboardWidgets.1.key", "stats")
	for _, path := range []string{"/office/insights", "/office/forecast"} {
		manager.Get(path).AssertOK()
		manager.GetJSON(path + "/data").AssertOK()
	}
	if documents != 2 || widgets != 2 || actions != 3 {
		t.Fatalf("missing authorized callback (%d, %d, %d)", documents, widgets, actions)
	}
	if browser {
		server := httptest.NewServer(app)
		defer server.Close()
		webDir := os.Getenv("FLINT_GENERATED_WEB")
		cmd := exec.CommandContext(t.Context(), filepath.Join(webDir, "node_modules/.bin/playwright"),
			"test", "--config", filepath.Join(webDir, "tests"), "generated-components.spec.js",
			"--workers=1", "--reporter=list", "--output", t.TempDir())
		cmd.Env = append(os.Environ(), "FLINT_GENERATED_URL="+server.URL)
		t.Logf("%s", run(t, cmd))
	}
}

func buildClient(t *testing.T, client flint.Client) fs.FS {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "flint-cli")
	build := exec.CommandContext(t.Context(), "go", "build", "-mod=readonly", "-o", bin, "./cmd/flint")
	build.Dir = os.Getenv("FLINT_REPO_ROOT")
	run(t, build)
	prep := exec.CommandContext(t.Context(), bin, "prepare-ui", "--client="+string(client))
	run(t, prep)
	dir := filepath.Join("flint-ui", string(client))
	ext := "tsx"
	if client == flint.Vue {
		ext = "vue"
	}
	vite := fmt.Sprintf(`import { defineConfig } from 'vite'
import { flintBuild } from '@assurrussa/flint-%[1]s/build'
export default defineConfig(() => flintBuild('%[1]s', {
  pagesDir: './pages',
  slots: {
    'app.widget.pulse': './PulseWidget.%[2]s',
    'app.widget.stats': './StatsWidget.%[2]s',
    'app.widget.welcome': './WelcomeWidget.%[2]s',
  },
}))
`, client, ext)
	if err := os.WriteFile(filepath.Join(dir, "vite.config.ts"), []byte(vite), 0o600); err != nil {
		t.Fatal(err)
	}
	pinLocalSDK(t, dir, client)
	for _, args := range [][]string{
		{"install", "--no-audit", "--no-fund", "--prefer-offline"},
		{"run", "typecheck:extensions"},
		{"run", "build"},
	} {
		cmd := exec.CommandContext(t.Context(), "npm", args...)
		cmd.Dir = dir
		run(t, cmd)
		t.Logf("npm %v passed", args)
	}
	return os.DirFS(filepath.Join(dir, "dist"))
}

func pinLocalSDK(t *testing.T, dir string, client flint.Client) {
	t.Helper()
	uiDir := os.Getenv("FLINT_GENERATED_UI")
	if uiDir == "" {
		return
	}
	pkgPath := filepath.Join(dir, "package.json")
	raw, err := os.ReadFile(pkgPath)
	if err != nil {
		t.Fatal(err)
	}
	var pkg map[string]any
	if err := json.Unmarshal(raw, &pkg); err != nil {
		t.Fatal(err)
	}
	pinned := map[string]string{}
	if uiRaw, err := os.ReadFile(filepath.Join(uiDir, "package.json")); err == nil {
		var uiPkg map[string]any
		if json.Unmarshal(uiRaw, &uiPkg) == nil {
			for _, section := range []string{"dependencies", "devDependencies"} {
				if deps, ok := uiPkg[section].(map[string]any); ok {
					for name, version := range deps {
						if text, ok := version.(string); ok {
							pinned[name] = text
						}
					}
				}
			}
		}
	}
	sdkName := "@assurrussa/flint-" + string(client)
	archive := "file:" + filepath.Join(uiDir, "sdk", "flint-"+string(client)+".tgz")
	for _, section := range []string{"dependencies", "devDependencies"} {
		deps, ok := pkg[section].(map[string]any)
		if !ok {
			continue
		}
		for name := range deps {
			if name == sdkName {
				deps[name] = archive
			} else if version, ok := pinned[name]; ok {
				deps[name] = version
			}
		}
	}
	out, err := json.MarshalIndent(pkg, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pkgPath, append(out, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
}

func run(t *testing.T, cmd *exec.Cmd) []byte {
	t.Helper()
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %v\n%s", cmd.Args, err, output)
	}
	return output
}
