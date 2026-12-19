package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createPostsTable(ctx context.Context) error {
	return schema.Create(ctx, "posts", func(table *schema.Blueprint) {
		table.ID()
		table.String("title")
		table.Boolean("published").Default(false)
		table.BigInteger("revision").Default(1)
		table.SoftDeletes()
	})
}
