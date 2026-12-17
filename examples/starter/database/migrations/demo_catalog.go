package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createDemoSellers(ctx context.Context) error {
	return schema.Create(ctx, "demo_sellers", func(table *schema.Blueprint) {
		table.ID()
		table.String("name").Unique()
	})
}

func createDemoStores(ctx context.Context) error {
	return schema.Create(ctx, "demo_stores", func(table *schema.Blueprint) {
		table.ID()
		table.String("name").Unique()
	})
}

func createDemoProducts(ctx context.Context) error {
	return schema.Create(ctx, "demo_products", func(table *schema.Blueprint) {
		table.ID()
		table.String("name").Unique()
		table.ForeignID("seller_id").References("demo_sellers")
		table.Index("seller_id")
	})
}

func createDemoProductDetails(ctx context.Context) error {
	return schema.Create(ctx, "demo_product_details", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("product_id").Unique().References("demo_products").CascadeOnDelete()
		table.String("sku")
	})
}

func createDemoProductStores(ctx context.Context) error {
	return schema.Create(ctx, "demo_product_stores", func(table *schema.Blueprint) {
		table.ForeignID("product_id").References("demo_products").CascadeOnDelete()
		table.ForeignID("store_id").References("demo_stores").CascadeOnDelete()
		table.Unique("product_id", "store_id")
	})
}

func createDemoProductRelations(ctx context.Context) error {
	return schema.Create(ctx, "demo_product_relations", func(table *schema.Blueprint) {
		table.ForeignID("product_id").References("demo_products").CascadeOnDelete()
		table.ForeignID("related_product_id").References("demo_products").CascadeOnDelete()
		table.Unique("product_id", "related_product_id")
	})
}

func addDemoProductPhoto(ctx context.Context) error {
	return schema.Alter(ctx, "demo_products", func(table *schema.Blueprint) {
		table.String("photo_key").Default("")
		table.BigInteger("revision").Default(1)
	})
}

func addDemoProductVideo(ctx context.Context) error {
	return schema.Alter(ctx, "demo_products", func(table *schema.Blueprint) {
		table.String("video_key").Default("")
	})
}

func addDemoProductTrash(ctx context.Context) error {
	return schema.Alter(ctx, "demo_products", func(table *schema.Blueprint) {
		table.SoftDeletes()
	})
}

func addDemoSellerRevision(ctx context.Context) error {
	return schema.Alter(ctx, "demo_sellers", func(table *schema.Blueprint) {
		table.BigInteger("revision").Default(1)
	})
}

func addDemoSellerClip(ctx context.Context) error {
	return schema.Alter(ctx, "demo_sellers", func(table *schema.Blueprint) {
		table.String("clip_key").Nullable()
	})
}

// Leave existing sellers unassigned. On MySQL either DDL statement can
// commit before Laravel records the migration, so both steps can resume.
func addDemoSellerSlug(ctx context.Context) error {
	const table = "demo_sellers"
	const index = "demo_sellers_slug_unique"
	exists, err := schema.HasColumn(ctx, table, "slug")
	if err != nil {
		return err
	}
	if !exists {
		if err := schema.Alter(ctx, table, func(t *schema.Blueprint) { t.String("slug").Nullable() }); err != nil {
			return err
		}
	}
	if indexed, err := schema.HasUnique(ctx, table, index); err != nil || indexed {
		return err
	}
	return schema.Alter(ctx, table, func(t *schema.Blueprint) { t.Unique("slug").Name(index) })
}

func addDemoStoreLifecycle(ctx context.Context) error {
	return schema.Alter(ctx, "demo_stores", func(table *schema.Blueprint) {
		table.BigInteger("revision").Default(1)
		table.SoftDeletes()
	})
}

func createDemoCollections(ctx context.Context) error {
	return schema.Create(ctx, "demo_collections", func(table *schema.Blueprint) {
		table.ID()
		table.String("name").Unique()
		table.ForeignID("seller_id").References("demo_sellers")
		table.BigInteger("revision").Default(1)
	})
}

func createDemoCollectionProducts(ctx context.Context) error {
	return schema.Create(ctx, "demo_collection_products", func(table *schema.Blueprint) {
		table.ForeignID("collection_id").References("demo_collections").CascadeOnDelete()
		table.ForeignID("product_id").References("demo_products")
		table.Unique("collection_id", "product_id")
	})
}
