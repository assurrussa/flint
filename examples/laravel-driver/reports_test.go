package reports_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	reports "github.com/assurrussa/flint/examples/laravel-driver"
	"github.com/assurrussa/flint/resource"
)

func environment(store string) *config.Env {
	return config.NewEnv(map[string]string{
		"APP_ENV": "testing", "APP_KEY": strings.Repeat("a", 32),
		"SESSION_DRIVER": "memory", "CACHE_STORE": store,
	})
}

func panelConfig() flint.Config {
	return flint.Config{
		BasePath: "/office",
		ResolvePrincipal: func(r *web.Request) (flint.Principal, bool, error) {
			if staff, _ := r.Session().Value[bool]("staff"); !staff {
				return flint.Principal{Namespace: "reports", Subject: "guest"}, true, nil
			}
			return flint.Principal{Namespace: "reports", Subject: "staff"}, true, nil
		},
		Authorize: func(_ context.Context, principal flint.Principal) error {
			if principal.Subject != "staff" {
				return resource.ErrForbidden
			}
			return nil
		},
	}
}

func TestReportUsesLaravelStore(t *testing.T) {
	for _, tc := range []struct {
		name, store string
		install     bool
		wantCached  bool
	}{
		{"selected", "reports", true, true},
		{"registered but not selected", "discard", true, false},
		{"package removed", "discard", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := "Three orders"
			module := reports.Module(func(context.Context) (string, error) { return body, nil })
			panel := flint.New(panelConfig(), flint.Sidebar(), module)
			options := laravel.Options{Env: environment(tc.store)}
			if tc.install {
				options.Packages = append(options.Packages, reports.Cache{})
			}
			options.Packages = append(options.Packages, panel)
			client := laraveltest.New(t, options)
			const path = "/office/reports"
			client.Get(path).AssertStatus(http.StatusForbidden)
			client.WithSession(map[string]any{"staff": true})
			client.Get(path).AssertOK().AssertInertia("Flint/Info").
				AssertProp("navigation.1.url", path).AssertProp("info.body", body)
			value, found, err := cache.Get[string](client.Context(), "reports:shared-summary")
			if err != nil || found != tc.wantCached || (found && value != body) {
				t.Fatalf("Laravel cache returned %q, found=%t, error=%v", value, found, err)
			}
			body = "Four orders"
			want := body
			if tc.wantCached {
				want = "Three orders"
			}
			client.Get(path).AssertOK().AssertProp("info.body", want)
		})
	}
}

func TestIndependentModulesShareTheInfoPage(t *testing.T) {
	summary := reports.Module(func(context.Context) (string, error) { return "Three orders", nil })
	summary.Package = reports.Cache{}
	about := flint.Module{
		ID: "host.about",
		Routes: []flint.Route{(flint.Route{
			Method: http.MethodGet, Path: "/about", Page: flint.InfoPage,
			Handler: func(r *web.Request) *web.Response {
				return flint.Info(r, "About", "Hello")
			},
		}).WithNavigation(flint.Navigation{ID: "host.about", Title: "About"})},
	}
	panel := flint.New(panelConfig(), flint.Sidebar(), about, summary)
	client := laraveltest.New(t, laravel.Options{Env: environment("reports"), Packages: []laravel.Package{panel}})
	client.WithSession(map[string]any{"staff": true})
	client.Get("/office/reports").AssertOK().AssertProp("info.body", "Three orders")
	client.Get("/office/about").AssertOK().AssertProp("info.body", "Hello")
}

func TestReportModuleRemoved(t *testing.T) {
	panel := flint.New(panelConfig(), flint.Sidebar())
	client := laraveltest.New(t, laravel.Options{
		Env: environment("reports"), Packages: []laravel.Package{reports.Cache{}, panel},
	})
	client.WithSession(map[string]any{"staff": true})
	client.Get("/office").AssertOK().AssertPropMissing("navigation.1")
	client.Get("/office/reports").AssertStatus(http.StatusNotFound)
}

func TestUnregisteredStoreFailsAtStartup(t *testing.T) {
	app, err := laravel.New(laravel.Options{Env: environment("reports")})
	if app != nil {
		t.Cleanup(func() { _ = app.Close() })
	}
	if err == nil || !strings.Contains(err.Error(), "CACHE_STORE") || !strings.Contains(err.Error(), "reports") {
		t.Fatalf("expected CACHE_STORE configuration error, got %v", err)
	}
}
