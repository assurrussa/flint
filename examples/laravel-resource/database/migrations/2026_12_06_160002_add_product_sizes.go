package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addProductSizes(ctx context.Context) error {
	return schema.Alter(ctx, "products", func(table *schema.Blueprint) {
		table.String("size").Nullable()
		table.JSON("sizes").Nullable()
	})
}
