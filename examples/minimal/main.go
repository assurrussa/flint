// The minimal example runs a host site and adds Flint as a Laravel package.
package main

import (
	"context"
	"fmt"
	"html"
	"os"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/dashboard"
	"github.com/assurrussa/flint/resource"
)

func main() {
	password := os.Getenv("FLINT_MINIMAL_PASSWORD")
	if len(password) < 24 || len(os.Args) != 1 {
		_, _ = fmt.Fprintln(os.Stderr, "Run this loopback-only example without CLI arguments and "+
			"set FLINT_MINIMAL_PASSWORD to a fresh random value (24+ characters).")
		os.Exit(1)
	}

	laravel.Run(options(password))
}

func options(password string) laravel.Options {
	env := previewEnv()
	extra := os.Getenv("FLINT_MINIMAL_EXTRA") != "0"
	var modules []flint.Module
	if extra {
		modules = flint.Shell(aboutModule())
	}

	// This is the only Flint wiring. A real application supplies its own
	// login and admission policy; omit ResolvePrincipal to use Laravel Auth.
	// Outside a Flint source checkout, pass ClientFS: flintreact.FS() (or
	// flintvue.FS()) from github.com/assurrussa/flint-assets/{react,vue}.
	admin := flint.New(flint.Config{
		BasePath:         os.Getenv("FLINT_MINIMAL_BASE_PATH"),
		Client:           flint.Client(os.Getenv("FLINT_MINIMAL_CLIENT")),
		ResolvePrincipal: previewPrincipal,
		Authorize: func(_ context.Context, principal flint.Principal) error {
			if principal.Namespace == "preview" && principal.Subject == "operator" {
				return nil
			}
			return resource.ErrForbidden
		},
	}, modules...)

	return laravel.Options{
		Env:        env,
		Packages:   []laravel.Package{admin},
		Middleware: loopbackOnly,
		Routes: laravel.Routes{Web: func(router *routing.Router, _ *config.Config) {
			hostHome := "/"
			if admin.URL("/") == "/" {
				hostHome = "/site"
			}
			router.Get(hostHome, func(*web.Request) *web.Response {
				body := `<!doctype html><html lang="en"><title>My Laravel app</title>
<h1>My Laravel app</h1><p>This page belongs to the host.</p>
<p><a href="` + html.EscapeString(admin.URL("/")) + `">Open Flint</a></p>`
				if extra {
					body += `<p><a href="` + html.EscapeString(admin.URL("/about")) + `">About</a></p>`
				}
				return web.HTML(body)
			})
			previewSignIn(router, password, admin.URL("/"))
		}},
	}
}

// A host can contribute a route without replacing either embedded UI bundle.
// Flint protects it with the same admission policy as /admin.
func aboutModule() flint.Module {
	const id = "preview.about"
	return flint.Module{
		ID: id,
		Routes: []flint.Route{flint.Get("/about", func(r *web.Request) *web.Response {
			return flint.Info(r, "About this panel", "This page is provided by an optional Go module in the host application.")
		}).Renders(flint.InfoPage).Menu(id, "About").Icon("document")},
		Widgets: []flint.DashboardWidget{
			dashboard.Actions("links", "Quick links").Items(dashboard.Link(id, "About this panel")),
		},
	}
}
