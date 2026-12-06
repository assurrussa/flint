package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addDeletedAtToProductsTable(ctx context.Context) error {
	return schema.Alter(ctx, "products", func(table *schema.Blueprint) {
		table.SoftDeletes()
	})
}
