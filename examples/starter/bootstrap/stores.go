package bootstrap

import (
	"context"

	"go.laravel.com/model"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func demoStores(editable bool) flint.Registration {
	definition := flint.Resource[models.DemoStore]{
		Key: "demo-stores", Title: "Demo stores", Titles: map[string]string{"ru": demoStoresRU},
		Presentation: resource.Presentation{TitleField: demoCatalogNameKey, Create: resource.Modal, Edit: resource.Drawer},
		Fields: []flint.Field{
			fields.Integer("id", "ID", fields.Sortable()),
			demoCatalogName("Store", "Магазин", editable),
		},
	}
	options := flint.ModelOptions[models.DemoStore]{
		Scope: activeDemoStores, Authorize: demoCatalogRead[models.DemoStore],
		RelationManagers: []flint.RelationManager[models.DemoStore]{
			flint.Related[models.DemoStore, models.DemoProduct]("products", "demo-products").
				Title("Products").Titles(map[string]string{"ru": demoProductsRU}).Columns("name", "detail.sku"),
		},
	}
	if editable {
		definition.Concurrency.RevisionColumn = starterRevisionColumn
		definition.SoftDelete = true
		options.Scope = demoCatalogScope[models.DemoStore]
		options.Authorize = demoCatalogPermission[models.DemoStore]
		options.AfterWrite = protectAssignedStore
		demoCatalogWriters(&options, "store")
	}
	return flint.Model(definition, options)
}

func activeDemoStores(_ context.Context, query *model.Builder[models.DemoStore]) *model.Builder[models.DemoStore] {
	return (models.DemoStore{}).Active(query)
}

// Check inside the trash transaction, while the store is locked. The host can
// have existing profile assignments even after the optional module is disabled.
func protectAssignedStore(ctx context.Context, operation resource.Operation, store models.DemoStore) error {
	if operation != resource.Delete {
		return nil
	}
	present, err := schema.HasTable(ctx, "admin_profiles")
	if err != nil || !present {
		return err
	}
	assigned, err := model.Query[models.AdminProfile]().WhereEq("store_id", store.ID).Exists(ctx)
	if err != nil || !assigned {
		return err
	}
	return &resource.ValidationError{Fields: map[string]string{
		"_form": "Reassign the administrator profiles before moving this store to trash.",
	}}
}
