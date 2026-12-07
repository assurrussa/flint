// Package seeders creates example data for an isolated development database.
package seeders

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/examples/starter/models"
)

// DemoEmail identifies the administrator created by the demo seeder.
const DemoEmail = "admin@example.test"

// DemoPassword is the development-only fixture password.
const DemoPassword = "local-flint-demo"

// All provides the development seeders registered by the example application.
var All = []laravel.Seeder{
	{Name: "demo", Run: demo},
	{Name: "demo-catalog", Run: demoCatalog},
}

func demo(ctx context.Context) error {
	password, err := hash.Make(ctx, DemoPassword)
	if err != nil {
		return err
	}
	users := []models.User{
		{Email: DemoEmail, Password: password, TeamID: 1, Admin: true},
		{Email: "editor@example.test", Password: password, TeamID: 1, Admin: true},
		{Email: "reader@example.test", Password: password, TeamID: 1},
	}
	for _, user := range users {
		if err := model.Create(ctx, &user); err != nil {
			return err
		}
	}

	categories := []models.Category{
		{TeamID: 1, Name: "Office", Description: "General supplies", Enabled: true, Revision: 1},
		{TeamID: 1, Name: "Restricted", Description: "Deletion is disabled", Locked: true, Revision: 1},
		{TeamID: 2, Name: "Other team", Description: "Outside the panel scope", Revision: 1},
	}
	for _, category := range categories {
		if err := model.Create(ctx, &category); err != nil {
			return err
		}
	}

	return demoCatalog(ctx)
}
