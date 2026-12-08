package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// DemoMessage is the opt-in starter message table migration.
func DemoMessage() db.Migration {
	return db.Migration{Name: "2026_12_07_050008_create_demo_messages_table", Run: func(ctx context.Context) error {
		return schema.Create(ctx, "demo_messages", func(table *schema.Blueprint) {
			table.ID()
			table.String("subject")
			table.Text("body")
			table.BigInteger("revision").Default(1)
		})
	}}
}
