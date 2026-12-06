package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addImageURLToProductsTable(ctx context.Context) error {
	return schema.Alter(ctx, "products", func(table *schema.Blueprint) {
		table.Text("image_url").Nullable()
	})
}
