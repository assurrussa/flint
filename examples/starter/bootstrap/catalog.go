package bootstrap

import (
	"context"

	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func demoCatalog() []flint.Registration {
	return []flint.Registration{
		flint.Model(flint.Resource[models.DemoProduct]{
			Key: "demo-products", Title: "Demo products",
			Fields: []flint.Field{
				fields.Text("name", "Product", fields.Sortable(), fields.Searchable()),
				fields.Text("seller.name", "Seller", fields.Searchable(), fields.Filterable()),
				fields.Text("detail.sku", "SKU", fields.Searchable()),
				fields.Text("stores.name", "Stores", fields.Searchable(), fields.Filterable()),
				fields.Text("related_products.name", "Related products"),
			},
		}, flint.ModelOptions[models.DemoProduct]{
			Scope:     demoCatalogScope[models.DemoProduct],
			Authorize: demoCatalogRead[models.DemoProduct],
		}),
		flint.Model(flint.Resource[models.DemoSeller]{
			Key: "demo-sellers", Title: "Demo sellers",
			Fields: []flint.Field{
				fields.Text("name", "Seller", fields.Sortable(), fields.Searchable()),
				fields.Text("products.name", "Products", fields.Searchable()),
			},
		}, flint.ModelOptions[models.DemoSeller]{
			Scope:     demoCatalogScope[models.DemoSeller],
			Authorize: demoCatalogRead[models.DemoSeller],
		}),
	}
}

func demoCatalogScope[T any](_ context.Context, query *model.Builder[T]) *model.Builder[T] {
	return query
}

func demoCatalogRead[T any](ctx context.Context, operation resource.Operation, _ *T) error {
	if _, ok := flint.PrincipalFrom(ctx); ok && operation == resource.List {
		return nil
	}
	return resource.ErrForbidden
}
