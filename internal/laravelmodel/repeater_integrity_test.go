package laravelmodel_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func TestRepeaterOmittedGroupKeepsSparsePositionsAndRevisions(t *testing.T) {
	t.Parallel()
	ctx, c, _ := basketFixture(t)
	if _, err := db.Exec(ctx, "UPDATE basket_lines SET position=position*10 WHERE basket_id=1"); err != nil {
		t.Fatal(err)
	}
	patch := resource.UpdateCommand{Revision: "1", Values: map[string]any{"name": "Updated"}}
	if _, err := c.UpdateRecord(ctx, "1", patch); err != nil {
		t.Fatal(err)
	}
	lines, err := model.Query[basketLine]().WhereEq("basket_id", 1).OrderBy("id").Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || lines[0].Revision != 1 || lines[0].Position != 10 || lines[1].Revision != 3 || lines[1].Position != 20 {
		t.Fatalf("omitted group was rewritten: %+v", lines)
	}
}

func TestRepeaterSwapsUniquePositions(t *testing.T) {
	t.Parallel()
	ctx, c, _ := basketFixture(t)
	if _, err := db.Exec(ctx, "CREATE UNIQUE INDEX basket_order ON basket_lines(basket_id,position)"); err != nil {
		t.Fatal(err)
	}
	input := basketEdit(basketItem("2", "3", "3"), basketItem("1", "1", "2"))
	if _, err := c.Update(ctx, "1", input); err != nil {
		t.Fatal(err)
	}
	lines, err := model.Query[basketLine]().WhereEq("basket_id", 1).OrderBy("position").Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || lines[0].ID != 2 || lines[0].Position != 1 || lines[0].Revision != 4 ||
		lines[1].ID != 1 || lines[1].Position != 2 || lines[1].Revision != 2 {
		t.Fatalf("swap must increment each child revision once: %+v", lines)
	}
}

type quoteParent struct {
	ID       int64
	Revision int64
	Name     string
	Quotes   []nestedQuote `model:"has_many,foreign_key=quote_parent_id"`
}

type nestedQuote struct {
	ID            int64
	Revision      int64
	QuoteParentID int64
	ItemID        int64
	Total         int64
	Item          *quoteItem `model:"belongs_to"`
}

func TestRepeaterVerifiesPlainRelationBeforeComputing(t *testing.T) {
	t.Parallel()
	ctx, _ := quoteFixture(t)
	calls := 0
	total := laravelmodel.Computed("total", []string{"item"}, func(
		_ context.Context, d laravelmodel.Draft[nestedQuote],
	) (int64, error) {
		calls++
		return d.Current.ItemID * 100, nil
	})
	item := laravelmodel.BelongsTo[nestedQuote]("item", "Item", "item",
		func(_ context.Context, q *model.Builder[quoteItem]) *model.Builder[quoteItem] {
			return q.WhereEq("active", true)
		},
		func(row quoteItem) string { return row.Name }, fields.Editable(), fields.Required(), fields.SearchChoicesBy("name"))
	group := laravelmodel.Repeater[quoteParent, nestedQuote]("quotes", "Quotes").
		Fields(fields.Integer("total", "Total")).Relations(item).Reactive(total).
		Authorize(func(context.Context, resource.Operation, quoteParent, *nestedQuote) error { return nil })
	c, err := laravelmodel.Compile(resource.Definition[quoteParent]{
		Key: "test", Title: "Parent", Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{fields.Text("name", "Name", fields.Editable())},
	}, laravelmodel.Options[quoteParent]{
		Scope:     func(_ context.Context, q *model.Builder[quoteParent]) *model.Builder[quoteParent] { return q },
		Authorize: func(context.Context, resource.Operation, *quoteParent) error { return nil },
		Repeaters: []laravelmodel.Group[quoteParent]{group},
	})
	if err != nil {
		t.Fatal(err)
	}
	react := asCap[laravelmodel.ReactiveResource](t, c)
	values := map[string]json.RawMessage{"item": json.RawMessage("51")}
	input := resource.Mutation{Repeaters: map[string][]resource.RowInput{"quotes": {{Values: values}}}}
	search := &resource.FormSearch{Group: "quotes", Field: "item", Term: "Item 51"}
	preview, err := react.PreviewForm(ctx, "", input, search)
	rows := preview.Rows["quotes"]
	if err != nil || len(rows) != 1 || rows[0].Computed["total"] != "5100" || calls != 1 {
		t.Fatalf("active item: rows=%+v, calls=%d, err=%v", rows, calls, err)
	}
	if hits := rows[0].Choices["item"]; len(hits) != 1 || hits[0].Value != "51" {
		t.Fatalf("search in plain row selector: %+v", hits)
	}
	values["item"] = json.RawMessage("53") // Inactive under this relationship's scope.
	preview, err = react.PreviewForm(ctx, "", input, nil)
	rows = preview.Rows["quotes"]
	var invalid *resource.ValidationError
	if err != nil {
		if !errors.As(err, &invalid) || invalid.Fields["quotes.0.item"] == "" {
			t.Fatalf("inactive item: %v", err)
		}
	} else if len(rows) != 1 || rows[0].Invalid["item"] == "" || rows[0].Computed["total"] != nil {
		t.Errorf("inactive item preview returned %d rows without the expected field error", len(rows))
	}
	_, err = c.Create(ctx, input)
	requireReactionCode(t, err, "quotes.0.item", "invalid_choice")
	if calls != 1 {
		t.Fatalf("inactive item reached the computation: %d calls", calls)
	}
}
