package laravelmodel_test

import (
	"context"
	"testing"

	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type projectionProduct struct {
	model.Model
	ID       int64
	SellerID int64
	Name     string
	Seller   *projectionSeller `model:"belongs_to,foreign_key=seller_id"`
	Stores   []projectionStore `model:"has_many,foreign_key=product_id"`
}

type projectionSeller struct {
	ID   int64
	Name string
}

type projectionStore struct {
	ID        int64
	ProductID int64
	Name      string
}

func TestCompileNativeRelationProjection(t *testing.T) {
	t.Parallel()
	opts := laravelmodel.Options[projectionProduct]{
		Scope: func(_ context.Context, query *model.Builder[projectionProduct]) *model.Builder[projectionProduct] {
			return query
		},
		Authorize: func(context.Context, resource.Operation, *projectionProduct) error { return nil },
	}
	for _, tc := range []struct {
		name  string
		field resource.Field
		valid bool
	}{
		{"to one", fields.Text("seller.name", "Seller"), true},
		{"to many", fields.Text("stores.name", "Stores"), true},
		{"not an association", fields.Text("name.name", "Invalid"), false},
		{"not mapped", fields.Text("seller.unknown", "Invalid"), false},
		{"not text", fields.Text("seller.id", "Invalid"), false},
		{"not writable", fields.Text("seller.name", "Invalid", fields.Editable()), false},
		{"not sortable", fields.Text("seller.name", "Invalid", fields.Sortable()), false},
		{"filterable", fields.Text("seller.name", "Seller", fields.Filterable()), true},
		{"searchable", fields.Text("seller.name", "Seller", fields.Searchable()), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := laravelmodel.Compile(resource.Definition[projectionProduct]{
				Key: "products", Title: "Products", Fields: []resource.Field{tc.field},
			}, opts)
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v, error=%v", tc.valid, err)
			}
		})
	}
}

func TestNativeRelationProjectionPreservesScopedPreload(t *testing.T) {
	ctx := relationDB(t).Context(t.Context())
	category := relatedCategory{Name: "Excluded by scope", Available: true}
	if err := model.Create(ctx, &category); err != nil {
		t.Fatal(err)
	}
	product := relatedProduct{CategoryID: &category.ID}
	if err := model.Create(ctx, &product); err != nil {
		t.Fatal(err)
	}
	def, opts := relatedResource(nil)
	opts.Relations = nil
	def.Fields = []resource.Field{fields.Text("category.name", "Category")}
	filter := func(related *model.Builder[relatedCategory]) *model.Builder[relatedCategory] {
		return related.WhereEq("available", false)
	}
	for _, tc := range []struct {
		name     string
		required bool
		wantRows int
	}{
		{"optional category leaves the parent visible", false, 1},
		{"host requires a matching category", true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts.Scope = func(_ context.Context, query *model.Builder[relatedProduct]) *model.Builder[relatedProduct] {
				if tc.required {
					return query.WithRequiredWhere("category", filter)
				}
				return query.WithWhere("category", filter)
			}
			compiled, err := laravelmodel.Compile(def, opts)
			if err != nil {
				t.Fatal(err)
			}
			page, err := compiled.List(ctx, resource.Query{})
			if err != nil {
				t.Fatal(err)
			}
			if len(page.Records) != tc.wantRows || tc.wantRows == 1 && page.Records[0].Values["category.name"] != "" {
				t.Fatalf("expected %d rows without a category label, got %+v", tc.wantRows, page.Records)
			}
		})
	}
}
