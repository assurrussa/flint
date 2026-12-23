// Package sessions owns the example host's login form and session.
package sessions

import (
	"go.laravel.com/auth"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/adminauth"
)

type login struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (f *login) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Email, rule.Required, rule.Email), rule.Field(&f.Password, rule.Required))
}

// Create displays the example host's login form.
func Create(prefix, signIn, panelHome string) func(*web.Request) *web.Response {
	return func(r *web.Request) *web.Response {
		return adminauth.GuestView(r, prefix, "login", map[string]string{"signInURL": signIn, "panelURL": panelHome})
	}
}

// Store authenticates with the example host's Laravel session.
func Store(r *web.Request, site string) *web.Response {
	form, err := r.Validate[login]()
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Attempt(r, form.Email, form.Password, false); err != nil {
		return web.Fail(err)
	}

	return web.Redirect(site)
}

// Destroy ends the host session and returns to the login page.
func Destroy(r *web.Request, signIn string) *web.Response {
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}

	return web.Redirect(signIn)
}
