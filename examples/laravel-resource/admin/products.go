// Package admin declares the host application's Flint resources.
package admin

import (
	"context"
	"strings"

	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/examples/laravel-resource/models"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

// Products exposes the model using Flint's native resource list (DataGrid) and forms.
func Products(paging datagrid.Pagination) flint.Registration {
	sizes := []resource.Choice{{Value: "S", Label: "Small"}, {Value: "M", Label: "Medium"}, {Value: "L", Label: "Large"}}
	return flint.Model(flint.Resource[models.Product]{
		Key: "products", Title: "Products",
		Fields: []flint.Field{
			fields.Integer("id", "ID"),
			fields.Text("name", "Name", fields.Editable(), fields.Required(), fields.Sortable(),
				fields.DisplayUsing(models.Product.NameWithCategory)),
			fields.Image("image_url", "Image URL", fields.Editable()),
			fields.Avatar("thumbnail", "Avatar", fields.Column("image_url")),
			fields.Integer("price", "Price in cents", fields.Editable(), fields.Required(), fields.Sortable()),
			fields.Boolean("active", "Active", fields.Editable(), fields.Filterable()),
			fields.Select("size", "Default size", sizes, fields.Editable()),
			fields.MultiSelect("sizes", "Available sizes", sizes, fields.Editable()),
			fields.File("photo", "Product photo", resource.Upload{
				Preview: resource.Image, Directory: "product-photos",
				MaxBytes: 2 << 20, MediaTypes: []string{"image/jpeg", "image/png", "image/webp"},
			}, fields.Column("photo_key")),
		},
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		SoftDelete:  true,
		BulkRestore: true,
		BulkUpdates: []flint.BulkUpdate{{
			Key: "activate", Label: "Activate selected", Labels: map[string]string{"ru": "Активировать выбранные"},
			Values: map[string]any{"active": true},
		}},
		CompactActions:  true,
		OverflowActions: []resource.RowAction{resource.RowDelete},
		Pagination:      paging,
	}, flint.ModelOptions[models.Product]{
		// The local sample is single-tenant. An existing app supplies its own scope.
		Scope: func(_ context.Context, query *model.Builder[models.Product]) *model.Builder[models.Product] {
			return query
		},
		Authorize: authorizeProduct,
		Relations: []flint.Relation[models.Product]{
			flint.BelongsTo[models.Product]("category", "Category", "category", availableCategories, categoryName,
				fields.Editable(), fields.SearchChoicesBy("name")),
		},
		Filters: []crud.Option[models.Product]{crud.WithFilters(
			crud.Scope("name", "Search by name", searchProductName),
		)},
	})
}

func categoryName(category models.Category) string {
	return category.Name
}

func availableCategories(_ context.Context, query *model.Builder[models.Category]) *model.Builder[models.Category] {
	return query.WhereNull("deleted_at")
}

func authorizeProduct(ctx context.Context, operation resource.Operation, product *models.Product) error {
	if _, ok := flint.PrincipalFrom(ctx); !ok {
		return resource.ErrForbidden
	}
	switch operation {
	case resource.List, resource.Create, resource.Update, resource.Restore:
		return nil
	case resource.Delete:
		// Example row-level rule. Flint checks it again on the actual delete.
		if product != nil && !product.Active {
			return nil
		}
	}
	return resource.ErrForbidden
}

func searchProductName(query *model.Builder[models.Product], search string) *model.Builder[models.Product] {
	search = strings.TrimSpace(search)
	if search == "" {
		return query
	}
	// Treat characters typed by the user as literal text, not LIKE wildcards.
	pattern := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(search)
	return query.WhereRaw("LOWER(name) LIKE LOWER(?) ESCAPE '!'", "%"+pattern+"%")
}
