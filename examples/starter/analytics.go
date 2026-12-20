package main

import (
	"go.laravel.com/config"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/integrations/analytics"
)

func siteAnalytics(env *config.Env) flint.Module {
	const view = "analytics.view"
	reports := analytics.New(analytics.Config{
		Cron:    env.String("FLINT_ANALYTICS_CRON"),
		CanView: func(r *web.Request, _ string) bool { return flint.Can(r, view) },
		Sites: []analytics.Site{{
			ID: "site", Hostname: env.Require("FLINT_ANALYTICS_HOST"), TimeZone: env.Require("FLINT_ANALYTICS_ZONE"),
			GA4: &analytics.GA4{
				Property: env.Require("FLINT_GA4_PROPERTY"), Version: int64(env.Int("FLINT_GA4_VERSION", 1)),
				Account: analytics.ServiceAccount{
					File: env.String("FLINT_GA4_FILE"), JSON: env.String("FLINT_GA4_JSON"),
					Email: env.String("FLINT_GA4_EMAIL"), PrivateKey: env.String("FLINT_GA4_PRIVATE_KEY"),
				},
			},
		}},
	})
	reports.Permissions = []string{view}
	return reports
}
