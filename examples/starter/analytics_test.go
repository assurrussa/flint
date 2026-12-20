package main

import (
	"strconv"
	"testing"

	"go.laravel.com/config"
)

func TestAnalyticsSources(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		ga4, search             bool
		migrations, permissions int
	}{
		{"disabled", false, false, 0, 0},
		{"ga4", true, false, 4, 2},
		{"search", false, true, 4, 2},
		{"both", true, true, 4, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := config.NewEnv(map[string]string{
				"APP_URL": "https://office.example", "FLINT_ANALYTICS_HOST": "travel.example",
				"FLINT_GA4": strconv.FormatBool(tc.ga4), "FLINT_GA4_OAUTH": "true",
				"FLINT_SEARCH_CONSOLE": strconv.FormatBool(tc.search), "FLINT_SEARCH_CONSOLE_OAUTH": "true",
				"FLINT_GOOGLE_CLIENT_ID": "client", "FLINT_GOOGLE_CLIENT_SECRET": "fixture",
			})
			if tc.ga4 {
				env = env.With(map[string]string{"FLINT_ANALYTICS_ZONE": "UTC"})
			}
			module := siteAnalytics(env)
			if err := env.Err(); err != nil {
				t.Fatal(err)
			}
			if err := module.Validate(); err != nil {
				t.Fatal(err)
			}
			if len(module.Migrations) != tc.migrations || len(module.Permissions) != tc.permissions {
				t.Fatal("wrong source registration")
			}
		})
	}
}
