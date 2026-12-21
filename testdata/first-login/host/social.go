package main

import (
	"html"
	"log"
	"net/http"
	"os"

	"app/models"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/sociallogin"
)

// Site-owned bindings are provisioned separately. Never join on a profile email.
type SocialAccount struct {
	ID, UserID      int64
	Source, Subject string
	RequireMFA      bool
}

func siteSignIn(router *routing.Router, destination string) {
	providers, err := sociallogin.Builtins(os.Getenv("SITE_SOCIAL_PROVIDERS"))
	if err != nil {
		log.Fatal(err)
	}
	signIn(router, destination, siteSocial(router, destination, providers...))
}

func siteSocial(router *routing.Router, destination string, providers ...sociallogin.Provider) string {
	links := ""
	for _, provider := range providers {
		start := "/staff/social/" + string(provider.Driver)
		callback := start + "/callback"
		links += `<a href="` + html.EscapeString(start) + `">Sign in with ` + html.EscapeString(provider.Label) + `</a>`
		router.Get(start, func(r *web.Request) *web.Response { return provider.Begin(r, callback) })
		router.Get(callback, func(r *web.Request) *web.Response {
			identity, err := provider.Finish(r, callback)
			if err != nil {
				return web.Abort(http.StatusForbidden)
			}
			ctx := db.Writer(r.Context())
			link, err := model.Query[SocialAccount]().WhereEq("source", identity.Source).WhereEq("subject", identity.Subject).First(ctx)
			if err != nil && !db.IsNotFound(err) {
				return web.Fail(err)
			}
			if err != nil || link.Source != identity.Source || link.Subject != identity.Subject || link.RequireMFA && !identity.MFA {
				return web.Abort(http.StatusForbidden)
			}
			user, err := model.Query[models.User]().WhereEq("id", link.UserID).First(ctx)
			if db.IsNotFound(err) {
				return web.Abort(http.StatusForbidden)
			}
			if err != nil {
				return web.Fail(err)
			}
			if err := auth.Login(r, &user, false); err != nil {
				return web.Fail(err)
			}
			return web.Redirect(destination)
		})
	}
	return links
}
