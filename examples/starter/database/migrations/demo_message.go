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

// DemoMessageSeedKey identifies the opt-in starter fixture independently of its editable title.
func DemoMessageSeedKey() db.Migration {
	return db.Migration{Name: "2026_12_07_050009_add_demo_message_seed_key", Run: func(ctx context.Context) error {
		return schema.Alter(ctx, "demo_messages", func(table *schema.Blueprint) {
			table.String("seed_key").Nullable().Unique()
		})
	}}
}

// DemoMessageVideo adds the optional upload example's stored file key.
func DemoMessageVideo() db.Migration {
	return db.Migration{Name: "2026_12_07_050010_add_demo_message_video_key", Run: func(ctx context.Context) error {
		return schema.Alter(ctx, "demo_messages", func(table *schema.Blueprint) {
			table.String("video_key").Nullable()
		})
	}}
}
