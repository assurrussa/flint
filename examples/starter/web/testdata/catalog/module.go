// Package catalog supplies a reusable Flint module. The application owns
// both Laravel models, their visibility scopes, the database and the policy.
package catalog

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

// StockCodeFieldFor binds the same code editor to any text column.
func StockCodeFieldFor(key, label string, options ...fields.Option) flint.Field {
	defaults := []fields.Option{fields.Editable(), fields.Component("catalog.code")}
	return fields.Text(key, label, append(defaults, options...)...)
}

// Tags edits a db.JSON[[]string] with server-defined choices.
func Tags(key, label string, choices []resource.Choice, options ...fields.Option) flint.Field {
	defaults := []fields.Option{fields.Editable(), fields.Component("catalog.tags")}
	return fields.MultiSelect(key, label, choices, append(defaults, options...)...)
}

// Config binds the package to the application's product and supplier models.
type Config[P, S any] struct {
	Connection    *db.DB
	ProductScope  func(*model.Builder[P]) *model.Builder[P]
	SupplierScope func(*model.Builder[S]) *model.Builder[S]
	Authorize     func(context.Context, flint.Principal) error
	Published     func(P) bool
}

func (cfg Config[P, S]) authorize(ctx context.Context) error {
	principal, ok := flint.PrincipalFrom(ctx)
	if !ok || cfg.Authorize == nil {
		return resource.ErrForbidden
	}
	return cfg.Authorize(ctx, principal)
}

func configure[T any](conn *db.DB, scope func(*model.Builder[T]) *model.Builder[T],
	authorize func(context.Context) error,
) func(*flint.Resource[T]) {
	return func(res *flint.Resource[T]) {
		res.Connection = conn
		res.Scope = crud.ModelScope(scope)
		res.Authorize = func(ctx context.Context, op resource.Operation, _ *T) error {
			if op != resource.List && op != resource.Update && op != resource.Create {
				return resource.ErrForbidden
			}
			return authorize(ctx)
		}
	}
}

// Module installs two resources and a custom editor on the application's panel.
func Module[P, S any](cfg Config[P, S]) flint.Module {
	const title = "Catalog desk"
	desk := flint.Page(flint.PageOptions{
		ID: "catalog.desk", Path: "/catalog-desk", Title: title, Component: "Catalog/Desk",
		Authorize: func(r *web.Request) error { return cfg.authorize(r) },
		Load:      loadDesk,
	})
	desk.HeaderLinks = []flint.HeaderLink{{ID: "catalog.open", Label: title, Destination: desk.ID, Icon: "folder"}}
	suppliers := flint.Resource[S]{
		Key: "suppliers", Title: "Suppliers", Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{StockCodeFieldFor("vendor_code", "Vendor code", fields.Required())},
	}
	configure(cfg.Connection, cfg.SupplierScope, cfg.authorize)(&suppliers)
	desk.Resources = []flint.Registration{
		cfg.products(),
		flint.Model(suppliers),
	}
	return desk
}

func (cfg Config[P, S]) products() flint.Registration {
	publish := flint.Action[P]("publish", "Publish").
		Authorize(func(ctx context.Context, _ P) error { return cfg.authorize(ctx) }).
		Available(func(_ context.Context, row P) string {
			if cfg.Published != nil && cfg.Published(row) {
				return "Already published"
			}
			return ""
		}).
		Confirm("Publish this product?").Writes("published").
		Handle(func(context.Context, P) (map[string]any, error) {
			return map[string]any{"published": true}, nil
		})
	res := flint.Resource[P]{
		Key: "products", Title: "Products", Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			StockCodeFieldFor("sku", "SKU", fields.Required(), fields.Sortable()),
			fields.Text("title", "Title", fields.Editable(), fields.Required()),
			Tags("tags", "Tags", []resource.Choice{{Value: "red", Label: "Red"}, {Value: "green", Label: "Green"}}),
			fields.Integer("price", "Price", fields.Editable(), fields.Required()),
			fields.Boolean("published", "Published"),
		},
		Presentation: resource.Presentation{EditLayout: &resource.FormLayout{Tabs: []resource.FormTab{{
			Key: "product", Title: "Product", Fields: []string{"tags"},
			Sections: []resource.FormSection{
				{Key: "general", Title: "General", Fields: []string{"sku", "title"}, SaveIndependently: true},
				{Key: "pricing", Title: "Pricing", Fields: []string{"price"}, SaveIndependently: true},
			},
		}}}},
		Actions: []flint.RecordAction[P]{publish},
	}
	configure(cfg.Connection, cfg.ProductScope, cfg.authorize)(&res)
	return flint.Model(res)
}

func loadDesk(r *web.Request) (any, error) {
	page, err := flint.From(r).Records().List(r, "products", resource.Query{Page: 1})
	if err != nil {
		return nil, err
	}
	rows := make([]map[string]any, 0, len(page.Records))
	for _, row := range page.Records {
		rows = append(rows, map[string]any{"id": row.ID, "values": map[string]any{
			"sku": row.Values["sku"], "title": row.Values["title"], "published": row.Values["published"],
		}})
	}
	data := map[string]any{"rows": rows}
	if len(page.Records) != 0 {
		data["sections"], err = flint.EditSections(r, "products", page.Records[0].ID, "general", "pricing")
	}
	return data, err
}
