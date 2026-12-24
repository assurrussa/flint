package flint_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/vite"

	"github.com/assurrussa/flint"
)

func TestViteDevHMRLocalOnlyAndFailClosedInProduction(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("full suite")
	}

	publicDir := t.TempDir()
	hotFile := filepath.Join(publicDir, "hot")
	const devURL = "http://127.0.0.1:5173"

	// Case 1: APP_ENV=local + hot file present -> React includes ReactRefresh + @vite/client + entry, omits vendor app.js.
	if err := os.WriteFile(hotFile, []byte(devURL+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name           string
		env            string
		client         flint.Client
		hotExists      bool
		entries        []string
		wantHot        bool
		wantRefresh    bool
		wantEntry      string
		wantVendorLink bool
	}{
		{
			name:           "local_react_with_hot",
			env:            "local",
			client:         flint.React,
			hotExists:      true,
			wantHot:        true,
			wantRefresh:    true,
			wantEntry:      devURL + "/app.ts",
			wantVendorLink: false,
		},
		{
			name:           "local_vue_custom_entries",
			env:            "local",
			client:         flint.Vue,
			hotExists:      true,
			entries:        []string{"src/admin.ts", "src/admin.css"},
			wantHot:        true,
			wantRefresh:    false,
			wantEntry:      devURL + "/src/admin.ts",
			wantVendorLink: false,
		},
		{
			name:           "local_without_hot_falls_back_to_vendor",
			env:            "local",
			client:         flint.React,
			hotExists:      false,
			wantHot:        false,
			wantRefresh:    false,
			wantVendorLink: true,
		},
		{
			name:           "production_ignores_hot_fail_closed",
			env:            "production",
			client:         flint.React,
			hotExists:      true,
			wantHot:        false,
			wantRefresh:    false,
			wantVendorLink: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			if tc.hotExists {
				if err := os.WriteFile(filepath.Join(dir, "hot"), []byte(devURL+"\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}

			cfg := flint.Config{
				Client:      tc.client,
				Authorize:   func(context.Context, flint.Principal) error { return nil },
				Vite:        vite.New(dir),
				ViteEntries: tc.entries,
			}
			panel := flint.New(cfg)

			client := laraveltest.New(t, laravel.Options{
				Packages: []laravel.Package{panel},
			}, laraveltest.Env(map[string]string{
				"APP_ENV": tc.env,
				"APP_URL": "http://example.com",
			}))

			user := exampleUser("42")
			body := client.ActingAs(&user).Get("/admin").AssertOK().Body

			if got := strings.Contains(body, devURL+"/@vite/client"); got != tc.wantHot {
				t.Errorf("body contains @vite/client = %v, want %v\nbody:\n%s", got, tc.wantHot, body)
			}
			if got := strings.Contains(body, "/@react-refresh"); got != tc.wantRefresh {
				t.Errorf("body contains @react-refresh = %v, want %v", got, tc.wantRefresh)
			}
			if tc.wantEntry != "" && !strings.Contains(body, tc.wantEntry) {
				t.Errorf("body missing entry %q", tc.wantEntry)
			}
			if got := strings.Contains(body, "/vendor/flint/app.js"); got != tc.wantVendorLink {
				t.Errorf("body contains vendor app.js = %v, want %v", got, tc.wantVendorLink)
			}
		})
	}
}

func TestViteDevHMRBootsWithoutBuiltDistAndServesCustomPage(t *testing.T) {
	t.Parallel()

	hotDir := t.TempDir()
	const devURL = "http://127.0.0.1:5174"
	if err := os.WriteFile(filepath.Join(hotDir, "hot"), []byte(devURL+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	emptyDist := os.DirFS(t.TempDir())

	// APP_ENV=local + active hot file boots without a built dist/flint-manifest.json
	// and serves a brand-new custom page directly via Vite HMR.
	panel := flint.New(flint.Config{
		Client:    flint.React,
		ClientFS:  emptyDist,
		Authorize: func(context.Context, flint.Principal) error { return nil },
		Vite:      vite.New(hotDir),
	}, flint.Page(flint.PageOptions{
		ID: "demo.analytics", Path: "/analytics", Component: "Analytics", Title: "Analytics",
	}))

	app := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{panel},
	}, laraveltest.Env(map[string]string{
		"APP_ENV": "local",
		"APP_URL": "http://example.com",
	}))
	user := exampleUser("42")
	body := app.ActingAs(&user).Get("/admin/analytics").AssertOK().Body
	if !strings.Contains(body, devURL+"/@vite/client") || !strings.Contains(body, devURL+"/app.ts") {
		t.Fatalf("local HMR response missing Vite tags:\n%s", body)
	}

	// APP_ENV=production MUST fail closed when dist/flint-manifest.json is absent,
	// even if Config.Vite and a hot file exist.
	prodPanel := flint.New(flint.Config{
		Client:    flint.React,
		ClientFS:  emptyDist,
		Authorize: func(context.Context, flint.Principal) error { return nil },
		Vite:      vite.New(hotDir),
	})
	if _, err := laravel.New(laravel.Options{
		Packages: []laravel.Package{prodPanel},
		Env:      config.NewEnv(map[string]string{"APP_ENV": "production", "APP_URL": "https://example.com"}),
	}); err == nil {
		t.Fatal("expected production boot without dist/flint-manifest.json to fail closed")
	}
}
