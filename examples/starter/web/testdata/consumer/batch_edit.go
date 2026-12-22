package main

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"example.test/flint-consumer/bootstrap"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

// StorePrice demonstrates multi-row price editing with minor-unit RUB and USD values.
type StorePrice struct {
	ID       int64
	Revision int64
	SKU      string
	Price    int64 // kopecks (RUB)
	UsdPrice int64 // cents (USD)
	Active   bool
	Locked   bool
}

func (StorePrice) TableName() string { return "store_prices" }

// ShiftLimit demonstrates multi-row shift capacity editing with booked-seat validation.
type ShiftLimit struct {
	ID        int64
	Revision  int64
	ShiftName string
	Booked    int64
	Capacity  int64
	Open      bool
}

func (ShiftLimit) TableName() string { return "shift_limits" }

func runBatchEdit(env *config.Env) error {
	host, panel := bootstrap.BuildWithModules(env, func(modules []flint.Module) []flint.Module {
		return append(modules,
			flint.Module{
				ID:        "commerce.batch",
				Resources: []flint.Registration{storePricesResource(), shiftLimitsResource()},
			},
			priceDeskPage(),
		)
	})
	host.Migrations = append(host.Migrations,
		db.Migration{Name: "2026_12_16_100000_create_batch_edit_tables", Run: createBatchEditTables},
	)
	host.Seeders = append(slices.Clone(host.Seeders),
		laravel.Seeder{Name: "batch_edit", Run: seedBatchEditData},
	)
	return panel.Run(host)
}

func createBatchEditTables(ctx context.Context) error {
	if err := schema.Create(ctx, "store_prices", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("revision").Default(1)
		table.String("sku")
		table.BigInteger("price")
		table.BigInteger("usd_price")
		table.Boolean("active")
		table.Boolean("locked")
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "shift_limits", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("revision").Default(1)
		table.String("shift_name")
		table.BigInteger("booked")
		table.BigInteger("capacity")
		table.Boolean("open")
	})
}

func seedBatchEditData(ctx context.Context) error {
	prices := []StorePrice{
		{SKU: "A-07", Price: 11000, UsdPrice: 120, Active: true, Revision: 1},
		{SKU: "B-09", Price: 12000, UsdPrice: 135, Active: true, Revision: 1},
		{SKU: "C-10", Price: 12500, UsdPrice: 140, Active: true, Revision: 1},
		{SKU: "D-11", Price: 15000, UsdPrice: 165, Active: true, Locked: true, Revision: 1},
	}
	for i := range prices {
		if err := model.Create(ctx, &prices[i]); err != nil {
			return err
		}
	}
	shifts := []ShiftLimit{
		{ShiftName: "Morning", Booked: 8, Capacity: 10, Open: true, Revision: 1},
		{ShiftName: "Evening", Booked: 4, Capacity: 12, Open: true, Revision: 1},
		{ShiftName: "Night", Booked: 2, Capacity: 6, Open: false, Revision: 1},
	}
	for i := range shifts {
		if err := model.Create(ctx, &shifts[i]); err != nil {
			return err
		}
	}
	return nil
}

func storePricesResource() flint.Registration {
	return flint.Model(flint.Resource[StorePrice]{
		Key:         "store-prices",
		Title:       "Store prices",
		Titles:      map[string]string{"ru": "Цены магазинов"},
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.Integer("id", "ID", fields.Sortable()),
			fields.Text("sku", "SKU", fields.Labels(map[string]string{"ru": "Артикул"})),
			fields.Integer("price", "Price (RUB)", fields.Currency("RUB"), fields.Editable(), fields.Required(),
				fields.Labels(map[string]string{"ru": "Цена (RUB)"})),
			fields.Integer("usd_price", "Price (USD)", fields.Currency("USD"), fields.Editable(), fields.Required(),
				fields.Labels(map[string]string{"ru": "Цена (USD)"})),
			fields.Boolean("active", "Active", fields.Editable(), fields.Labels(map[string]string{"ru": "В продаже"})),
		},
		BatchEdit: []string{"price", "usd_price", "active"},
	}, flint.ModelOptions[StorePrice]{
		Scope: func(_ context.Context, q *model.Builder[StorePrice]) *model.Builder[StorePrice] { return q },
		Authorize: func(ctx context.Context, op resource.Operation, _ *StorePrice) error {
			if _, ok := flint.PrincipalFrom(ctx); ok && (op == resource.List || op == resource.Update) {
				return nil
			}
			return resource.ErrForbidden
		},
		AuthorizeEdit: func(_ context.Context, row StorePrice) error {
			if row.Locked {
				return resource.ErrForbidden
			}
			return nil
		},
		ValidateUpdate: func(_ context.Context, row StorePrice) (validation.Errors, error) {
			var invalid validation.Errors
			if row.Price < 0 || row.Active && row.Price == 0 {
				invalid.Add("price", "Price must be greater than zero while active.")
			}
			if row.UsdPrice < 0 {
				invalid.Add("usd_price", "USD price cannot be negative.")
			}
			return invalid, nil
		},
	})
}

func shiftLimitsResource() flint.Registration {
	return flint.Model(flint.Resource[ShiftLimit]{
		Key:         "shift-limits",
		Title:       "Shift limits",
		Titles:      map[string]string{"ru": "Лимиты смен"},
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.Integer("id", "ID", fields.Sortable()),
			fields.Text("shift_name", "Shift", fields.Labels(map[string]string{"ru": "Смена"})),
			fields.Integer("booked", "Booked", fields.Labels(map[string]string{"ru": "Занято"})),
			fields.Integer("capacity", "Capacity", fields.Editable(), fields.Required(),
				fields.Labels(map[string]string{"ru": "Лимит мест"})),
			fields.Boolean("open", "Open", fields.Editable(), fields.Labels(map[string]string{"ru": "Открыта"})),
		},
		BatchEdit: []string{"capacity", "open"},
	}, flint.ModelOptions[ShiftLimit]{
		Scope: func(_ context.Context, q *model.Builder[ShiftLimit]) *model.Builder[ShiftLimit] { return q },
		Authorize: func(ctx context.Context, op resource.Operation, _ *ShiftLimit) error {
			if _, ok := flint.PrincipalFrom(ctx); ok && (op == resource.List || op == resource.Update) {
				return nil
			}
			return resource.ErrForbidden
		},
		ValidateUpdate: func(_ context.Context, row ShiftLimit) (validation.Errors, error) {
			var invalid validation.Errors
			if row.Capacity < row.Booked {
				invalid.Add("capacity", "Capacity cannot be lower than already booked seats.")
			}
			return invalid, nil
		},
	})
}

func priceDeskPage() flint.Module {
	load := func(r *web.Request) (any, error) {
		page, err := flint.From(r).Records().List(r, "store-prices", resource.Query{
			Page: 1,
			Sort: resource.Sort{Key: "id", Direction: resource.Ascending},
		})
		if err != nil {
			return nil, err
		}
		rows := make([]map[string]any, 0, len(page.Records))
		refs := make([]resource.RevisionedID, 0, len(page.Records))
		for _, rec := range page.Records {
			refs = append(refs, resource.RevisionedID{ID: rec.ID, Revision: rec.Revision})
			group := "Outlet"
			if rec.Values["sku"] == "A-07" || rec.Values["sku"] == "B-09" {
				group = "Retail"
			}
			rows = append(rows, map[string]any{
				"group":  group,
				"id":     rec.ID,
				"label":  rec.Values["sku"],
				"values": rec.Values,
			})
		}
		edit, err := flint.DescribeBatchEdit(r, "store-prices", refs)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"rows":       rows,
			"batchEdit":  edit,
			"refreshUrl": flint.PanelURL(r, "/price-desk/rows"),
		}, nil
	}
	return flint.Page(flint.PageOptions{
		ID:        "commerce.price_desk",
		Path:      "/price-desk",
		Title:     "Price desk",
		Titles:    map[string]string{"ru": "Пульт цен"},
		Component: "PriceDesk",
		Authorize: func(r *web.Request) error {
			return flint.From(r).Access().Check(r, flint.ResourcePermission("store-prices", resource.List))
		},
		Load: load,
		API: []flint.Route{{
			Method: http.MethodGet,
			Path:   "/price-desk/rows",
			Handler: func(r *web.Request) *web.Response {
				data, err := load(r)
				if errors.Is(err, resource.ErrForbidden) {
					return web.Abort(http.StatusForbidden)
				}
				if err != nil {
					return web.Fail(err)
				}
				return web.JSON(data)
			},
		}},
	})
}
