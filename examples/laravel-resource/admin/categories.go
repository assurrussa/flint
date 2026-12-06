package admin

import (
	"context"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/examples/laravel-resource/models"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

// Categories demonstrates a read-only list of the category's products.
func Categories(paging datagrid.Pagination) flint.Registration {
	return flint.Model(flint.Resource[models.Category]{
		Key: "categories", Title: "Categories", Pagination: paging,
		Fields: []flint.Field{fields.Text("name", "Name", fields.Sortable())},
	}, flint.ModelOptions[models.Category]{
		Scope: availableCategories,
		Authorize: func(ctx context.Context, operation resource.Operation, _ *models.Category) error {
			if _, ok := flint.PrincipalFrom(ctx); ok && operation == resource.List {
				return nil
			}
			return resource.ErrForbidden
		},
		HasMany: []flint.ChildList[models.Category]{flint.HasMany[models.Category, models.Product]("products", "products")},
	})
}
