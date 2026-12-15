package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// ProfileDetails stores the example's optional personal fields for either login mode.
func ProfileDetails() db.Migration {
	return db.Migration{Name: "2026_12_15_090000_create_demo_profile_details", Run: func(ctx context.Context) error {
		return schema.Create(ctx, "demo_profile_details", func(table *schema.Blueprint) {
			table.String("account_key").Length(96).Primary()
			table.String("name").Length(100).Default("")
			table.String("patronymic").Length(100).Default("")
			table.String("job_title").Length(100).Default("")
		})
	}}
}
