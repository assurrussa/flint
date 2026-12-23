// Alternative entry point for the disposable site in scripts/test-first-login.py.
package main

import (
	"context"
	"html"
	"log"
	"net/http"
	"os"
	"strconv"

	"app/bootstrap"
	"app/models"
	"app/routes"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	flintreact "github.com/assurrussa/flint-assets/react"
	flintvue "github.com/assurrussa/flint-assets/vue"
	"github.com/assurrussa/flint/resource"
)

func main() {
	client := flint.Client(os.Getenv("FLINT_CLIENT"))
	assets := flintreact.FS()
	if client == flint.Vue {
		assets = flintvue.FS()
	}
	cfg := flint.Config{
		Client:   client,
		ClientFS: assets,
		BasePath: os.Getenv("FLINT_BASE_PATH"),
		LoginURL: "/staff/sign-in",
	}
	modules := flint.Shell(support(), reports())
	if os.Getenv("WITH_ACCESS") == "1" {
		modules = append(modules, access.Module(access.Config{
			Policies:              &access.Policies{Admission: admitStaff},
			VerifyBootstrapTarget: verifyManager,
		}))
	} else {
		cfg.Authorize = authorizeStaff
	}
	panel := flint.New(cfg, modules...)
	options := bootstrap.Options()
	options.Routes.Web = func(router *routing.Router, cfg *config.Config) {
		siteSignIn(router, panel.URL("/"))
		recovery(router)
		verification(router)
		routes.Web(router, cfg)
	}
	if err := panel.Run(options); err != nil {
		log.Fatal(err)
	}
}

// Both policies consult the host on the writer. The CLI has no signed-in user.
func eligible(ctx context.Context, p flint.Principal, manager bool) (bool, error) {
	id, err := strconv.ParseInt(p.Subject, 10, 64)
	if p.Namespace != "laravel" || err != nil || id <= 0 || strconv.FormatInt(id, 10) != p.Subject {
		return false, nil
	}
	users := model.Query[models.User]().On(db.From(ctx).Writer()).WhereEq("id", id).
		WhereNotNull("email_verified_at").WhereEq("is_staff", true)
	if manager {
		users = users.WhereEq("can_manage_access", true)
	}
	return users.Exists(ctx)
}

func authorizeStaff(ctx context.Context, p flint.Principal) error {
	ok, err := eligible(ctx, p, false)
	if err != nil {
		return err
	}
	if !ok {
		return resource.ErrForbidden
	}
	return nil
}

func admitStaff(ctx context.Context, req access.AdmissionRequest, _ access.SnapshotView) (access.AdmissionDecision, error) {
	ok, err := eligible(ctx, req.Principal, false)
	return access.AdmissionDecision{Allowed: ok}, err
}

func verifyManager(ctx context.Context, p flint.Principal) error {
	ok, err := eligible(ctx, p, true)
	if err != nil {
		return err
	}
	if !ok {
		return resource.ErrForbidden
	}
	return nil
}

// A loopback test host supplies its own login with Laravel's existing session guard.
func signIn(router *routing.Router, destination, links string) {
	router.Get("/staff/sign-in", func(r *web.Request) *web.Response {
		return web.HTML(`<!doctype html><html lang="en"><title>Site</title>
<form method="post">
<input type="hidden" name="_token" value="`+html.EscapeString(r.Session().Token())+`">
<label>Email <input name="email" type="email"></label>
<label>Password <input name="password" type="password"></label>
<button>Sign in</button></form>
<form method="post" action="/staff/forgot">
<input type="hidden" name="_token" value="`+html.EscapeString(r.Session().Token())+`">
<label>Recovery address <input name="email" type="email" required></label>
<button>Request a reset link</button></form>`+links).WithHeader("Cache-Control", "no-store")
	})
	router.Post("/staff/sign-in", func(r *web.Request) *web.Response {
		if err := auth.Attempt(r, r.FormValue("email"), r.FormValue("password"), false); err != nil {
			return web.Abort(http.StatusUnauthorized)
		}
		return web.Redirect(destination).WithStatus(http.StatusSeeOther)
	})
}
