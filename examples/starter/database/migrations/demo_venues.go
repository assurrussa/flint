package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// DemoVenues keeps draft persistence independent of the venue catalogue.
func DemoVenues(drafts bool) []db.Migration {
	steps := []db.Migration{{Name: "2026_12_20_180000_create_demo_venues", Run: func(ctx context.Context) error {
		return schema.Create(ctx, "demo_venues", func(table *schema.Blueprint) {
			table.ID()
			table.BigInteger("owner_id").Nullable()
			table.String("name").Unique()
			table.String("address")
			table.Boolean("contacts")
			table.String("phone")
			table.String("website")
			table.BigInteger("revision")
		})
	}}}
	if drafts {
		steps = append(steps, db.Migration{Name: "2026_12_20_180001_create_demo_venue_drafts", Run: func(ctx context.Context) error {
			return schema.Create(ctx, "demo_venue_drafts", func(table *schema.Blueprint) {
				table.String("scope_key").Length(64).Primary()
				table.String("revision").Length(64)
				table.MediumText("payload")
				table.BigInteger("expires_at")
				table.Index("expires_at")
			})
		}})
	}
	return steps
}
