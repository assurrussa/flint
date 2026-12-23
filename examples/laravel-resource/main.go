// The resource example installs Flint in an otherwise ordinary Laravel Go app.
package main

import (
	"log"
	"net"
	"net/http"
	"os"
	"strconv"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/examples/laravel-resource/admin"
	"github.com/assurrussa/flint/examples/laravel-resource/database/migrations"
	"github.com/assurrussa/flint/examples/laravel-resource/database/seeders"
	"github.com/assurrussa/flint/resource"
)

func main() {
	root, err := os.Getwd()
	if err != nil {
		log.Fatal(err)
	}
	port := os.Getenv("RESOURCE_EXAMPLE_PORT")
	if port == "" {
		port = "8010"
	}
	paging := datagrid.Pagination{Style: datagrid.Links, DefaultSize: 25, Sizes: []int{5, 10, 25, 50}}
	switch os.Getenv("RESOURCE_EXAMPLE_PAGINATION") {
	case "", datagrid.Links:
	case datagrid.Simple:
		paging.Style, paging.Strategy = datagrid.PreviousNext, datagrid.Simple
	case datagrid.Cursor:
		paging.Style, paging.Strategy = datagrid.PreviousNext, datagrid.Cursor
	case datagrid.LoadMore, "infinite":
		paging.Style, paging.Strategy = datagrid.LoadMore, datagrid.Cursor
		paging.AutoLoad = os.Getenv("RESOURCE_EXAMPLE_PAGINATION") == "infinite"
	default:
		log.Fatal("RESOURCE_EXAMPLE_PAGINATION must be links, simple, cursor, load-more, or infinite")
	}
	opts, panel := buildOptions(root, port, os.Getenv("APP_KEY"), flint.Client(os.Getenv("FLINT_CLIENT")), paging)
	if err := panel.Run(opts); err != nil {
		log.Fatal(err)
	}
}

func options(root, port, key string, client flint.Client, paging datagrid.Pagination) laravel.Options {
	opts, _ := buildOptions(root, port, key, client, paging)
	return opts
}

func buildOptions(root, port, key string, client flint.Client, paging datagrid.Pagination) (laravel.Options, *flint.Panel) {
	panel := flint.New(
		flint.Config{
			Client: client,
			// Outside a Flint source checkout, pass ClientFS: flintreact.FS() (or
			// flintvue.FS()) from github.com/assurrussa/flint-assets/{react,vue}.
			UploadProfiles: map[string]resource.Upload{
				"image": {
					Preview: resource.Image, MaxBytes: 2 << 20,
					MediaTypes: []string{"image/jpeg", "image/png", "image/webp"},
				},
			},
		},
		adminauth.Module(), flint.Dashboard(), flint.Sidebar(), flint.CRUD(admin.Products(paging)),
	)
	return laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_BASE_PATH": root, "APP_ENV": "local", "APP_KEY": key,
			"APP_NAME": "Flint product example", "APP_URL": "http://127.0.0.1:" + port,
			"SERVER_HOST": "127.0.0.1", "SERVER_PORT": port,
			"DATABASE_URL": "sqlite:./resource-example.sqlite", "SESSION_DRIVER": "memory",
		}),
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{panel},
		Seeders:  []laravel.Seeder{seeders.Categories},
		Register: func(reg *laravel.Registrar) error {
			reg.Migrations(migrations.All...)
			return nil
		},
		Middleware: loopbackOnly,
		Routes: laravel.Routes{Web: func(router *routing.Router, _ *config.Config) {
			router.Get("/demo-product.svg", func(*web.Request) *web.Response {
				return web.Text(demoProduct).WithHeader("Content-Type", "image/svg+xml")
			})
			router.Get("/", func(*web.Request) *web.Response {
				return web.HTML(`<!doctype html><html lang="en"><title>Product site</title>
<h1>Product site</h1><p>This route belongs to the Laravel application.</p>
<a href="/admin/products">Open Products in Flint</a></html>`)
			})
		}},
	}, panel
}

func loopbackOnly(m *laravel.Middleware, cfg *config.Config) {
	host := net.JoinHostPort("127.0.0.1", strconv.Itoa(cfg.Server.Port))
	m.Global.Append(web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
		peer, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil || peer != "127.0.0.1" || r.Host != host {
			return web.Abort(http.StatusForbidden)
		}
		return next(r)
	}))
}

const demoProduct = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 80 60">
  <rect width="80" height="60" rx="8" fill="#e0ecfe"/>
  <path d="M40 11 58 21v18L40 49 22 39V21z" fill="#244d9b"/>
  <path d="M23 21l17 10 17-10M40 31v18" fill="none" stroke="#e0ecfe" stroke-width="2"/>
</svg>`
