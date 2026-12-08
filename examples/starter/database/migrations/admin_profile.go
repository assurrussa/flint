package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// AdminProfile installs the optional host-owned profile table.
func AdminProfile() db.Migration {
	return db.Migration{Name: "2026_12_08_160000_create_admin_profiles", Run: createAdminProfiles}
}

func createAdminProfiles(ctx context.Context) error {
	return schema.Create(ctx, "admin_profiles", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Unique().References("users").CascadeOnDelete()
		table.ForeignID("store_id").References("demo_stores")
		table.String("title")
		table.BigInteger("revision").Default(1)
	})
}
