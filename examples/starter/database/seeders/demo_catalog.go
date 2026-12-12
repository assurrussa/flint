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

	productValues := db.Values{"seller_id": seller.ID}
	related := make([]int64, 0, 2)
	for _, name := range []string{"Desk Mat", "Cable Clip"} {
		product, _, err := model.FirstOrCreate[models.DemoProduct](ctx, db.Values{nameColumn: name}, productValues)
		if err != nil {
			return err
		}
		related = append(related, product.ID)
	}

	lamp, created, err := model.FirstOrCreate[models.DemoProduct](ctx, db.Values{nameColumn: "Signal Lamp"}, productValues)
	if err != nil || !created {
		return err
	}

	detail := models.DemoProductDetail{SKU: "DEMO-LAMP"}
	if err := model.CreateRelated(ctx, &lamp, "detail", &detail); err != nil {
		return err
	}
	if err := model.Attach(ctx, &lamp, "stores", stores...); err != nil {
		return err
	}

	return model.Attach(ctx, &lamp, "related_products", related...)
}
