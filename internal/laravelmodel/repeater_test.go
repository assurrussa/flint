package laravelmodel_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type basket struct {
	ID       int64
	Name     string
	Revision int64
	Total    int64
	Lines    []basketLine `model:"has_many,foreign_key=basket_id"`
}

type basketLine struct {
	ID       int64
	Revision int64
	BasketID int64
	Quantity int64
	Position int64
}

type basketPolicy struct {
	deny     resource.Operation
	failHook error
}

func (p *basketPolicy) lines() laravelmodel.RepeaterSpec[basket, basketLine] {
	return laravelmodel.Repeater[basket, basketLine]("lines", "Items").
		MinItems(1).MaxItems(3).Reorderable("position").
		Fields(fields.Integer("quantity", "Quantity", fields.Required(), fields.Editable())).
		Authorize(func(_ context.Context, op resource.Operation, parent basket, line *basketLine) error {
			if p.deny == op || parent.ID != line.BasketID {
				return resource.ErrForbidden
			}
			return nil
		})
}

func TestRepeaterRejectsRatingWithoutChildPolicy(t *testing.T) {
	t.Parallel()
	p := &basketPolicy{}
	def, opts := p.definition()
	group := p.lines().Fields(fields.Rating("quantity", "Quality", fields.Editable(), fields.RateOnce()))
	opts.Repeaters = []laravelmodel.Group[basket]{group}
	if _, err := laravelmodel.Compile(def, opts); err == nil || !strings.Contains(err.Error(), "unsupported repeater field") {
		t.Fatalf("unsupported rating accepted: %v", err)
	}
}

func TestRepeaterFormMetadataIsIsolated(t *testing.T) {
	t.Parallel()
	ctx, _, p := basketFixture(t)
	def, opts := p.definition()
	group := p.lines().Labels(map[string]string{"ru": "Строки"}).
		Fields(fields.Integer("quantity", "Quantity", fields.Editable(), fields.Initial(int64(1)),
			fields.Labels(map[string]string{"ru": "Количество"})))
	opts.Repeaters = []laravelmodel.Group[basket]{group}
	c, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	react := asCap[laravelmodel.ReactiveResource](t, c)
	form, err := react.ReactiveForm(ctx, "", resource.Record{})
	if err != nil {
		t.Fatal(err)
	}
	first := form.Repeaters[0]
	first.Labels["ru"] = "rewritten"
	first.Fields[0].Labels["ru"] = "rewritten"
	delete(first.InitialValues, "quantity")
	detail, err := react.DetailGroups(ctx, "1")
	if err != nil {
		t.Fatal(err)
	}
	next := detail.Repeaters[0]
	if next.Labels["ru"] != "Строки" || next.Fields[0].Labels["ru"] != "Количество" || next.InitialValues["quantity"] == nil {
		t.Fatalf("changed registration through public form: %+v", next)
	}
}

func (p *basketPolicy) definition() (resource.Definition[basket], laravelmodel.Options[basket]) {
	return resource.Definition[basket]{
		Key: "baskets", Title: "Baskets", Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{
			fields.Text("name", "Name", fields.Editable(), fields.Required()),
			fields.Integer("total", "Total"),
		},
	}, laravelmodel.Options[basket]{
		Scope:     func(_ context.Context, q *model.Builder[basket]) *model.Builder[basket] { return q },
		Authorize: func(context.Context, resource.Operation, *basket) error { return nil },
		Repeaters: []laravelmodel.Group[basket]{p.lines()},
		Reactive: []laravelmodel.Reaction[basket]{
			laravelmodel.Computed("total", []string{"lines"}, func(_ context.Context, d laravelmodel.Draft[basket]) (int64, error) {
				var total int64
				for _, line := range d.Current.Lines {
					total += line.Quantity
				}
				return total, nil
			}).Persist(),
		},
		AfterWrite: func(context.Context, resource.Operation, basket) error { return p.failHook },
	}
}

func basketFixture(t *testing.T) (context.Context, laravelmodel.Compiled, *basketPolicy) {
	t.Helper()
	ctx := relationDB(t).Context(t.Context())
	for _, sql := range []string{
		`CREATE TABLE baskets(id INTEGER PRIMARY KEY,name TEXT,total INTEGER,revision INTEGER)`,
		`CREATE TABLE basket_lines(id INTEGER PRIMARY KEY,basket_id INTEGER,revision INTEGER,position INTEGER,quantity INTEGER)`,
		`INSERT INTO baskets VALUES(1,'First',5,1),(2,'Second',1,1)`,
		`INSERT INTO basket_lines VALUES(1,1,1,1,2),(2,1,3,2,3),(3,2,1,1,1)`,
	} {
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	p := &basketPolicy{}
	compiled, err := laravelmodel.Compile(p.definition())
	if err != nil {
		t.Fatal(err)
	}
	return ctx, compiled, p
}

func basketItem(id, revision, qty string) resource.RowInput {
	return resource.RowInput{ID: id, Revision: revision, Values: map[string]json.RawMessage{"quantity": json.RawMessage(qty)}}
}

func basketEdit(items ...resource.RowInput) resource.Mutation {
	return resource.Mutation{Revision: "1", Repeaters: map[string][]resource.RowInput{"lines": items}}
}

func TestRepeaterCommitAndPreview(t *testing.T) {
	t.Parallel()
	ctx, c, _ := basketFixture(t)
	react := asCap[laravelmodel.ReactiveResource](t, c)
	x, y := basketItem("1", "1", "2"), basketItem("2", "3", "3")
	input := basketEdit(y, x)
	result, err := react.PreviewForm(ctx, "1", input, nil)
	if err != nil || result.Computed["total"] != "5" || result.Rows["lines"][0].ID != "2" {
		t.Fatalf("preview: %+v, %v", result, err)
	}
	if record, err := c.Update(ctx, "1", basketEdit(x, y)); err != nil || record.Revision != "1" {
		t.Fatalf("no-op: %+v, %v", record, err)
	}
	if record, err := c.Update(ctx, "1", input); err != nil || record.Revision != "2" {
		t.Fatalf("reorder: %+v, %v", record, err)
	}
	rows, err := react.DetailGroups(ctx, "1")
	if err != nil {
		t.Fatal(err)
	}
	lines := rows.Initial.Rows["lines"]
	if len(lines) != 2 || lines[0].ID != "2" || lines[0].Revision != "4" || lines[1].Revision != "2" {
		t.Fatalf("reordered rows: %+v", lines)
	}
	patch := resource.UpdateCommand{Revision: "2", Values: map[string]any{"name": "Renamed"}}
	if _, err = c.UpdateRecord(ctx, "1", patch); err != nil {
		t.Fatal(err)
	}
	var conflict *resource.ConflictError
	_, err = react.PreviewForm(ctx, "1", input, nil)
	if !errors.As(err, &conflict) || len(conflict.Current.Repeaters["lines"]) != 2 {
		t.Fatalf("outdated preview: %v", err)
	}
	updated, err := react.DetailGroups(ctx, "1")
	if err != nil || updated.Initial.Rows["lines"][0].Revision != "4" {
		t.Fatalf("omitted collection: %+v, %v", updated, err)
	}
}

func TestRepeaterRequiresExactMembership(t *testing.T) {
	t.Parallel()
	ctx, c, _ := basketFixture(t)
	item := basketItem("1", "1", "2")
	for _, other := range [][]resource.RowInput{
		{}, {item}, {basketItem("2", "2", "3")}, {basketItem("3", "1", "3")}, {basketItem("", "", "3")},
	} {
		edit := basketEdit(append([]resource.RowInput{item}, other...)...)
		var conflict *resource.ConflictError
		if _, err := c.Update(ctx, "1", edit); !errors.As(err, &conflict) || conflict.Current.Revision != "1" {
			t.Fatalf("invalid membership %+v: %v", edit, err)
		}
	}
	edit := basketEdit(item, basketItem("2", "3", "3"))
	edit.Removed = map[string][]resource.RevisionedID{"lines": {{ID: "1", Revision: "1"}}}
	var conflict *resource.ConflictError
	if _, err := c.Update(ctx, "1", edit); !errors.As(err, &conflict) {
		t.Fatalf("duplicate removal: %v", err)
	}
}

func TestRepeaterTransactionAndRowPolicy(t *testing.T) {
	t.Parallel()
	ctx, c, p := basketFixture(t)
	input := basketEdit(basketItem("1", "1", "7"), basketItem("", "", "2"))
	input.Removed = map[string][]resource.RevisionedID{"lines": {{ID: "2", Revision: "3"}}}
	for _, op := range []resource.Operation{resource.List, resource.Delete, resource.Create, resource.Update} {
		p.deny = op
		if _, err := c.Update(ctx, "1", input); !errors.Is(err, resource.ErrForbidden) {
			t.Fatalf("denied %v: %v", op, err)
		}
	}
	p.deny = resource.List
	if _, err := asCap[laravelmodel.ReactiveResource](t, c).DetailGroups(ctx, "1"); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("partial detail: %v", err)
	}
	p.deny = ""
	p.failHook = errors.New("reject the whole change")
	if _, err := c.Update(ctx, "1", input); !errors.Is(err, p.failHook) {
		t.Fatalf("hook failure: %v", err)
	}
	p.failHook = nil
	if record, err := c.Update(ctx, "1", input); err != nil || record.Revision != "2" || record.Values["total"] != "9" {
		t.Fatalf("retry after rollback: %+v, %v", record, err)
	}
}

func TestRepeaterConstraints(t *testing.T) {
	t.Parallel()
	ctx, c, p := basketFixture(t)
	for _, rows := range [][]resource.RowInput{nil, {{}}, {{}, {}, {}, {}}} {
		input := basketEdit(rows...)
		input.Values = map[string]json.RawMessage{"name": json.RawMessage(`"Empty"`)}
		var invalid *resource.ValidationError
		if _, err := c.Create(ctx, input); !errors.As(err, &invalid) {
			t.Fatalf("invalid row count or missing quantity: %v", err)
		}
		if len(rows) == 1 && invalid.Fields["lines.0.quantity"] == "" {
			t.Fatalf("missing field path: %v", invalid.Fields)
		}
	}
	for _, group := range []laravelmodel.Group[basket]{
		nil, p.lines().MaxItems(0), p.lines().Authorize(nil), p.lines().Reorderable("quantity"), p.lines().Reorderable("basket_id"),
		p.lines().Revision("unknown"), p.lines().Fields(fields.Text("basket_id", "Owner", fields.Editable())),
		p.lines().Reactive(laravelmodel.Computed("position", []string{"parent.total"},
			func(context.Context, laravelmodel.Draft[basketLine]) (int64, error) { return 1, nil },
		)).Fields(fields.Integer("position", "Position")).Reorderable(""),
	} {
		def, opts := p.definition()
		opts.Repeaters = []laravelmodel.Group[basket]{group}
		if _, err := laravelmodel.Compile(def, opts); err == nil {
			t.Fatalf("accepted invalid group: %+v", group)
		}
	}
}
