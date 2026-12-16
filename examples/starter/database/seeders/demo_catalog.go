package seeders

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/examples/starter/models"
)

func demoCatalog(ctx context.Context) error {
	return db.Transaction(ctx, seedDemoCatalog)
}

func seedDemoCatalog(ctx context.Context) error {
	const nameColumn = "name"

	seller, _, err := model.FirstOrCreate[models.DemoSeller](ctx, db.Values{nameColumn: "Northwind Works"}, nil)
	if err != nil {
		return err
	}

	stores := make([]int64, 0, 2)
	for _, name := range []string{"Riverside", "Hilltop"} {
		store, _, err := model.FirstOrCreate[models.DemoStore](ctx, db.Values{nameColumn: name}, db.Values{"revision": 1})
		if err != nil {
			return err
		}
		stores = append(stores, store.ID)
	}

	related := make([]int64, 0, 2)
	var items []models.DemoOrderItem
	for _, sample := range []struct {
		name            string
		price, quantity int64
	}{{"Desk Mat", 150_000, 2}, {"Cable Clip", 20_000, 3}} {
		product, _, err := model.FirstOrCreate[models.DemoProduct](ctx, db.Values{nameColumn: sample.name},
			db.Values{"seller_id": seller.ID, "price": sample.price})
		if err != nil {
			return err
		}
		related = append(related, product.ID)
		if product.DeletedAt == nil && product.SellerID == seller.ID && product.Price >= 0 && product.Price <= models.MaxDemoPrice {
			items = append(items, models.DemoOrderItem{
				ProductID: product.ID, Quantity: sample.quantity, Price: product.Price, Amount: product.Price * sample.quantity,
				Position: int64(len(items) + 1), Revision: 1,
			})
		}
	}
	if err := seedDemoOrder(ctx, seller.ID, items); err != nil {
		return err
	}

	// An import may have renamed or trashed the seeded lamp. Its key stays reserved.
	const lampSKU = "DEMO-LAMP"
	reserved, err := model.Query[models.DemoProduct]().WhereEq("seller_id", seller.ID).WhereEq("sku", lampSKU).Exists(ctx)
	if err != nil || reserved {
		return err
	}
	lamp, created, err := model.FirstOrCreate[models.DemoProduct](ctx, db.Values{nameColumn: "Signal Lamp"},
		db.Values{"seller_id": seller.ID, "price": 250_000, "sku": lampSKU})
	if err != nil || !created {
		return err
	}

	if err := model.AttachTo(ctx, &lamp, "stores", stores...); err != nil {
		return err
	}

	return model.AttachTo(ctx, &lamp, "related_products", related...)
}

// Re-running the seeder preserves price snapshots, edits and trashed orders.
func seedDemoOrder(ctx context.Context, seller int64, items []models.DemoOrderItem) error {
	exists, err := model.Query[models.DemoOrder]().Exists(ctx)
	if err != nil || exists || len(items) == 0 {
		return err
	}
	order := models.DemoOrder{SellerID: seller, Fulfillment: "pickup", Revision: 1}
	for _, item := range items {
		order.Total += item.Amount
	}
	if err := model.Create(ctx, &order); err != nil {
		return err
	}
	for i := range items {
		if err := model.CreateRelated(ctx, &order, &items[i], "items"); err != nil {
			return err
		}
	}
	return nil
}
