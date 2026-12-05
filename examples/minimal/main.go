// The minimal example runs a host site and adds Flint as a Laravel package.
package main

import (
	"context"
	"fmt"
	"html"
	"net/http"
	"os"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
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
		modules = append(modules, flint.Sidebar(), aboutModule())
	}

	// This is the only Flint wiring. A real application supplies its own
	// login and admission policy; omit ResolvePrincipal to use Laravel Auth.
	admin := flint.NewWithModules(flint.Config{
		BasePath:         os.Getenv("FLINT_MINIMAL_BASE_PATH"),
		Client:           flint.Client(os.Getenv("FLINT_MINIMAL_CLIENT")),
		ResolvePrincipal: previewPrincipal,
		AuthorizePrincipal: func(_ context.Context, principal flint.Principal) error {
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
	const id, path = "preview.about", "/about"
	return flint.Module{
		ID:         id,
		Navigation: []flint.Navigation{{ID: id, Path: path, Title: "About"}},
		Routes: []flint.Route{{
			Method: http.MethodGet, Path: path, Destination: id,
			Handler: func(r *web.Request) *web.Response {
				if r.Header.Get("X-Inertia") != "" {
					return inertia.Location(flint.PanelURL(r, path))
				}

				return web.HTML(`<!doctype html><html lang="en"><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>About Flint preview</title><main>
<h1>About this panel</h1>
<p>This page is provided by an optional Go module in the host application.</p>
<p><a href="` + html.EscapeString(flint.PanelURL(r, "/")) + `">Back to Flint</a></p>
</main>`)
			},
		}},
	}
}
