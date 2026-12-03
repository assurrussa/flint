// Package migrations defines the example application's database schema.
package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
	"go.laravel.com/session"
)

// All are the ordered Laravel migrations for the example and its test fixtures.
var All = []db.Migration{
	{Name: "2026_12_03_100000_create_users_table", Run: createUsers},
	{Name: "2026_12_03_100001_create_sessions_table", Run: session.CreateTable},
	{Name: "2026_12_03_100002_create_categories_table", Run: createCategories},
	{Name: "2026_12_03_100003_create_category_changes_table", Run: createCategoryChanges},
}

func createUsers(ctx context.Context) error {
	return schema.Create(ctx, "users", func(table *schema.Blueprint) {
		table.ID()
		table.String("email").Unique()
		table.String("password")
		table.RememberToken()
		table.BigInteger("team_id")
		table.Boolean("admin")
	})
}

func createCategories(ctx context.Context) error {
	return schema.Create(ctx, "categories", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("team_id")
		table.String("display_name")
		table.Text("description")
		table.Boolean("enabled")
		table.BigInteger("revision")
		table.String("search_name")
		table.Boolean("locked")

		table.Index("team_id")
	})
}

func createCategoryChanges(ctx context.Context) error {
	return schema.Create(ctx, "category_changes", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("category_id")
		table.String("operation")

		table.Index("category_id")
	})
}
