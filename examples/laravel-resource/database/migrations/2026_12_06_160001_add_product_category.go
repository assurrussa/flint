package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addProductCategory(ctx context.Context) error {
	return schema.Alter(ctx, "products", func(table *schema.Blueprint) {
		table.ForeignID("category_id").Nullable().References("categories")
	})
}
