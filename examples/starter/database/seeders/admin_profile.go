package seeders

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/examples/starter/models"
)

// AdminProfile adds a profile for the existing demo editor without changing
// the user's identity or overwriting an assignment on a repeated seed.
var AdminProfile = laravel.Seeder{Name: "demo-admin-profile", Run: seedAdminProfile}

func seedAdminProfile(ctx context.Context) error {
	user, err := model.Query[models.User]().WhereEq("email", "editor@example.test").WhereEq("admin", true).First(ctx)
	if err != nil {
		return err
	}
	exists, err := model.Query[models.AdminProfile]().WhereEq("user_id", user.ID).Exists(ctx)
	if err != nil || exists {
		return err
	}
	store, err := (models.DemoStore{}).Active(model.Query[models.DemoStore]()).WhereEq("name", "Riverside").First(ctx)
	if err != nil {
		return err
	}
	_, _, err = model.FirstOrCreate[models.AdminProfile](ctx,
		db.Values{"user_id": user.ID}, db.Values{"store_id": store.ID, "title": "Catalog editor"})

	return err
}
