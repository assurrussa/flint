package bootstrap_test

import (
	"slices"
	"strconv"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint/examples/starter/bootstrap"
)

func TestStarterInspectorRequiresIndependentAccess(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	for _, tc := range []struct {
		name, environment, mode string
		site, access, enabled   bool
	}{
		{"local defaults", "local", "", false, true, true},
		{"development defaults", "development", "", false, true, true},
		{"explicit off", "local", "off", false, true, false},
		{"no Access", "local", "auto", false, false, false},
		{"host login", "local", "auto", true, false, false},
		{"site with realtime Access", "local", "auto", true, true, false},
		{"site with scoped demo", "production", "orders", true, true, false},
		{"no environment", "", "auto", false, true, false},
		{"production defaults", "production", "", false, true, false},
		{"production auto", "production", "auto", false, true, false},
		{"production demo", "production", "orders", false, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			values := map[string]string{
				"APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "APP_URL": "https://panel.example.test",
				"DATABASE_URL": "sqlite::memory:", "SESSION_DRIVER": "database", "APP_BASE_PATH": t.TempDir(),
			}
			if tc.environment != "" {
				values["APP_ENV"] = tc.environment
			}
			if tc.mode != "" {
				values["FLINT_SQL_INSPECTOR"] = tc.mode
			}
			values["FLINT_INDEPENDENT_AUTH"] = strconv.FormatBool(!tc.site)
			values["FLINT_ACCESS"] = strconv.FormatBool(tc.access)
			values["FLINT_REALTIME"] = strconv.FormatBool(tc.site && tc.access)
			options, panel := bootstrap.Build(config.NewEnv(values), bootstrap.DemoVideo{})
			if (options.QueryListener != nil) != tc.enabled {
				t.Fatalf("unexpected SQL query listener, want enabled=%t", tc.enabled)
			}
			// Flint compiles module permissions when Laravel registers the panel.
			laraveltest.New(t, options)
			permissions := panel.Access().Permissions()
			for _, permission := range []string{"inspector.view", "inspector.debug"} {
				if slices.Contains(permissions, permission) != tc.enabled {
					t.Errorf("unexpected registration of %s, want enabled=%t", permission, tc.enabled)
				}
			}
		})
	}
}

func TestStarterTelemetryDefaults(t *testing.T) {
	for _, tc := range []struct{ environment, override, want string }{
		{"local", "", "extended"},
		{"development", "", "extended"},
		{"local", "off", "off"},
		{"production", "", "off"},
		{"production", "basic", "basic"},
		{"", "", "off"},
	} {
		values := map[string]string{"APP_ENV": tc.environment}
		if tc.override != "" {
			values["FLINT_TELEMETRY"] = tc.override
		}
		env := bootstrap.Options(config.NewEnv(values)).Env
		if got := env.String("FLINT_TELEMETRY", "off"); got != tc.want {
			t.Errorf("environment %q override %q: got %q, want %q", tc.environment, tc.override, got, tc.want)
		}
	}
}
