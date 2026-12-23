package crud_test

import (
	"context"
	"testing"

	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func TestFullPageShowView(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	t.Parallel()

	def := flint.Resource[article]{
		Key: "articles", Title: "Articles", Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Presentation: resource.Presentation{View: resource.FullPage},
		Fields:       []flint.Field{fields.Text("name", "Name", fields.Editable())},
	}
	opts := modelOptions[article]{
		Scope:     flint.AllRows[article],
		Authorize: func(context.Context, resource.Operation, *article) error { return nil },
	}
	client := articleClient(t, flint.Model(withOptions(def, opts)))
	row := article{Name: "First", Revision: 1}
	if err := model.Create(client.Context(), &row); err != nil {
		t.Fatal(err)
	}
	client.Get("/office/articles").
		AssertOK().
		AssertInertia("Flint/Resources/Index").
		AssertProp("rows.0.viewUrl", "/office/articles/1/view")
	client.Get("/office/articles/1/view").
		AssertOK().
		AssertInertia("Flint/Resources/Show").
		AssertProp("record.id", "1").
		AssertProp("backUrl", "/office/articles")
	client.Get("/office/articles/1/view?page=2").
		AssertOK().
		AssertInertia("Flint/Resources/Show").
		AssertProp("backUrl", "/office/articles?page=2")
}
