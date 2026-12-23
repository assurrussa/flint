package main

import (
	"net/http"
	"slices"

	"example.test/flint-consumer/bootstrap"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/inbox"
)

// Keep the host's sign-in, policies and Laravel lifecycle. The complete panel
// below uses neither the standard preset nor a single resource registration.
func runCustomPages(env *config.Env) error {
	host, panel := bootstrap.BuildWithModules(env.With(map[string]string{
		"FLINT_BASE_PATH": compositionBase, "FLINT_INDEPENDENT_AUTH": "false",
	}), func([]flint.Module) []flint.Module {
		return []flint.Module{
			flint.Sidebar(), flint.Breadcrumbs(),
			inbox.Module(inbox.Options{ResolveReference: reviewLink}),
			flint.NavigationBadges(reviewBadge),
			analyticsPage(), reviewsPage(), reviewDetailPage(),
		}
	})
	host.Migrations = append(host.Migrations, db.Migration{Name: "2026_12_15_120000_create_reviews", Run: createReviews})
	host.Seeders = append(slices.Clone(host.Seeders), laravel.Seeder{Name: "reviews", Run: seedReviews})
	return panel.Run(host)
}

func analyticsPage() flint.Module {
	return flint.Page(flint.PageOptions{
		ID: "analytics", Path: "/analytics", Title: "Analytics", Component: "Analytics",
		Load: func(r *web.Request) (any, error) {
			return map[string]any{
				"description": "Visits to the public site, grouped by day and source.",
				"metricsUrl":  flint.PanelURL(r, "/analytics/metrics"),
				"metrics":     visits("week"),
			}, nil
		},
		API: []flint.Route{{Method: http.MethodGet, Path: "/analytics/metrics", Handler: func(r *web.Request) *web.Response {
			period := r.URL.Query().Get("period")
			if period != "week" && period != "fortnight" {
				return web.Abort(http.StatusUnprocessableEntity)
			}
			return web.JSON(visits(period))
		}}},
	})
}

// Both the initial document and partial updates use the same report. The
// application can replace these sample counts with its own analytics service.
func visits(period string) map[string]any {
	daily := []int{42, 56, 39, 75, 68, 33, 51, 71, 95, 61, 106, 123, 84, 90}
	if period == "week" {
		daily = daily[7:]
	}
	total := 0
	for _, day := range daily {
		total += day
	}
	search, referral := total*54/100, total*28/100
	return map[string]any{
		"period": period, "daily": daily, "peak": slices.Max(daily), "total": total,
		"sources": []map[string]any{
			{"name": "Search", "visits": search},
			{"name": "Referrals", "visits": referral},
			{"name": "Direct", "visits": total - search - referral},
		},
	}
}
