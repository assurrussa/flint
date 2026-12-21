package main

import (
	"html"
	"net/http"

	"app/models"

	"go.laravel.com/auth"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

// The site's guard, queue, cache and mailer own these routes.
func recovery(router *routing.Router) {
	router.Post("/staff/forgot", func(r *web.Request) *web.Response {
		if err := auth.SendResetLink[models.User](r, r.FormValue("email")); err != nil {
			return web.Fail(err)
		}
		return web.Text("If the account exists, check your email.")
	}).Middleware(middleware.ThrottlePerMinute(5))
	router.Get("/staff/reset/{token}", func(r *web.Request) *web.Response {
		return web.HTML(`<!doctype html><html lang="en"><title>Reset password</title>
<form method="post" action="/staff/reset">
<input type="hidden" name="_token" value="`+html.EscapeString(r.Session().Token())+`">
<input type="hidden" name="token" value="`+html.EscapeString(r.PathValue("token"))+`">
<label>Email <input name="email" value="`+html.EscapeString(r.URL.Query().Get("email"))+`"></label>
<label>New password <input name="password" type="password" minlength="12" required></label>
<button>Reset password</button></form>`).WithHeader("Cache-Control", "no-store").WithHeader("Referrer-Policy", "no-referrer")
	}).Name("password.reset")
	router.Post("/staff/reset", func(r *web.Request) *web.Response {
		password := r.FormValue("password")
		if len(password) < 12 {
			return web.Abort(http.StatusUnprocessableEntity)
		}
		if _, err := auth.ResetPassword[models.User](r, r.FormValue("email"), r.FormValue("token"), password); err != nil {
			return web.Fail(err)
		}
		return web.Redirect("/staff/sign-in")
	}).Middleware(middleware.ThrottlePerMinute(5))
}

func verification(router *routing.Router) {
	router.Post("/staff/verification", func(r *web.Request) *web.Response {
		user := models.CurrentUser(r.Context())
		if user == nil {
			return web.Abort(http.StatusUnauthorized)
		}
		if err := auth.SendVerificationLink(r, user); err != nil {
			return web.Fail(err)
		}
		return web.Text("Check your email.")
	}).Middleware(middleware.ThrottlePerMinute(5))
	router.Get("/staff/verify/{id}/{hash}", func(r *web.Request) *web.Response {
		if _, err := auth.VerifyEmail[models.User](r); err != nil {
			return web.Fail(err)
		}
		return web.Text("Email verified.")
	}).Name("verification.verify")
}
