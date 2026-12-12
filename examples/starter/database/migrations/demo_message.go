package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// DemoMessage is the starter demo message table migration.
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

// DemoMessageAttachments stores the links to files independently of the post body.
func DemoMessageAttachments() db.Migration {
	return db.Migration{Name: "2026_12_07_050011_create_demo_message_attachments_table", Run: func(ctx context.Context) error {
		return schema.Create(ctx, "demo_message_attachments", func(table *schema.Blueprint) {
			table.ID()
			table.ForeignID("post_id").References("demo_messages").CascadeOnDelete()
			table.Index("post_id")
			table.String("label")
			table.String("file_key")
			table.BigInteger("revision").Default(1)
		})
	}}
}

// DemoMessageTrash adds a reversible deletion marker without changing attachments.
func DemoMessageTrash() db.Migration {
	return db.Migration{Name: "2026_12_07_050012_add_demo_message_deleted_at", Run: func(ctx context.Context) error {
		return schema.Alter(ctx, "demo_messages", func(table *schema.Blueprint) {
			table.SoftDeletes()
		})
	}}
}

// DemoMessageHTMLAnnotation adds optional HTML alongside the structured body.
func DemoMessageHTMLAnnotation() db.Migration {
	return db.Migration{Name: "2026_12_12_080000_add_demo_message_html_annotation", Run: func(ctx context.Context) error {
		return schema.Alter(ctx, "demo_messages", func(table *schema.Blueprint) {
			table.Text("html_annotation").Nullable()
		})
	}}
}

// WidenDemoMessageHTMLAnnotation also upgrades starters that already ran the TEXT migration.
// SQLite and PostgreSQL already store the full accepted source in TEXT.
func WidenDemoMessageHTMLAnnotation() db.Migration {
	return db.Migration{Name: "2026_12_12_100000_widen_demo_message_html_annotation", Run: func(ctx context.Context) error {
		if dialect := db.From(ctx).Dialect(); dialect != db.MySQL && dialect != db.MariaDB {
			return nil
		}
		return schema.Alter(ctx, "demo_messages", func(table *schema.Blueprint) {
			table.MediumText("html_annotation").Nullable().Change()
		})
	}}
}
