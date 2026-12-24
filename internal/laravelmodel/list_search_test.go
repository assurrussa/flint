package laravelmodel_test

import (
	"context"
	"testing"

	"go.laravel.com/model"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type searchableProduct struct {
	ID         int64
	Name       string
	CategoryID *int64
	Category   *relatedCategory `model:"belongs_to,scope=Selectable"`
}

func (searchableProduct) TableName() string { return "related_products" }

func TestNativeRelatedSearchPreservesScopesBeforePagination(t *testing.T) {
	t.Parallel()
	ctx := relationDB(t).Context(t.Context())
	if err := schema.Alter(ctx, "related_products", func(table *schema.Blueprint) {
		table.String("name")
	}); err != nil {
		t.Fatal(err)
	}
	visible := searchProduct(t, ctx, "Visible match", true)
	blocked := searchProduct(t, ctx, "Blocked match", true)
	searchProduct(t, ctx, "Hidden match", false)

	opts := laravelmodel.Options[searchableProduct]{
		Scope: func(_ context.Context, query *model.Builder[searchableProduct]) *model.Builder[searchableProduct] {
			return query.Where("id", "<>", blocked)
		},
		Authorize: func(context.Context, resource.Operation, *searchableProduct) error { return nil },
	}
	compiled, err := laravelmodel.Compile(resource.Definition[searchableProduct]{
		Key: "items", Title: "Items", Pagination: datagrid.Pagination{DefaultSize: 1},
		Fields: []resource.Field{
			fields.Text("name", "Product", fields.Searchable()),
			fields.Text("category.name", "Category", fields.Searchable(), fields.Filterable()),
		},
	}, opts)
	if err != nil {
		t.Fatal(err)
	}
	page, err := compiled.List(ctx, resource.Query{Filters: map[string]string{"search": "match"}})
	if err != nil || page.Total != 1 || len(page.Records) != 1 || page.Records[0].Values["category.name"] != "Visible match" {
		t.Fatalf("want one scoped result for record %d: %+v, %v", visible, page, err)
	}
	for _, query := range []map[string]string{
		{"search": "Hidden"}, {"category.name": "Hidden match"}, {"category.name": "Blocked match"},
	} {
		page, err = compiled.List(ctx, resource.Query{Filters: query})
		if err != nil || page.Total != 0 || len(page.Records) != 0 {
			t.Fatalf("query %v escaped its scope: %+v, %v", query, page, err)
		}
	}
}

func searchProduct(t *testing.T, ctx context.Context, label string, visible bool) int64 {
	t.Helper()
	category := relatedCategory{Name: label, Available: visible}
	if err := model.Create(ctx, &category); err != nil {
		t.Fatal(err)
	}
	product := searchableProduct{Name: "Product", CategoryID: &category.ID}
	if err := model.Create(ctx, &product); err != nil {
		t.Fatal(err)
	}
	return product.ID
}

func TestCustomRelatedSearchUsesTypedNativeScope(t *testing.T) {
	t.Parallel()
	ctx := relationDB(t).Context(t.Context())
	for _, allowed := range []bool{false, true} {
		category := relatedCategory{Name: "Riverside", Available: allowed}
		if err := model.Create(ctx, &category); err != nil {
			t.Fatal(err)
		}
		if err := model.Create(ctx, &relatedProduct{CategoryID: &category.ID}); err != nil {
			t.Fatal(err)
		}
	}
	def, opts := relatedResource(nil)
	opts.Relations = nil
	def.Fields = []resource.Field{fields.Text("category.name", "Category")}
	opts.Filters = []crud.Option[relatedProduct]{crud.WithFilters(crud.Search(
		func(query *model.Builder[relatedProduct], term string) *model.Builder[relatedProduct] {
			return query.HasWhere("category", func(category *model.Builder[relatedCategory]) *model.Builder[relatedCategory] {
				return category.WhereEq("available", true).WhereLike("name", "%"+term+"%", false)
			})
		},
	))}
	compiled, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	page, err := compiled.List(ctx, resource.Query{Filters: map[string]string{"search": "riverside"}})
	if err != nil || page.Total != 1 || len(page.Records) != 1 {
		t.Fatalf("expected only the eligible match: %+v, %v", page, err)
	}
}
