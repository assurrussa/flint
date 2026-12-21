package main

import (
	"slices"
	"strconv"
	"testing"

	"go.laravel.com/config"
)

func TestAnalyticsSources(t *testing.T) {
	oauth := []string{
		"2026_12_21_010001_create_flint_analytics_bindings",
		"2026_12_21_010002_create_flint_analytics_reports",
		"2026_12_21_020001_create_flint_analytics_grants",
		"2026_12_21_020002_create_flint_analytics_attempts",
		"2026_12_21_030001_add_flint_analytics_retry_after",
	}
	for _, tc := range []struct {
		name        string
		ga4, search bool
		migrations  []string
		permissions int
	}{
		{"disabled", false, false, nil, 0},
		{"ga4", true, false, oauth, 2},
		{"search", false, true, oauth, 2},
		{"both", true, true, oauth, 2},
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
			names := make([]string, len(module.Migrations))
			for i, migration := range module.Migrations {
				names[i] = migration.Name
			}
			slices.Sort(names)
			if !slices.Equal(names, tc.migrations) || len(module.Permissions) != tc.permissions {
				t.Fatalf("unexpected registration: migrations %v, permissions %d", names, len(module.Permissions))
			}
		})
	}
}
