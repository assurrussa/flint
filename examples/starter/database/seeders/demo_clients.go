package seeders

import (
	"context"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/examples/starter/models"
)

// DemoClients is explicit and repeatable. Re-seeding never replaces staff edits.
var DemoClients = laravel.Seeder{Name: "demo-clients", Run: func(ctx context.Context) error {
	return db.Transaction(ctx, seedClients)
}}

func seedClients(ctx context.Context) error {
	for _, sample := range []struct {
		name   string
		models []string
	}{
		{"Hyundai", []string{"Santa Fe", "Tucson"}},
		{"Kia", []string{"Sportage", "Sorento"}},
		{"Toyota", []string{"Corolla", "Yaris"}},
	} {
		brand, _, err := model.FirstOrCreate[models.CarMake](ctx, db.Values{nameColumn: sample.name}, nil)
		if err != nil {
			return err
		}
		for _, name := range sample.models {
			car, _, err := model.FirstOrCreate[models.CarModel](ctx, db.Values{"make_id": brand.ID, nameColumn: name}, nil)
			if err != nil {
				return err
			}
			if name == "Santa Fe" {
				_, _, err = model.FirstOrCreate[models.DemoClient](ctx, db.Values{"seed_key": "client-card"}, db.Values{
					nameColumn: "Alex Morgan", "make_id": brand.ID, "model_id": car.ID, "year": 2013,
					"note": "Call after 3 pm.", "revision": 1, "rate_before": time.Now().Add(24 * time.Hour).Unix(),
				})
				if err != nil {
					return err
				}
			}
		}
	}
	return nil
}
