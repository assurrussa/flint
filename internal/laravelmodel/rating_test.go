package laravelmodel_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func TestRatingPolicyAtWrite(t *testing.T) {
	t.Parallel()
	ctx := sectionContext(t)
	if err := schema.Create(ctx, "inventory_counters", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("quantity")
		table.BigInteger("limit").Nullable()
		table.String("label")
		table.BigInteger("wire_qty")
		table.BigInteger("wire_cap").Nullable()
		table.BigInteger("revision")
	}); err != nil {
		t.Fatal(err)
	}
	row := inventoryCounter{Revision: 1, Label: "Workshop"}
	if err := model.Create(ctx, &row); err != nil {
		t.Fatal(err)
	}
	allowed := true
	guard := func(ctx context.Context, row inventoryCounter) bool {
		return db.InTransaction(ctx) && allowed && row.Label == "Workshop"
	}
	def := resource.Definition[inventoryCounter]{
		Key: "workshops", Title: "Workshops", Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{
			fields.Rating("quantity", "Teaching", fields.Editable(), fields.Stars(7), fields.RateOnce(), fields.Confirm()),
			fields.Rating("limit", "Facilities", fields.Editable(), fields.CanRateUsing(guard)),
		},
		Presentation: resource.Presentation{EditLayout: &resource.FormLayout{Tabs: []resource.FormTab{{
			Key: "details", Title: "Details", Sections: []resource.FormSection{
				{Key: "teaching", Title: "Teaching", Fields: []string{"quantity"}, Inline: true, SaveIndependently: true},
				{Key: "facilities", Title: "Facilities", Fields: []string{"limit"}, Inline: true, SaveIndependently: true},
			},
		}}}},
	}
	opts := laravelmodel.Options[inventoryCounter]{
		Scope:     func(_ context.Context, q *model.Builder[inventoryCounter]) *model.Builder[inventoryCounter] { return q },
		Authorize: func(context.Context, resource.Operation, *inventoryCounter) error { return nil },
	}
	c, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	sections := asCap[laravelmodel.SectionEditable](t, c)
	forms, err := sections.SectionForms(ctx, "1", []string{"teaching", "facilities"})
	if err != nil {
		t.Fatal(err)
	}
	first := forms["teaching"]
	if !first.Inline || first.Fields[0].Rating.Stars != 7 || !first.Fields[0].Rating.Confirm || len(first.LockedRatings) != 0 {
		t.Fatalf("unexpected rating metadata: %+v", first)
	}
	for _, value := range []string{"0", "-1", "8", "2.5"} {
		_, err := sections.SaveSection(ctx, "1", "teaching", sectionInput(first.SectionDescriptor, "quantity", value))
		if _, valid := errors.AsType[*resource.ValidationError](err); !valid {
			t.Fatalf("invalid rating %q: %v", value, err)
		}
	}
	out, err := sections.SaveSection(ctx, "1", "teaching", sectionInput(first.SectionDescriptor, "quantity", "7"))
	if err != nil || !out.State.Sections["teaching"].LockedRatings["quantity"] {
		t.Fatalf("first rating: %+v %v", out, err)
	}
	change := resource.UpdateCommand{Revision: "2", Values: map[string]any{"quantity": counterValue(4)}}
	if _, err := c.UpdateRecord(ctx, "1", change); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("typed command bypassed one-time policy: %v", err)
	}
	facilities := sectionInput(forms["facilities"].SectionDescriptor, "limit", "3")
	allowed = false
	if _, err := sections.SaveSection(ctx, "1", "facilities", facilities); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("revoked after opening: %v", err)
	}
	allowed = true
	if _, err := sections.SaveSection(ctx, "1", "facilities", facilities); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Update(ctx, "1", resource.Mutation{
		Revision: "3",
		Values:   map[string]json.RawMessage{"limit": json.RawMessage("null")},
	}); err == nil {
		t.Fatal("explicit null erased a rating")
	}
	for _, invalid := range []fields.Option{
		fields.Stars(0),
		fields.CanRateUsing(func(context.Context, sectionOrder) bool { return true }),
	} {
		def.Fields[0] = fields.Rating("quantity", "Teaching", fields.Editable(), invalid)
		if _, err := laravelmodel.Compile(def, opts); err == nil {
			t.Fatal("invalid rating configuration accepted")
		}
	}
}
