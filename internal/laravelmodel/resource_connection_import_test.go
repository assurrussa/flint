package laravelmodel_test

import (
	"context"
	"strings"
	"testing"

	excel "github.com/assurrussa/laravel-go-excel"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func TestResourceConnectionImportLookup(t *testing.T) {
	panel, business := relationDB(t), relationDB(t)
	for conn, category := range map[*db.DB]string{panel: "Panel only", business: "Stationery"} {
		if err := model.Create(conn.Context(t.Context()), &relatedCategory{Name: category, Available: true}); err != nil {
			t.Fatal(err)
		}
	}
	categories, err := laravelmodel.Compile(resource.Definition[relatedCategory]{
		Key: "categories", Title: "Categories", Fields: []resource.Field{fields.Text("name", "Name")},
	}, laravelmodel.Options[relatedCategory]{
		Connection: business,
		Authorize:  func(context.Context, resource.Operation, *relatedCategory) error { return nil },
		Scope: func(ctx context.Context, q *model.Builder[relatedCategory]) *model.Builder[relatedCategory] {
			// An old scope can accidentally rebind its query to the importing resource.
			return q.On(db.From(ctx))
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	def, opts := relatedResource(func(_ context.Context, q *model.Builder[relatedCategory]) *model.Builder[relatedCategory] {
		return q.WhereEq("available", true)
	})
	opts.Import = new(laravelmodel.ImportOptions[relatedProduct]).Fields("category").
		ResolveBy("category", "categories", "name").MatchBy("category").AllowCreate()
	products, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	resources := map[string]laravelmodel.Compiled{"products": products, "categories": categories}
	if err := laravelmodel.BindImports(resources); err != nil {
		t.Fatal(err)
	}
	preview := func(ctx context.Context, category string) (importing.Preview, error) {
		check, err := asCap[laravelmodel.Importable](t, products).PrepareImport(accesscheck.Bind(ctx, exportGrants{
			"resource.products.list": {{}}, "resource.products.import": {{}}, "resource.products.create": {{}},
			"resource.categories.list": {{}},
		}))
		if err != nil {
			t.Fatal(err)
		}
		csv := "category\n" + category + "\n"
		return check(importing.Request{Format: excel.CSV, Reader: strings.NewReader(csv), Size: int64(len(csv))})
	}
	if got, err := preview(business.Context(t.Context()), "Stationery"); err != nil || got.Create != 1 {
		t.Fatalf("same-connection lookup = %+v, %v", got, err)
	}
	if got, err := preview(panel.Context(t.Context()), "Panel only"); err == nil || got.Create != 0 {
		t.Fatalf("resolved a business category against the panel database: %+v, %v", got, err)
	}
}
