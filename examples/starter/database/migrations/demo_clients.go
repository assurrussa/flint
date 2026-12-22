package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func DemoClients() []db.Migration {
	return []db.Migration{
		{Name: "2026_12_22_070000_create_demo_car_makes", Run: func(ctx context.Context) error {
			return schema.Create(ctx, "demo_car_makes", func(table *schema.Blueprint) {
				table.ID()
				table.String("name").Unique()
			})
		}},
		{Name: "2026_12_22_070001_create_demo_car_models", Run: func(ctx context.Context) error {
			return schema.Create(ctx, "demo_car_models", func(table *schema.Blueprint) {
				table.ID()
				table.BigInteger("make_id")
				table.String("name")
				table.Unique("make_id", "name")
			})
		}},
		{Name: "2026_12_22_070002_create_demo_clients", Run: func(ctx context.Context) error {
			return schema.Create(ctx, "demo_clients", func(table *schema.Blueprint) {
				table.ID()
				table.String("seed_key").Unique()
				table.String("name")
				table.BigInteger("make_id")
				table.BigInteger("model_id")
				table.BigInteger("year")
				table.Text("note")
				table.BigInteger("quality").Default(0)
				table.BigInteger("service").Default(0)
				table.BigInteger("review").Default(0)
				table.BigInteger("follow_up").Default(0)
				table.BigInteger("rate_before")
				table.BigInteger("revision")
			})
		}},
	}
}
