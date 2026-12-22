// Package migrations defines the example application's database schema.
package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
	"go.laravel.com/session"
)

// All are the ordered Laravel migrations for the example and its test fixtures.
var All = []db.Migration{
	{Name: "2026_12_03_100000_create_users_table", Run: createUsers},
	{Name: "2026_12_03_100001_create_sessions_table", Run: session.CreateTable},
	{Name: "2026_12_03_100002_create_categories_table", Run: createCategories},
	{Name: "2026_12_03_100003_create_category_changes_table", Run: createCategoryChanges},
	{Name: "2026_12_07_050000_create_demo_sellers_table", Run: createDemoSellers},
	{Name: "2026_12_07_050001_create_demo_stores_table", Run: createDemoStores},
	{Name: "2026_12_07_050002_create_demo_products_table", Run: createDemoProducts},
	{Name: "2026_12_07_050003_create_demo_product_details_table", Run: createDemoProductDetails},
	{Name: "2026_12_07_050004_create_demo_product_stores_table", Run: createDemoProductStores},
	{Name: "2026_12_07_050005_create_demo_product_relations_table", Run: createDemoProductRelations},
	{Name: "2026_12_07_050006_add_demo_product_photo", Run: addDemoProductPhoto},
	{Name: "2026_12_07_050007_add_demo_product_video", Run: addDemoProductVideo},
	{Name: "2026_12_09_090000_add_demo_product_trash", Run: addDemoProductTrash},
	{Name: "2026_12_09_090001_add_demo_seller_revision", Run: addDemoSellerRevision},
	{Name: "2026_12_09_105000_add_demo_seller_clip", Run: addDemoSellerClip},
	{Name: "2026_12_12_150000_add_demo_store_lifecycle", Run: addDemoStoreLifecycle},
	{Name: "2026_12_12_160000_add_demo_product_price", Run: addDemoProductPrice},
	{Name: "2026_12_12_160001_create_demo_orders", Run: createDemoOrders},
	{Name: "2026_12_12_160002_create_demo_order_items", Run: createDemoOrderItems},
	{Name: "2026_12_12_170000_add_demo_order_lifecycle", Run: addDemoOrderLifecycle},
	{Name: "2026_12_13_100000_add_demo_product_sku", Run: addDemoProductSKU},
	{Name: "2026_12_13_100001_copy_demo_product_skus", Run: copyDemoProductSKUs},
	{Name: "2026_12_13_100002_index_demo_product_skus", Run: indexDemoProductSKUs},
	{Name: "2026_12_13_100003_retire_demo_product_details", Run: retireDemoProductDetails},
	{Name: "2026_12_13_100004_project_demo_product_details", Run: projectDemoProductDetails},
	{Name: "2026_12_15_100000_create_demo_collections", Run: createDemoCollections},
	{Name: "2026_12_15_100001_create_demo_collection_products", Run: createDemoCollectionProducts},
	{Name: "2026_12_15_130000_add_demo_order_billing_address", Run: addDemoOrderBillingAddress},
	{Name: "2026_12_18_100000_add_demo_seller_slug", Run: addDemoSellerSlug},
	{Name: "2026_12_22_100000_product_translation", Run: func(ctx context.Context) error {
		return schema.Alter(ctx, "demo_products", func(table *schema.Blueprint) {
			table.String("name_english").Length(255).Default("")
		})
	}},
}

func createUsers(ctx context.Context) error {
	return schema.Create(ctx, "users", func(table *schema.Blueprint) {
		table.ID()
		table.String("email").Unique()
		table.String("password")
		table.RememberToken()
		table.BigInteger("team_id")
		table.Boolean("admin")
	})
}

func createCategories(ctx context.Context) error {
	return schema.Create(ctx, "categories", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("team_id")
		table.String("display_name")
		table.Text("description")
		table.Boolean("enabled")
		table.BigInteger("revision")
		table.String("search_name")
		table.Boolean("locked")

		table.Index("team_id")
	})
}

func createCategoryChanges(ctx context.Context) error {
	return schema.Create(ctx, "category_changes", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("category_id")
		table.String("operation")

		table.Index("category_id")
	})
}
