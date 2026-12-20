package main

import (
	"go.laravel.com/config"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/integrations/analytics"
)

func siteAnalytics(env *config.Env) flint.Module {
	const (
		view   = "analytics.view"
		manage = "analytics.manage"
	)
	site := analytics.Site{ID: "site", Hostname: env.Require("FLINT_ANALYTICS_HOST")}
	ga4 := env.Bool("FLINT_GA4", true)
	search := env.Bool("FLINT_SEARCH_CONSOLE", false)
	withOAuth := false
	if ga4 {
		site.TimeZone = env.Require("FLINT_ANALYTICS_ZONE")
		site.GA4 = &analytics.GA4{
			Property: env.String("FLINT_GA4_PROPERTY"), Version: int64(env.Int("FLINT_GA4_VERSION", 1)),
			Account: googleAccount(env, "FLINT_GA4"), OAuth: env.Bool("FLINT_GA4_OAUTH", false),
		}
		withOAuth = site.GA4.OAuth
	}
	if search {
		site.SearchConsole = &analytics.SearchConsole{
			Property: env.String("FLINT_SEARCH_CONSOLE_PROPERTY"), Version: int64(env.Int("FLINT_SEARCH_CONSOLE_VERSION", 1)),
			Account: googleAccount(env, "FLINT_SEARCH_CONSOLE"), OAuth: env.Bool("FLINT_SEARCH_CONSOLE_OAUTH", false),
		}
		withOAuth = withOAuth || site.SearchConsole.OAuth
	}
	cfg := analytics.Config{
		Cron:    env.String("FLINT_ANALYTICS_CRON"),
		CanView: func(r *web.Request, _ string) bool { return flint.Can(r, view) },
		Sites:   []analytics.Site{site},
	}
	permissions := []string{view}
	if withOAuth {
		cfg.CanManage = func(r *web.Request, _ string) bool { return flint.Can(r, manage) }
		cfg.Google = &analytics.GoogleOAuth{
			AppURL: env.String("APP_URL"), RedirectURL: env.String("FLINT_GOOGLE_REDIRECT_URL"),
			ClientID: env.Require("FLINT_GOOGLE_CLIENT_ID"), ClientSecret: env.Require("FLINT_GOOGLE_CLIENT_SECRET"),
		}
		permissions = append(permissions, manage)
	}
	module := analytics.New(cfg)
	if ga4 || search {
		module.Permissions = permissions
	}
	return module
}

func googleAccount(env *config.Env, prefix string) analytics.ServiceAccount {
	return analytics.ServiceAccount{
		File: env.String(prefix + "_FILE"), JSON: env.String(prefix + "_JSON"),
		Email: env.String(prefix + "_EMAIL"), PrivateKey: env.String(prefix + "_PRIVATE_KEY"),
	}
}
