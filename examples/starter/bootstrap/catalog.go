package bootstrap

import (
	"context"
	"strings"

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
				fields.Text("name", "Product", fields.Sortable()),
				catalogDisplay("seller", "Seller", func(row models.DemoProduct) string {
					if row.Seller == nil {
						return ""
					}
					return row.Seller.Name
				}),
				catalogDisplay("sku", "SKU", func(row models.DemoProduct) string {
					if row.Detail == nil {
						return ""
					}
					return row.Detail.SKU
				}),
				catalogDisplay("stores", "Stores", func(row models.DemoProduct) string {
					return catalogNames(row.Stores, func(store models.DemoStore) string { return store.Name })
				}),
				catalogDisplay("related_products", "Related products", func(row models.DemoProduct) string {
					return catalogNames(row.RelatedProducts, func(product models.DemoProduct) string { return product.Name })
				}),
			},
		}, flint.ModelOptions[models.DemoProduct]{
			// Laravel owns the relationships. Request only what this list renders.
			Scope: func(_ context.Context, query *model.Builder[models.DemoProduct]) *model.Builder[models.DemoProduct] {
				return query.With("seller", "detail", "stores", "related_products")
			},
			Authorize: demoCatalogRead[models.DemoProduct],
		}),
		flint.Model(flint.Resource[models.DemoSeller]{
			Key: "demo-sellers", Title: "Demo sellers",
			Fields: []flint.Field{
				fields.Text("name", "Seller", fields.Sortable()),
				catalogDisplay("products", "Products", func(row models.DemoSeller) string {
					return catalogNames(row.Products, func(product models.DemoProduct) string { return product.Name })
				}),
			},
		}, flint.ModelOptions[models.DemoSeller]{
			Scope: func(_ context.Context, query *model.Builder[models.DemoSeller]) *model.Builder[models.DemoSeller] {
				return query.With("products")
			},
			Authorize: demoCatalogRead[models.DemoSeller],
		}),
	}
}

// These are read-only list aliases. DisplayUsing renders the already loaded
// model instead of exposing or changing the mapped name column.
func catalogDisplay[T any](key, label string, format func(T) string) resource.Field {
	return fields.Text(key, label, fields.Column("name"), fields.DisplayUsing(format))
}

func catalogNames[T any](rows []T, name func(T) string) string {
	names := make([]string, 0, len(rows))
	for _, row := range rows {
		names = append(names, name(row))
	}
	return strings.Join(names, ", ")
}

func demoCatalogRead[T any](ctx context.Context, operation resource.Operation, _ *T) error {
	if _, ok := flint.PrincipalFrom(ctx); ok && operation == resource.List {
		return nil
	}
	return resource.ErrForbidden
}
