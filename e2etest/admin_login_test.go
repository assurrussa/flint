package e2etest_test

import (
	"net/http"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/adminauth"
)

func TestIndependentAuthRejectsConflictingConfiguration(t *testing.T) {
	cases := []struct {
		name   string
		modify func(*flint.Config)
		env    map[string]string
		module flint.Module
		want   string
	}{
		{name: "host session cookie", env: map[string]string{"SESSION_COOKIE": "flint_admin_session"}, want: "session cookie"},
		{
			name: "host session table",
			env: map[string]string{
				"SESSION_DRIVER": "database", "SESSION_TABLE": "OFFICE_ADMIN_SESSIONS", "FLINT_TABLE_PREFIX": "office_",
			},
			want: "session table",
		},
		{
			name: "other login",
			modify: func(cfg *flint.Config) {
				cfg.LoginURL = "/login"
			},
			want: "uses /admin/login",
		},
		{
			name: "custom resolver",
			modify: func(cfg *flint.Config) {
				cfg.ResolvePrincipal = func(*web.Request) (flint.Principal, bool, error) { return flint.Principal{}, false, nil }
			},
			want: "supplies its own principal resolver",
		},
		{
			name: "reserved route",
			module: flint.Module{
				ID: "host.login",
				Routes: []flint.Route{{
					Path: "/login", Method: http.MethodGet, Handler: func(*web.Request) *web.Response { return web.NoContent() },
				}},
			},
			want: "reserves /admin/login",
		},
	}
	for _, scenario := range cases {
		t.Run(scenario.name, func(t *testing.T) {
			var cfg flint.Config
			if scenario.modify != nil {
				scenario.modify(&cfg)
			}
			modules := []flint.Module{adminauth.Module()}
			if scenario.module.ID != "" {
				modules = append(modules, scenario.module)
			}
			_, err := laravel.Migrations(laravel.Options{
				Env:      config.NewEnv(scenario.env),
				Packages: []laravel.Package{flint.New(cfg, modules...)},
			})
			if err == nil || !strings.Contains(err.Error(), scenario.want) {
				t.Fatalf("registration returned %v, want %q", err, scenario.want)
			}
		})
	}
}
