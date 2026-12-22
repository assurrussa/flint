// This test host shares only the loopback login from examples/minimal.
package main

import (
	"context"
	"fmt"
	"os"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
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
	env := previewEnv().With(map[string]string{"DATABASE_URL": "sqlite:" + os.Getenv("OFFICE_DB")})
	p := flint.New(flint.Config{
		BasePath: os.Getenv("OFFICE_BASE"), Client: flint.Client(os.Getenv("OFFICE_CLIENT")),
		ResolvePrincipal: previewPrincipal, Authorize: officeStaff,
	}, flint.CRUD(officeArticles(os.Getenv("OFFICE_HINTS") == "on")))
	return laravel.Options{
		Env: env, Packages: []laravel.Package{p}, Middleware: loopbackOnly, Drivers: []db.Driver{sqlite.Driver},
		Routes: laravel.Routes{Web: func(router *routing.Router, _ *config.Config) {
			router.Get("/", func(*web.Request) *web.Response { return web.HTML("Independent office") })
			previewSignIn(router, password, p.URL("/articles/1/edit"))
		}},
	}
}

type officeArticle struct {
	ID       int64
	Summary  string
	Revision int64
}

func (officeArticle) TableName() string { return "office_articles" }

func officeArticles(withHints bool) flint.Registration {
	options := []fields.Option{fields.Editable()}
	if withHints {
		options = append(options,
			fields.MaxLength(300, fields.SoftLimit), fields.Counter(),
			fields.Placeholder("Add a summary"), fields.Tooltip("Shown in the article list."),
		)
	}
	return flint.Model(flint.Resource[officeArticle]{
		Key: "articles", Title: "Articles",
		Fields: []flint.Field{
			fields.Textarea("summary", "Summary", options...),
		},
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
	}, flint.ModelOptions[officeArticle]{
		Scope: crud.AllRows[officeArticle],
		Authorize: func(ctx context.Context, op resource.Operation, _ *officeArticle) error {
			staff, ok := flint.PrincipalFrom(ctx)
			if !ok || officeStaff(ctx, staff) != nil {
				return resource.ErrForbidden
			}
			switch op {
			case resource.List, resource.Create, resource.Update:
				return nil
			default:
				return resource.ErrForbidden
			}
		},
	})
}

func officeStaff(_ context.Context, actor flint.Principal) error {
	if actor.Namespace == "preview" && actor.Subject == "operator" {
		return nil
	}
	return resource.ErrForbidden
}
