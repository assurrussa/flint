package laravelmodel_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/validation"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type rc4Address struct {
	City string `json:"city"`
}

type rc4Parent struct {
	ID         int64
	Title      string     `json:"title"`
	Note       string     `json:"note"`
	Address    rc4Address `db:",embed" json:"address"`
	Locked     bool       `json:"locked"`
	Revision   int64
	Items      []rc4Item `model:"has_many,foreign_key=parent_id"`
	ItemsCount int64     `model:"count"`
	ItemsSum   float64   `model:"sum=items.amount"`
	ItemsAvg   float64   `model:"avg=items.amount"`
	ItemsMin   float64   `model:"min=items.amount"`
	ItemsMax   float64   `model:"max=items.amount"`
	HasItems   bool      `model:"exists=items"`
}

func (*rc4Parent) TableName() string { return "rc4_parents" }

func (p *rc4Parent) Deleting(_ context.Context) error {
	if p.Locked {
		return &resource.ValidationError{Fields: map[string]string{"_form": "Locked by model hook."}}
	}
	return nil
}

type rc4Item struct {
	ID       int64
	ParentID int64
	Amount   int64
}

func (*rc4Item) TableName() string { return "rc4_items" }

func TestRC4LifecycleEmbedPatchDeleteAndAggregates(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	t.Parallel()

	dsn := "sqlite:" + filepath.Join(t.TempDir(), "rc4.sqlite")
	app := laraveltest.New(t, laravel.Options{
		Drivers: []db.Driver{sqlite.Driver},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": dsn}))
	ctx := app.Context()

	if err := schema.Create(ctx, "rc4_parents", func(table *schema.Blueprint) {
		table.ID()
		table.String("title")
		table.String("note")
		table.String("address_city")
		table.Boolean("locked")
		table.BigInteger("revision")
	}); err != nil {
		t.Fatal(err)
	}
	if err := schema.Create(ctx, "rc4_items", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("parent_id")
		table.BigInteger("amount")
	}); err != nil {
		t.Fatal(err)
	}

	parent := rc4Parent{Title: "Alpha", Note: "initial", Address: rc4Address{City: "Paris"}, Revision: 1}
	if err := model.Create(ctx, &parent); err != nil {
		t.Fatal(err)
	}
	locked := rc4Parent{Title: "Locked", Note: "stay", Address: rc4Address{City: "Rome"}, Locked: true, Revision: 1}
	if err := model.Create(ctx, &locked); err != nil {
		t.Fatal(err)
	}
	for _, amt := range []int64{10, 30} {
		item := rc4Item{ParentID: parent.ID, Amount: amt}
		if err := model.Create(ctx, &item); err != nil {
			t.Fatal(err)
		}
	}

	var lastPatch bool
	var lastChanged map[string]bool
	allowAggregates := true
	res, err := laravelmodel.Compile(resource.Definition[rc4Parent]{
		Key: "parents", Title: "Parents", Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{
			fields.Text("title", "Title", fields.Editable(), fields.Required()),
			fields.Text("note", "Note", fields.Editable()),
			fields.Text("address_city", "City", fields.Editable()),
			fields.Integer("items_count", "Items count"),
			fields.Float("items_sum", "Items sum"),
			fields.Float("items_avg", "Items avg"),
			fields.Float("items_min", "Items min"),
			fields.Float("items_max", "Items max"),
			fields.Boolean("has_items", "Has items"),
		},
	}, laravelmodel.Options[rc4Parent]{
		Scope:     func(_ context.Context, q *model.Builder[rc4Parent]) *model.Builder[rc4Parent] { return q },
		Authorize: func(context.Context, resource.Operation, *rc4Parent) error { return nil },
		AuthorizeFields: func(context.Context) (resource.FieldPolicy, error) {
			policy := resource.AllFields()
			if !allowAggregates {
				policy = policy.Hide("items_count", "items_sum", "items_avg", "items_min", "items_max", "has_items")
			}
			return policy, nil
		},
		ValidateUpdateWith: func(_ context.Context, check laravelmodel.UpdateCheck[rc4Parent]) (validation.Errors, error) {
			lastPatch = check.IsPatch
			lastChanged = check.Changed
			var errs validation.Errors
			if check.Candidate.Address.City == "bad-dotted" {
				errs.Add("address.city", "Invalid dotted city.")
			}
			if check.Candidate.Address.City == "bad-leaf" {
				errs.Add("city", "Invalid leaf city.")
			}
			return errs, nil
		},
		ValidateDelete: func(_ context.Context, op resource.Operation, row rc4Parent) error {
			if op == resource.Delete && row.Title == "Alpha" {
				return &resource.ValidationError{Fields: map[string]string{"_form": "Blocked by ValidateDelete."}}
			}
			return nil
		},
	})
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}

	verifyRC4Aggregates(t, ctx, res, &allowAggregates)
	verifyRC4UpdatesAndDeletes(t, ctx, res, &lastPatch, &lastChanged)
}

func verifyRC4Aggregates(t *testing.T, ctx context.Context, res laravelmodel.Compiled, allowAggregates *bool) {
	t.Helper()
	// FieldMap marks aggregate bindings as virtual/related so doctor passes.
	fm := laravelmodel.InspectFields(ctx, res, false)
	for _, key := range []string{"items_count", "items_sum", "items_avg", "items_min", "items_max", "has_items"} {
		found := false
		for _, f := range fm.Fields {
			if f.Key == key {
				found = true
				if f.Source != "related" || f.Status != "virtual" {
					t.Errorf("field %s map = (source=%q, status=%q), want (related, virtual)", key, f.Source, f.Status)
				}
			}
		}
		if !found {
			t.Errorf("missing aggregate field %s in FieldMap", key)
		}
	}

	// Aggregates load on list and detail.
	page, err := res.List(ctx, resource.Query{Page: 1})
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	row := page.Records[0]
	hasItems, ok := row.Values["has_items"].(bool)
	if row.Values["items_count"] != "2" || row.Values["items_sum"] != float64(40) ||
		row.Values["items_avg"] != float64(20) || row.Values["items_min"] != float64(10) ||
		row.Values["items_max"] != float64(30) || !ok || !hasItems {
		t.Fatalf("unexpected aggregate values: %+v", row.Values)
	}

	// FieldPolicy hides aggregates cleanly.
	*allowAggregates = false
	hiddenPage, err := res.List(ctx, resource.Query{Page: 1})
	if err != nil {
		t.Fatalf("List with hidden aggregates failed: %v", err)
	}
	if _, exists := hiddenPage.Records[0].Values["items_count"]; exists {
		t.Fatalf("expected items_count hidden by FieldPolicy, got %+v", hiddenPage.Records[0].Values)
	}
	*allowAggregates = true
}

func verifyRC4UpdatesAndDeletes(
	t *testing.T, ctx context.Context, res laravelmodel.Compiled, lastPatch *bool, lastChanged *map[string]bool,
) {
	t.Helper()
	// ValidateUpdateWith receives IsPatch=true on partial update and maps dotted/leaf embed paths.
	_, err := res.Update(ctx, "1", resource.Mutation{
		Revision: "1",
		Values:   map[string]json.RawMessage{"address_city": json.RawMessage(`"bad-dotted"`)},
	})
	var ve *resource.ValidationError
	if !errors.As(err, &ve) || ve.Fields["address_city"] != "Invalid dotted city." {
		t.Fatalf("dotted embed validation error = %v (%+v), want address_city error", err, ve)
	}
	if !*lastPatch || !(*lastChanged)["address_city"] {
		t.Fatalf("expected IsPatch=true and Changed[address_city]=true, got isPatch=%v changed=%+v", *lastPatch, *lastChanged)
	}
	_, err = res.Update(ctx, "1", resource.Mutation{
		Revision: "1",
		Values:   map[string]json.RawMessage{"address_city": json.RawMessage(`"bad-leaf"`)},
	})
	if !errors.As(err, &ve) || ve.Fields["address_city"] != "Invalid leaf city." {
		t.Fatalf("leaf embed validation error = %v (%+v), want address_city error", err, ve)
	}
	// Full update sets IsPatch=false.
	_, err = res.Update(ctx, "1", resource.Mutation{
		Revision: "1",
		Values: map[string]json.RawMessage{
			"title":        json.RawMessage(`"Alpha2"`),
			"note":         json.RawMessage(`"updated"`),
			"address_city": json.RawMessage(`"Lyon"`),
		},
	})
	if err != nil {
		t.Fatalf("full update failed: %v", err)
	}
	if *lastPatch {
		t.Fatal("expected IsPatch=false on full update")
	}

	// ValidateDelete returns 422 ValidationError and rolls back.
	_, err = res.Update(ctx, "1", resource.Mutation{
		Revision: "2",
		Values:   map[string]json.RawMessage{"title": json.RawMessage(`"Alpha"`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	err = res.Delete(ctx, "1", "3")
	if !errors.As(err, &ve) || ve.Fields["_form"] != "Blocked by ValidateDelete." {
		t.Fatalf("ValidateDelete error = %v (%+v), want _form error", err, ve)
	}
	// Eloquent Deleting(ctx) hook returns 422 ValidationError and rolls back.
	err = res.Delete(ctx, "2", "1")
	if !errors.As(err, &ve) || ve.Fields["_form"] != "Locked by model hook." {
		t.Fatalf("Deleting hook error = %v (%+v), want _form error", err, ve)
	}
}

func TestReactiveValidateUpdateWithPreservesOriginal(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	t.Parallel()

	dsn := "sqlite:" + filepath.Join(t.TempDir(), "rc4-reactive.sqlite")
	app := laraveltest.New(t, laravel.Options{
		Drivers: []db.Driver{sqlite.Driver},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": dsn}))
	ctx := app.Context()

	if err := schema.Create(ctx, "rc4_parents", func(table *schema.Blueprint) {
		table.ID()
		table.String("title")
		table.String("note")
		table.String("address_city")
		table.Boolean("locked")
		table.BigInteger("revision")
	}); err != nil {
		t.Fatal(err)
	}
	parent := rc4Parent{Title: "Before", Note: "initial", Address: rc4Address{City: "Paris"}, Revision: 1}
	if err := model.Create(ctx, &parent); err != nil {
		t.Fatal(err)
	}

	var gotOriginal, gotCandidate string
	var gotNote string
	res, err := laravelmodel.Compile(resource.Definition[rc4Parent]{
		Key: "parents", Title: "Parents", Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{
			fields.Text("title", "Title", fields.Editable(), fields.Required()),
			fields.Text("note", "Note"),
		},
	}, laravelmodel.Options[rc4Parent]{
		Scope:     func(_ context.Context, q *model.Builder[rc4Parent]) *model.Builder[rc4Parent] { return q },
		Authorize: func(context.Context, resource.Operation, *rc4Parent) error { return nil },
		Reactive: []laravelmodel.Reaction[rc4Parent]{
			laravelmodel.Computed("note", []string{"title"}, func(_ context.Context, d laravelmodel.Draft[rc4Parent]) (string, error) {
				return "computed:" + d.Current.Title, nil
			}).Persist(),
		},
		ValidateUpdateWith: func(_ context.Context, check laravelmodel.UpdateCheck[rc4Parent]) (validation.Errors, error) {
			gotOriginal = check.Original.Title
			gotCandidate = check.Candidate.Title
			gotNote = check.Candidate.Note
			return nil, nil
		},
	})
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	if _, err := res.Update(ctx, "1", resource.Mutation{
		Revision: "1",
		Values:   map[string]json.RawMessage{"title": json.RawMessage(`"After"`)},
	}); err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	if gotOriginal != "Before" || gotCandidate != "After" || gotNote != "computed:After" {
		t.Fatalf("unexpected UpdateCheck values: original=%q candidate=%q note=%q", gotOriginal, gotCandidate, gotNote)
	}
}
