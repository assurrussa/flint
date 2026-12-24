package laravelmodel_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func TestReactiveHiddenDependencyKeepsStoredResults(t *testing.T) {
	t.Parallel()
	ctx, _ := quoteFixture(t)
	def, opts := quoteDefinition()
	def.Presentation.Rules = map[string]resource.FieldRules{"item": {VisibleWhen: resource.Equal("vendor", "east")}}
	opts.Relations = []laravelmodel.Relation[quoteForm]{
		laravelmodel.BelongsTo[quoteForm]("item", "Item", "item",
			func(_ context.Context, q *model.Builder[quoteItem]) *model.Builder[quoteItem] {
				return q.WhereEq("active", true)
			},
			func(row quoteItem) string { return row.Name }, fields.Editable(), fields.SearchChoicesBy("name")),
	}
	c, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	input := quoteValues()
	input.Expected = map[string]json.RawMessage{"unit_price": json.RawMessage("151")}
	saved, err := c.Create(ctx, input)
	if err != nil || saved.Values["unit_price"] != "151" || saved.Values["total"] != "312" {
		t.Fatalf("initial price: %+v, %v", saved, err)
	}
	patch := resource.Mutation{Revision: saved.Revision, Values: map[string]json.RawMessage{
		"vendor": json.RawMessage(`"west"`), "method": json.RawMessage(`"west"`),
	}}
	preview, err := asCap[laravelmodel.ReactiveResource](t, c).PreviewForm(ctx, saved.ID, patch, nil)
	if err != nil || len(preview.Computed) != 0 || len(preview.Invalid) != 0 || !slices.Contains(preview.Disabled, "item") {
		t.Fatalf("hidden product preview: %+v, %v", preview, err)
	}
	if _, err = c.Update(ctx, saved.ID, patch); err != nil {
		t.Fatal(err)
	}
	current, err := model.Query[quoteForm]().Find(ctx, saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if current.Vendor != "west" || current.ItemID != 51 || current.UnitPrice != 151 || current.Total != 312 {
		t.Fatalf("hidden dependency changed stored results without recalculation: %+v", current)
	}
}

func TestRepeaterWithoutPositionRejectsUnpersistableOrder(t *testing.T) {
	t.Parallel()
	ctx, _, p := basketFixture(t)
	def, opts := p.definition()
	opts.Repeaters = []laravelmodel.Group[basket]{p.lines().Reorderable("")}
	// An order-sensitive aggregate must use the same first row on preview,
	// save and reload.
	first := laravelmodel.Computed("total", []string{"lines"}, func(
		_ context.Context, d laravelmodel.Draft[basket],
	) (int64, error) {
		if len(d.Current.Lines) == 0 {
			return 0, nil
		}
		return d.Current.Lines[0].Quantity, nil
	})
	opts.Reactive = []laravelmodel.Reaction[basket]{first.Persist()}
	c, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	react := asCap[laravelmodel.ReactiveResource](t, c)
	x, y, extra := basketItem("1", "1", "2"), basketItem("2", "3", "3"), basketItem("", "", "4")
	for _, patch := range []resource.Mutation{basketEdit(y, x), basketEdit(x, extra, y)} {
		if _, err = react.PreviewForm(ctx, "1", patch, nil); !errors.Is(err, resource.ErrInvalidQuery) {
			t.Errorf("preview accepted an order that cannot be persisted: %v", err)
		}
		if _, err = c.Update(ctx, "1", patch); !errors.Is(err, resource.ErrInvalidQuery) {
			t.Fatalf("save accepted an order that cannot be persisted: %v", err)
		}
	}
	saved, err := c.Update(ctx, "1", basketEdit(x, y, extra))
	if err != nil {
		t.Fatal(err)
	}
	preview, err := react.PreviewForm(ctx, "1", resource.Mutation{}, nil)
	if err != nil || len(preview.Rows["lines"]) != 3 || saved.Values["total"] != "2" || preview.Computed["total"] != "2" {
		t.Fatalf("append and reload: saved=%+v, preview=%+v, err=%v", saved, preview, err)
	}
}
