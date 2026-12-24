package bootstrap

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

const demoCollectionsKey = "demo-collections"

func demoCollections() flint.Registration {
	type Collection = models.DemoCollection
	const products = "products"
	definition := flint.Resource[Collection]{
		Key: demoCollectionsKey, Title: "Product collections", Titles: map[string]string{"ru": "Подборки товаров"},
		Navigation:  resource.Navigation{Icon: documentIcon},
		Concurrency: resource.Concurrency{RevisionColumn: starterRevisionColumn},
		Fields: []flint.Field{
			fields.Integer("id", "ID", fields.Sortable()),
			demoCatalogName("Collection name", "Название подборки", true),
		},
	}
	options := flint.ModelOptions[Collection]{
		Scope: demoCatalogScope[Collection], Authorize: authorizeCollection,
		Relations: []flint.Relation[Collection]{
			flint.BelongsTo[Collection](demoSellerKey, "Seller", demoSellerKey, availableDemoSellers,
				func(s models.DemoSeller) string { return s.Name }, fields.Editable(), fields.Required(),
				fields.SearchChoicesBy("name"), fields.Labels(map[string]string{"ru": demoSellerRU})),
			flint.BelongsToMany[Collection](products, "Products", products, orderProducts,
				func(p models.DemoProduct) string { return p.Name }, fields.Editable(),
				fields.SearchChoicesBy("name"), fields.Labels(map[string]string{"ru": demoProductsRU})).
				MinItems(1).MaxItems(5).AllowAttach(canLinkCollectionProduct).AllowDetach(canLinkCollectionProduct).Build(),
		},
		Reactive: []flint.Reaction[Collection]{
			flint.DependentRelation(products, []string{demoSellerKey}, collectionProducts),
		},
	}
	demoCatalogWriters(&options, "collection")
	return flint.Model(definition.WithOptions(options))
}

func authorizeCollection(ctx context.Context, op resource.Operation, row *models.DemoCollection) error {
	if op != resource.List && op != resource.Create && op != resource.Update {
		return resource.ErrForbidden
	}
	if err := demoCatalogPermission(ctx, op, row); err != nil {
		return err
	}
	return checkCatalogChoices(ctx)
}

func collectionProducts(
	_ context.Context, d flint.Draft[models.DemoCollection], q *model.Builder[models.DemoProduct],
) *model.Builder[models.DemoProduct] {
	return q.WhereGt("seller_id", 0).WhereEq("seller_id", d.Current.SellerID)
}

func canLinkCollectionProduct(_ context.Context, _ models.DemoCollection, product models.DemoProduct) error {
	if product.DeletedAt != nil {
		return resource.ErrForbidden
	}
	return nil
}

// Both callbacks run with the product locked in the write transaction.
// Attaching a product takes the same lock. A locking read sees links committed
// while this write waited, even under MySQL's repeatable read isolation.
func protectCollectionProducts(options *flint.ModelOptions[models.DemoProduct]) {
	update := options.Update
	options.Update = func(ctx context.Context, product *models.DemoProduct, changes db.Values) error {
		if _, changingSeller := changes["seller_id"]; changingSeller {
			if err := requireUnlinkedProduct(ctx, product.ID, demoSellerKey,
				"Remove this product from its collections before changing the seller."); err != nil {
				return err
			}
		}
		return update(ctx, product, changes)
	}
	options.AfterWrite = func(ctx context.Context, op resource.Operation, product models.DemoProduct) error {
		if op != resource.Delete {
			return nil
		}
		return requireUnlinkedProduct(ctx, product.ID, "_form",
			"Remove this product from its collections before moving it to trash.")
	}
}

func requireUnlinkedProduct(ctx context.Context, id int64, field, message string) error {
	linked, err := db.Table("demo_collection_products").WhereEq("product_id", id).LockForUpdate().Exists(ctx)
	if err != nil || !linked {
		return err
	}
	return &resource.ValidationError{Fields: map[string]string{field: message}}
}
