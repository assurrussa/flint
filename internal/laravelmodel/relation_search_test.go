package laravelmodel_test

import (
	"context"
	"errors"
	"testing"

	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func TestRelationChoiceSearchUsesCreateAuthorization(t *testing.T) {
	scope := func(_ context.Context, q *model.Builder[relatedCategory]) *model.Builder[relatedCategory] {
		return q.WhereEq("available", true)
	}
	def, options := relatedResource(scope)
	options.Authorize = func(_ context.Context, op resource.Operation, _ *relatedProduct) error {
		if op == resource.Create {
			return resource.ErrForbidden
		}
		return nil
	}
	options.Relations = []laravelmodel.Relation[relatedProduct]{
		laravelmodel.BelongsTo[relatedProduct]("category", "Category", "category",
			scope, func(c relatedCategory) string { return c.Name }, fields.Editable(), fields.SearchChoicesBy("name")),
	}
	store, err := laravelmodel.Compile(def, options)
	if err != nil {
		t.Fatal(err)
	}
	// No DB is attached: a denied search must not reach a catalogue query.
	_, err = store.SearchChoices(t.Context(), "", resource.Create, "category", "hidden")
	if !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("expected create policy to deny search, got %v", err)
	}
}
