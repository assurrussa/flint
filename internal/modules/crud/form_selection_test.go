package crud_test

import (
	"context"
	"testing"

	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func TestFormSelectionUnderCustomPrefix(t *testing.T) {
	const base = "/office/articles"
	const selection = "?filter.active=true&sort=-name"
	def := flint.Resource[article]{
		Key: "articles", Title: "Articles", Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.Text("name", "Title", fields.Sortable(), fields.Editable()),
			fields.Boolean("active", "Active", fields.Editable(), fields.Filterable(), fields.Initial(true)),
		},
	}
	client := articleClient(t, flint.Model(def.WithOptions(flint.ModelOptions[article]{
		Scope:     func(_ context.Context, q *model.Builder[article]) *model.Builder[article] { return q },
		Authorize: func(context.Context, resource.Operation, *article) error { return nil },
	})))
	const extra = "&return_to=https://outside.invalid/&backUrl=/office/other"
	client.Get(base+"?view=~").AssertOK().AssertProp("formQuery", "view=~")
	client.Get(base+"/create?view=~"+extra).AssertOK().AssertProp("backUrl", base+"?view=~")
	client.Get(base+selection+extra).AssertOK().AssertProp("formQuery", selection[1:])
	client.Get(base+"/create"+selection+extra).AssertOK().AssertProp("initialValues.active", true).
		AssertProp("backUrl", base+selection).AssertProp("submitUrl", base)
	for _, invalid := range []string{"sort=other", "page=0", "filter.active=not-bool", "page=2&page=3", "filter.other=1"} {
		client.Get(base + "/create?" + invalid).AssertOK().AssertPropMissing("backUrl")
	}
	client.PostJSON(base+selection+extra, map[string]any{"values": map[string]any{"name": "New", "active": true}}).
		AssertOK().AssertJSONPath("location", base+selection)
	client.Get(base+"/1/edit"+selection).AssertOK().AssertProp("backUrl", base+selection).
		AssertProp("submitUrl", base+"/1").AssertProp("deleteUrl", base+"/1").AssertPropMissing("initialValues")
	client.DeleteJSON(base+"/1"+selection, map[string]string{"revision": "1"}).
		AssertOK().AssertJSONPath("location", base+selection)
}
