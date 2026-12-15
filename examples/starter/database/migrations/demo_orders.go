package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addDemoProductPrice(ctx context.Context) error {
	return schema.Alter(ctx, "demo_products", func(table *schema.Blueprint) {
		table.BigInteger("price").Default(0)
	})
}

func createDemoOrders(ctx context.Context) error {
	return schema.Create(ctx, "demo_orders", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("seller_id").References("demo_sellers")
		table.Index("seller_id")
		table.String("fulfillment")
		table.Text("address")
		table.BigInteger("total")
		table.BigInteger("revision").Default(1)
		table.SoftDeletes()
	})
}

func createDemoOrderItems(ctx context.Context) error {
	return schema.Create(ctx, "demo_order_items", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("order_id").References("demo_orders").CascadeOnDelete()
		table.ForeignID("product_id").References("demo_products")
		table.BigInteger("quantity")
		table.BigInteger("price")
		table.BigInteger("amount")
		table.BigInteger("position")
		table.BigInteger("revision").Default(1)
		table.Index("order_id", "position")
		table.Index("product_id")
	})
}

func addDemoOrderLifecycle(ctx context.Context) error {
	return schema.Alter(ctx, "demo_orders", func(table *schema.Blueprint) {
		table.String("status").Default("draft")
		table.String("cancel_reason").Default("")
		table.Text("cancel_comment").Nullable()
		table.Index("status")
	})
}

func addDemoOrderBillingAddress(ctx context.Context) error {
	return schema.Alter(ctx, "demo_orders", func(table *schema.Blueprint) {
		table.String("billing_address").Default("")
	})
}
