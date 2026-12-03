// Package bootstrap assembles the example Laravel Go application.
package bootstrap

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/database/migrations"
	"github.com/assurrussa/flint/examples/starter/database/seeders"
	"github.com/assurrussa/flint/examples/starter/handlers/sessions"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/examples/starter/policies"
	"github.com/assurrussa/flint/examples/starter/resources"
	"github.com/assurrussa/flint/resource"
)

// Options builds the same application for local use and for integration tests.
func Options(env *config.Env) laravel.Options {
	env = applyExampleDefaults(env)
	panel := flint.Config{
		LoginURL:            "/login",
		Authorize:           policies.Panel,
		AuthorizeAppearance: policies.ProjectAppearance,
		Resources: []flint.Registration{categoryResource(
			env.Bool("FLINT_CUSTOM_FIELD", false), env.Bool("FLINT_TEST_AUDIT_FAILURE", false),
		)},
	}
	if name := env.String("FLINT_CLIENT", ""); name != "" {
		panel.Client = flint.Client(name)
	}
	if directory := env.String("FLINT_CLIENT_DIR", ""); directory != "" {
		panel.ClientFS = os.DirFS(directory)
	}

	return laravel.Options{
		Env:        env,
		Packages:   []laravel.Package{flint.New(panel)},
		Routes:     laravel.Routes{Web: webRoutes},
		Middleware: middleware,
		Views:      resources.Views(),
		Migrations: migrations.All,
		Seeders:    seeders.All,
		Drivers:    []db.Driver{sqlite.Driver, postgres.Driver, mysql.Driver},
		Register: func(registrar *laravel.Registrar) error {
			root := env.String("APP_BASE_PATH", ".")
			registrar.Assets("starter", os.DirFS(filepath.Join(root, "web", "dist")))

			return nil
		},
	}
}

func applyExampleDefaults(env *config.Env) *config.Env {
	working, _ := os.Getwd()
	defaults := map[string]string{
		"APP_BASE_PATH":    working,
		"APP_NAME":         "Flint example",
		"APP_ENV":          "local",
		"DATABASE_URL":     "sqlite:./starter.sqlite",
		"SESSION_DRIVER":   "database",
		"LOG_LEVEL":        "warn",
		"QUEUE_CONNECTION": "sync",
	}
	for key := range defaults {
		if _, ok := env.Lookup(key); ok {
			delete(defaults, key)
		}
	}

	return env.With(defaults)
}

func middleware(m *laravel.Middleware, _ *config.Config) {
	m.Web.Append(auth.Session[models.User]{}, inertia.Middleware{
		RootView: "app",
		Version:  func(_ *web.Request) string { return "starter:host-react" },
	})
}

func webRoutes(route *routing.Router, _ *config.Config) {
	route.Get("/", home).Name("home")
	route.Get("/login", sessions.Create).Name("login")
	route.Post("/login", sessions.Store)
}

func home(r *web.Request) *web.Response {
	return inertia.Render("Host/Home", inertia.Props{"signedIn": auth.User[models.User](r) != nil})
}

func categoryResource(customField, failAudit bool) flint.Registration {
	description := flint.Field{
		Key: "description", Label: "Description", Kind: "textarea", Read: true, Create: true, Update: true,
	}
	if customField {
		description.Component = "demo.description"
	}

	return flint.Model(flint.Resource[models.Category]{
		Key:   "categories",
		Title: "Categories",
		Fields: []flint.Field{
			{
				Key: "name", Column: "display_name", Label: "Name", Kind: "text",
				Read: true, Create: true, Update: true, Filter: true, Required: true,
			},
			description,
			{Key: "enabled", Label: "Enabled", Kind: "boolean", Read: true, Create: true, Update: true},
		},
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
	}, flint.ModelOptions[models.Category]{
		Scope:      policies.CategoryScope,
		Authorize:  policies.Category,
		AfterWrite: categoryAudit(failAudit),
	})
}

func categoryAudit(failAudit bool) func(context.Context, resource.Operation, models.Category) error {
	return func(ctx context.Context, operation resource.Operation, category models.Category) error {
		change := models.CategoryChange{CategoryID: category.ID, Operation: string(operation)}
		if err := model.Create(ctx, &change); err != nil {
			return err
		}
		if failAudit && category.Name == "Rollback example" {
			return errors.New("example audit participant rejected the transaction")
		}

		return nil
	}
}
