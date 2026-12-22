// Package posts owns the starter's personal posts, independently of the panel.
package posts

import (
	"context"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/schema"
)

// Post belongs to one author, including while it is in the trash.
type Post struct {
	ID        int64
	Author    string
	Title     string
	Body      string
	Summary   string
	Revision  int64
	DeletedAt *time.Time
}

// TableName names the application's table.
func (Post) TableName() string { return "personal_posts" }

// Migration adds personal posts to the host's migration ledger.
func Migration() db.Migration {
	return db.Migration{Name: "2026_12_19_000001_create_personal_posts", Run: func(ctx context.Context) error {
		return schema.Create(ctx, Post{}.TableName(), func(table *schema.Blueprint) {
			table.ID()
			table.String("author")
			table.String("title")
			table.Text("body")
			table.BigInteger("revision").Default(1)
			table.SoftDeletes()
			table.Index("author", "deleted_at")
		})
	}}
}

// SummaryMigration keeps previously saved posts readable with an empty summary.
func SummaryMigration() db.Migration {
	return db.Migration{Name: "2026_12_22_010004_personal_post_summary", Run: func(ctx context.Context) error {
		return schema.Alter(ctx, Post{}.TableName(), func(table *schema.Blueprint) {
			table.String("summary").Length(SummaryLimit).Default("")
		})
	}}
}

// Find loads an active post for its author.
func Find(ctx context.Context, author string, id int64) (Post, error) {
	if author == "" {
		return Post{}, &db.NotFoundError{}
	}
	return model.Query[Post]().WhereEq("author", author).WhereNull("deleted_at").Find(ctx, id)
}
