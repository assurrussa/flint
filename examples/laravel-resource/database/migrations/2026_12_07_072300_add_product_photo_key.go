package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addProductPhotoKey(ctx context.Context) error {
	return schema.Alter(ctx, "products", func(table *schema.Blueprint) {
		table.Text("photo_key").Nullable()
	})
}
