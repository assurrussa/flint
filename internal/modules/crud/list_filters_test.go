package crud_test

import (
	"context"
	"testing"

	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func TestListSearchProps(t *testing.T) {
	const base = "/office/articles"
	opts := flint.ModelOptions[article]{
		Scope:     func(_ context.Context, q *model.Builder[article]) *model.Builder[article] { return q },
		Authorize: func(context.Context, resource.Operation, *article) error { return nil },
	}
	t.Run("Searchable", func(t *testing.T) {
		client := articleClient(t, flint.Model(flint.Resource[article]{
			Key: "articles", Title: "Articles",
			Fields: []flint.Field{fields.Text("name", "Name", fields.Searchable(), fields.Filterable())},
		}.WithOptions(opts)))
		client.Get(base+"?filter.search=++&filter.name=&page=4").AssertOK().
			AssertPropMissing("filters.search").AssertProp("filters.name", "").
			AssertProp("formQuery", "filter.name=&filter.search=++&page=4").
			AssertProp("gridPager.refresh", base+"?filter.search=++&page=1&filter.name=")
		client.Get(base+"?filter.search=+hello+").AssertOK().AssertProp("filters.search", " hello ")
	})
	t.Run("custom scope", func(t *testing.T) {
		opts.Filters = []crud.Option[article]{crud.WithFilters(
			crud.Search(func(q *model.Builder[article], term string) *model.Builder[article] {
				return q.WhereEq("name", term)
			}),
		)}
		client := articleClient(t, flint.Model(flint.Resource[article]{
			Key: "articles", Title: "Articles", Fields: []flint.Field{fields.Text("name", "Name")},
		}.WithOptions(opts)))
		for _, name := range []string{"  ", "other"} {
			if err := model.Create(client.Context(), &article{Name: name}); err != nil {
				t.Fatal(err)
			}
		}
		client.Get(base+"?filter.search=++").AssertOK().AssertProp("filters.search", "  ").
			AssertProp("rows.0.values.name", "  ").AssertPropMissing("rows.1")
	})
}
