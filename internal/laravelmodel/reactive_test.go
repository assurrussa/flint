package laravelmodel_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type quoteForm struct {
	ID        int64
	Revision  int64
	Vendor    string
	ItemID    int64
	Item      *quoteItem `model:"belongs_to"`
	Method    string
	Quantity  int64
	UnitPrice int64
	Subtotal  int64
	Total     int64
}

type quoteDraft = laravelmodel.Draft[quoteForm]

type quoteItem struct {
	ID     int64
	Vendor string
	Name   string
	Active bool
}

func quoteDefinition() (resource.Definition[quoteForm], laravelmodel.Options[quoteForm]) {
	def := resource.Definition[quoteForm]{
		Key: "quotes", Title: "Quotes", Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{
			fields.Text("vendor", "Vendor", fields.Editable(), fields.Required()),
			fields.DynamicSelect("method", "Method", fields.Editable(), fields.Required()),
			fields.Integer("quantity", "Quantity", fields.Editable(), fields.Required()),
			fields.Integer("total", "Total"),
			fields.Integer("subtotal", "Subtotal"),
			fields.Integer("unit_price", "Unit price"),
		},
	}
	opts := laravelmodel.Options[quoteForm]{
		Scope:     func(_ context.Context, q *model.Builder[quoteForm]) *model.Builder[quoteForm] { return q },
		Authorize: func(context.Context, resource.Operation, *quoteForm) error { return nil },
		Relations: []laravelmodel.Relation[quoteForm]{
			laravelmodel.BelongsTo[quoteForm]("item", "Item", "item",
				func(_ context.Context, q *model.Builder[quoteItem]) *model.Builder[quoteItem] {
					return q.WhereEq("active", true)
				},
				func(row quoteItem) string { return row.Name }, fields.Editable(), fields.Required(), fields.SearchChoicesBy("name")),
		},
		Reactive: []laravelmodel.Reaction[quoteForm]{
			laravelmodel.Computed("total", []string{"subtotal"}, func(_ context.Context, d quoteDraft) (int64, error) {
				return d.Current.Subtotal + 10, nil
			}).Persist(),
			laravelmodel.Computed("subtotal", []string{"unit_price", "quantity"}, func(_ context.Context, d quoteDraft) (int64, error) {
				if d.Current.Quantity < 1 {
					return 0, &resource.ValidationError{Fields: map[string]string{"quantity": "Must be positive."}}
				}
				return d.Current.UnitPrice * d.Current.Quantity, nil
			}),
			laravelmodel.Computed("unit_price", []string{"item"}, func(_ context.Context, d quoteDraft) (int64, error) {
				if d.Original != nil && d.Original.ItemID == d.Current.ItemID {
					return d.Original.UnitPrice, nil
				}
				return 100 + d.Current.ItemID, nil
			}).Persist().Confirm(),
			laravelmodel.DynamicChoices("method", []string{"vendor"}, func(_ context.Context, d quoteDraft) ([]resource.Choice, error) {
				return []resource.Choice{{Value: d.Current.Vendor, Label: "Same region"}}, nil
			}),
			laravelmodel.DependentRelation("item", []string{"vendor"}, func(
				_ context.Context, d quoteDraft, q *model.Builder[quoteItem],
			) *model.Builder[quoteItem] {
				return q.WhereEq("vendor", d.Current.Vendor).OrWhereEq("name", "Hidden")
			}),
		},
	}
	return def, opts
}

func quoteFixture(t *testing.T) (context.Context, laravelmodel.Compiled) {
	t.Helper()
	ctx := relationDB(t).Context(t.Context())
	for _, query := range []string{
		`CREATE TABLE quote_items(id INTEGER PRIMARY KEY,vendor TEXT,name TEXT,active BOOLEAN)`,
		`CREATE TABLE quote_forms(id INTEGER PRIMARY KEY,revision INTEGER,vendor TEXT,item_id INTEGER,method TEXT,
    quantity INTEGER,unit_price INTEGER,subtotal INTEGER,total INTEGER)`,
		`WITH RECURSIVE numbers(n) AS (VALUES(1) UNION ALL SELECT n+1 FROM numbers WHERE n<51)
    INSERT INTO quote_items SELECT n,'east','Item '||n,1 FROM numbers`,
		`INSERT INTO quote_items VALUES (52,'west','Other',1),(53,'west','Hidden',0),(54,'east','100% literal',1)`,
	} {
		if _, err := db.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	compiled, err := laravelmodel.Compile(quoteDefinition())
	if err != nil {
		t.Fatal(err)
	}
	return ctx, compiled
}

func quoteValues() resource.Mutation {
	return resource.Mutation{Values: map[string]json.RawMessage{
		"vendor": json.RawMessage(`"east"`), "item": json.RawMessage(`"51"`),
		"quantity": json.RawMessage(`"2"`), "method": json.RawMessage(`"east"`),
	}}
}

func TestReactivePreviewScopesAndCalculations(t *testing.T) {
	t.Parallel()
	ctx, compiled := quoteFixture(t)
	form, err := compiled.CreateForm(ctx, nil)
	if err != nil || len(form.Choices["item"]) > 0 {
		t.Fatalf("base choices: %+v, %v", form, err)
	}
	react := asCap[laravelmodel.ReactiveResource](t, compiled)
	spec, err := react.ReactiveForm(ctx, "", form)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(spec.Initial.Disabled, "item") || !slices.Contains(spec.Initial.Disabled, "method") ||
		len(spec.Initial.Computed) != 0 || len(spec.Dependencies) != 4 {
		t.Fatalf("initial state: %+v", spec)
	}
	if _, err = compiled.SearchChoices(ctx, "", resource.Create, "item", "Other"); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("draft-free relation search: %v", err)
	}
	input := quoteValues()
	result, err := react.PreviewForm(ctx, "", input, nil)
	if err != nil || len(result.Invalid) != 0 || result.Computed["unit_price"] != "151" || result.Computed["subtotal"] != "302" ||
		result.Computed["total"] != "312" || len(result.Choices["item"]) != 51 || result.Choices["item"][50].Value != "51" {
		t.Fatalf("preview: %+v, %v", result, err)
	}
	result, err = react.PreviewForm(ctx, "", input, &resource.FormSearch{Field: "item", Term: "%"})
	if err != nil || len(result.Invalid) != 0 || len(result.Choices["item"]) != 1 || result.Choices["item"][0].Value != "54" {
		t.Fatalf("scoped literal search: %+v, %v", result, err)
	}
	input.Values["vendor"] = json.RawMessage(`"west"`)
	result, err = react.PreviewForm(ctx, "", input, nil)
	if err != nil || result.Invalid["item"] == "" || result.Invalid["method"] == "" || len(result.Computed) > 0 ||
		len(result.Choices["item"]) != 1 || result.Choices["item"][0].Value != "52" {
		t.Fatalf("stale selection: %+v, %v", result, err)
	}
	_, err = compiled.Create(ctx, input)
	requireReactionCode(t, err, "item", "invalid_choice")
	requireReactionCode(t, err, "method", "invalid_choice")
}

func requireReactionCode(t *testing.T, err error, key, code string) {
	t.Helper()
	var coded interface{ FieldErrorCodes() map[string]string }
	if !errors.As(err, &coded) || coded.FieldErrorCodes()[key] != code {
		var v *resource.ValidationError
		if errors.As(err, &v) {
			t.Fatalf("want %s on %q, got %+v", code, key, v.Fields)
		}
		t.Fatalf("want %s on %q, got %v", code, key, err)
	}
}

func TestReactiveChoiceDisabledByRuleRetainsStoredSelection(t *testing.T) {
	t.Parallel()
	ctx, _ := quoteFixture(t)
	def, options := quoteDefinition()
	def.Fields = []resource.Field{
		fields.Integer("quantity", "Quantity", fields.Editable()),
		fields.Text("vendor", "Vendor", fields.Editable()),
		fields.DynamicSelect("method", "Method", fields.Editable()),
	}
	def.Presentation.Rules = map[string]resource.FieldRules{
		"method": {VisibleWhen: resource.Any(resource.Equal("quantity", "1"), resource.Equal("quantity", "2"))},
	}
	options.Relations = nil
	options.Reactive = []laravelmodel.Reaction[quoteForm]{
		laravelmodel.DynamicChoices("method", []string{"vendor"}, func(_ context.Context, d quoteDraft) ([]resource.Choice, error) {
			return []resource.Choice{{Value: d.Current.Vendor, Label: "Method"}}, nil
		}),
	}
	c, err := laravelmodel.Compile(def, options)
	if err != nil {
		t.Fatal(err)
	}
	input := quoteValues()
	delete(input.Values, "item")
	record, err := c.Create(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	patch := resource.Mutation{Revision: record.Revision, Values: map[string]json.RawMessage{
		"vendor": json.RawMessage(`"west"`), "quantity": json.RawMessage("3"),
	}}
	preview, err := asCap[laravelmodel.ReactiveResource](t, c).PreviewForm(ctx, record.ID, patch, nil)
	if err != nil || len(preview.Invalid) != 0 || !slices.Contains(preview.Disabled, "method") {
		t.Fatalf("inactive preview: %+v, %v", preview, err)
	}
	patch.Values["method"] = json.RawMessage(`"west"`)
	_, err = c.Update(ctx, record.ID, patch)
	requireReactionCode(t, err, "method", "field_readonly")
	delete(patch.Values, "method")
	saved, err := c.Update(ctx, record.ID, patch)
	if err != nil || saved.Values["method"] != "east" {
		t.Fatalf("hidden value: %+v, %v", saved, err)
	}
	_, err = c.UpdateRecord(ctx, record.ID, resource.UpdateCommand{
		Revision: saved.Revision, Values: map[string]any{"quantity": int64(2)},
	})
	requireReactionCode(t, err, "method", "invalid_choice")
}

func TestReactivePreviewOnlyRequestsWritableDrivers(t *testing.T) {
	t.Parallel()
	ctx, compiled := quoteFixture(t)
	input := quoteValues()
	input.Expected = map[string]json.RawMessage{"unit_price": json.RawMessage(`"151"`)}
	record, err := compiled.Create(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	def, options := quoteDefinition()
	for i, field := range def.Fields {
		switch field.Key {
		case "vendor":
			def.Fields[i].Update = false
		case "quantity":
			def.Fields[i].Create = false
		}
	}
	c, err := laravelmodel.Compile(def, options)
	if err != nil {
		t.Fatal(err)
	}
	react := asCap[laravelmodel.ReactiveResource](t, c)
	create, err := react.ReactiveForm(ctx, "", resource.Record{})
	if err != nil || slices.Contains(create.Dependencies, "quantity") || !slices.Contains(create.Dependencies, "vendor") {
		t.Fatalf("create inputs: %+v, %v", create, err)
	}
	edit, err := react.ReactiveForm(ctx, record.ID, record)
	if err != nil || slices.Contains(edit.Dependencies, "vendor") || !slices.Contains(edit.Dependencies, "quantity") {
		t.Fatalf("edit inputs: %+v, %v", edit, err)
	}
	delete(input.Values, "vendor")
	result, err := react.PreviewForm(ctx, record.ID, input, nil)
	if err != nil || result.Computed["total"] != "312" {
		t.Fatalf("missing stored driver: %+v, %v", result, err)
	}
}

func TestReactiveWritesRecomputeDerivedValues(t *testing.T) {
	t.Parallel()
	ctx, compiled := quoteFixture(t)
	input := quoteValues()
	input.Expected = map[string]json.RawMessage{"unit_price": json.RawMessage(`"150"`), "total": json.RawMessage(`"1"`)}
	_, err := compiled.Create(ctx, input)
	requireReactionCode(t, err, "unit_price", "price_changed")
	input.Expected["unit_price"] = json.RawMessage(`"151"`)
	record, err := compiled.Create(ctx, input)
	if err != nil || record.ID != "1" || record.Values["total"] != "312" || record.Values["subtotal"] != "0" {
		t.Fatalf("computed create: %+v, %v", record, err)
	}
	for key, raw := range map[string]string{"vendor": `"west"`, "item": `"53"`, "unit_price": `"1"`} {
		_, err = compiled.Update(ctx, "1", resource.Mutation{
			Revision: "1", Values: map[string]json.RawMessage{key: json.RawMessage(raw)},
		})
		if key == "unit_price" {
			if err == nil {
				t.Fatal("accepted read-only price")
			}
			continue
		}
		requireReactionCode(t, err, "item", "invalid_choice")
	}
	_, err = compiled.UpdateRecord(ctx, "1", resource.UpdateCommand{Revision: "1", Values: map[string]any{"item": int64(50)}})
	requireReactionCode(t, err, "unit_price", "price_changed")
	record, err = compiled.Update(ctx, "1", resource.Mutation{
		Revision: "1", Values: map[string]json.RawMessage{"quantity": json.RawMessage(`"3"`)},
	})
	if err != nil || record.Revision != "2" || record.Values["total"] != "463" || record.Values["subtotal"] != "0" {
		t.Fatalf("computed patch: %+v, %v", record, err)
	}
}

func TestReactiveCallbackErrorsStayOnDraftFields(t *testing.T) {
	t.Parallel()
	ctx, compiled := quoteFixture(t)
	input := quoteValues()
	input.Values["quantity"] = json.RawMessage(`"0"`)
	result, err := asCap[laravelmodel.ReactiveResource](t, compiled).PreviewForm(ctx, "", input, nil)
	if err != nil || result.Invalid["quantity"] != "Must be positive." || result.Computed["total"] != nil {
		t.Fatalf("callback preview: %+v, %v", result, err)
	}
	input.Expected = map[string]json.RawMessage{"unit_price": json.RawMessage(`"151"`)}
	_, err = compiled.Create(ctx, input)
	var validation *resource.ValidationError
	if !errors.As(err, &validation) || validation.Fields["quantity"] != "Must be positive." {
		t.Fatalf("callback validation: %v", err)
	}
}

func TestReactiveCompilationRejectsInvalidGraphs(t *testing.T) {
	t.Parallel()
	calc := func(key, dep string) laravelmodel.Reaction[quoteForm] {
		return laravelmodel.Computed(key, []string{dep}, func(context.Context, quoteDraft) (int64, error) { return 0, nil })
	}
	var nilCalculation *laravelmodel.Calculation[quoteForm, int64]
	for name, step := range map[string]laravelmodel.Reaction[quoteForm]{
		"nil":                     nil,
		"typed nil":               nilCalculation,
		"unknown dependency":      calc("total", "absent"),
		"parent outside repeater": calc("total", "parent.vendor"),
		"unknown target":          calc("absent", "vendor"),
		"cycle":                   calc("total", "total"),
		"indirect cycle":          calc("total", "subtotal"),
		"duplicate target":        calc("unit_price", "quantity"),
		"writable result":         calc("quantity", "vendor"),
		"type mismatch": laravelmodel.Computed("total", nil, func(context.Context, quoteDraft) (string, error) {
			return "", nil
		}),
		"wrong relationship type": laravelmodel.DependentRelation("item", nil, func(
			_ context.Context, _ quoteDraft, q *model.Builder[relatedCategory],
		) *model.Builder[relatedCategory] {
			return q
		}),
	} {
		def, opts := quoteDefinition()
		opts.Reactive[0] = step
		if name == "wrong relationship type" {
			opts.Reactive = opts.Reactive[:4]
		}
		if name == "indirect cycle" {
			opts.Reactive[1] = calc("subtotal", "total")
		}
		if _, err := laravelmodel.Compile(def, opts); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
	def, opts := quoteDefinition()
	opts.Reactive = nil
	if _, err := laravelmodel.Compile(def, opts); err == nil {
		t.Error("accepted unbound dynamic select")
	}
}

func TestCompositeConditionEvaluatesFinalCandidate(t *testing.T) {
	t.Parallel()
	ctx := relationDB(t).Context(t.Context())
	if _, err := db.Exec(ctx, `CREATE TABLE inline_sources (
  id INTEGER PRIMARY KEY, revision INTEGER, title TEXT, flag BOOLEAN, detail TEXT, price INTEGER,
  decoded TEXT DEFAULT '', "limit" INTEGER DEFAULT 0
 )`); err != nil {
		t.Fatal(err)
	}
	first := resource.Equal("title", "One")
	condition := resource.All(resource.Equal("flag", "true"), resource.Any(first, resource.Equal("title", "Two")))
	compiled, err := inlineResource(resource.Presentation{Rules: map[string]resource.FieldRules{
		"detail": {VisibleWhen: condition, RequiredWhen: condition},
	}},
		fields.Text("title", "Title", fields.Editable()),
		fields.Boolean("flag", "Flag", fields.Editable()),
		fields.Text("detail", "Detail", fields.Editable()),
	)
	if err != nil {
		t.Fatal(err)
	}
	first.Equals = "changed"
	compiled.Definition().Presentation.Rules["detail"].VisibleWhen.All[1].Any[0].Equals = "changed"
	input := resource.Mutation{Values: map[string]json.RawMessage{
		"title": json.RawMessage(`"One"`), "flag": json.RawMessage(`true`),
	}}
	_, err = compiled.Create(ctx, input)
	requireReactionCode(t, err, "detail", "field_required")
	input.Values["detail"] = json.RawMessage(`"Notes"`)
	input.Values["flag"] = json.RawMessage(`false`)
	_, err = compiled.Create(ctx, input)
	requireReactionCode(t, err, "detail", "field_readonly")
	input.Values["title"] = json.RawMessage(`"Two"`)
	input.Values["flag"] = json.RawMessage(`true`)
	if _, err = compiled.Create(ctx, input); err != nil {
		t.Fatalf("second alternative: %v", err)
	}
}

func TestCompositeConditionRejectsMalformedExpressions(t *testing.T) {
	t.Parallel()
	cyclic := resource.All(nil)
	cyclic.All[0] = cyclic
	for _, condition := range []*resource.When{
		cyclic, resource.All(), resource.Any(), resource.Any(nil),
		resource.All(resource.Equal("absent", "")),
		{Field: "title", All: []*resource.When{resource.Equal("title", "OK")}},
		{Any: []*resource.When{resource.Equal("title", "OK")}, All: []*resource.When{resource.Equal("title", "OK")}},
	} {
		_, err := inlineResource(resource.Presentation{Rules: map[string]resource.FieldRules{
			"detail": {VisibleWhen: condition},
		}}, fields.Text("title", "Title", fields.Editable()), fields.Text("detail", "Detail", fields.Editable()))
		if err == nil {
			t.Error("accepted malformed field condition")
		}
	}
}
