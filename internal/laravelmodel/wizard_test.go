package laravelmodel_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/validation"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type wizardStore struct {
	data     map[string]laravelmodel.WizardDraft
	conflict bool
}

func (w *wizardStore) Load(_ context.Context, key string) (laravelmodel.WizardDraft, error) {
	return w.data[key], nil
}

func (w *wizardStore) CompareAndSwap(ctx context.Context, key, expected string, next laravelmodel.WizardDraft) (bool, error) {
	if !db.InTransaction(ctx) {
		return false, errors.New("draft writes must use the model transaction")
	}
	if w.conflict || w.data[key].Revision != expected {
		return false, nil
	}
	w.data[key] = next
	return true, nil
}

func wizardDefinition() (resource.Definition[sectionOrder], laravelmodel.Options[sectionOrder]) {
	def, opts := sectionDefinition(), sectionOptions()
	def.Presentation.EditLayout = nil
	def.Presentation.CreateLayout = &resource.FormLayout{Tabs: []resource.FormTab{
		{Key: "options", Title: "Options", Fields: []string{"delivery"}},
		{Key: "destination", Title: "Destination", Sections: []resource.FormSection{{Title: "Address", Fields: []string{"shipping"}}}},
		{Key: "invoice", Title: "Invoice", Fields: []string{"billing", "notes"}},
	}}
	when := resource.Equal("delivery", "true")
	def.Presentation.Rules["shipping"] = resource.FieldRules{VisibleWhen: when, RequiredWhen: when}
	def.Fields[1].Required = true
	opts.Wizard = &laravelmodel.Wizard[sectionOrder]{}
	return def, opts
}

func TestWizardConfiguration(t *testing.T) {
	for _, name := range []string{
		"later dependency", "skip required", "unknown", "duplicate", "unassigned", "private", "editor", "missing scope",
	} {
		t.Run(name, func(t *testing.T) {
			def, opts := wizardDefinition()
			tabs := def.Presentation.CreateLayout.Tabs
			d := &laravelmodel.WizardDrafts{
				Fields: []string{"notes"}, Version: "orders-v1", Store: &wizardStore{},
				Scope: func(context.Context) (string, error) { return "one", nil },
			}
			opts.Wizard.Drafts = d
			switch name {
			case "later dependency":
				tabs[0], tabs[1] = tabs[1], tabs[0]
			case "skip required":
				opts.Wizard.Optional = []string{"destination"}
			case "unknown":
				opts.Wizard.Optional = []string{"missing"}
			case "duplicate":
				d.Fields = append(d.Fields, "notes")
			case "unassigned":
				tabs[2].Fields = []string{"billing"}
			case "private":
				def.Fields[3].Read = false
			case "editor":
				def.Fields[3].Component = "private.editor"
			case "missing scope":
				d.Scope = nil
			}
			if _, err := laravelmodel.Compile(def, opts); err == nil {
				t.Fatal("unsafe wizard configuration compiled")
			}
		})
	}
}

func TestWizardDraftDependencies(t *testing.T) {
	when := resource.Equal("delivery", "true")
	for name, rule := range map[string]resource.FieldRules{
		"visibility": {VisibleWhen: when},
		"editing":    {EditableWhen: &resource.When{All: []*resource.When{when}}},
	} {
		t.Run(name, func(t *testing.T) {
			def, opts := wizardDefinition()
			def.Presentation.Rules["shipping"] = rule
			opts.Wizard.Drafts = &laravelmodel.WizardDrafts{
				Fields: []string{"shipping"}, Version: "orders-v1", Store: &wizardStore{},
				Scope: func(context.Context) (string, error) { return "one", nil },
			}
			if _, err := laravelmodel.Compile(def, opts); err == nil ||
				!strings.Contains(err.Error(), "shipping") || !strings.Contains(err.Error(), "delivery") {
				t.Fatalf("draft must include the controlling field: %v", err)
			}
			opts.Wizard.Drafts.Fields = append(opts.Wizard.Drafts.Fields, "delivery")
			if _, err := laravelmodel.Compile(def, opts); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func wizardContext(t *testing.T) context.Context {
	t.Helper()
	app := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}},
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}))
	ctx := panel.WithPrincipal(app.Context(), panel.Principal{Namespace: "staff", Subject: "1"})
	sectionData(t, ctx)
	return ctx
}

func TestWizardSearchSelection(t *testing.T) {
	t.Parallel()
	ctx := relationDB(t).Context(wizardContext(t))
	for i := 1; i <= 51; i++ {
		row := relatedCategory{Name: "Other", Available: true}
		if i == 51 {
			row.Name = "Outside first page"
		}
		if err := model.Create(ctx, &row); err != nil {
			t.Fatal(err)
		}
	}
	scope := func(_ context.Context, q *model.Builder[relatedCategory]) *model.Builder[relatedCategory] {
		return q.WhereEq("available", true)
	}
	def, opts := relatedResource(scope)
	opts.Relations[0] = laravelmodel.BelongsTo[relatedProduct]("category", "Category", "category", scope,
		func(c relatedCategory) string { return c.Name }, fields.Editable(), fields.SearchChoicesBy("name"))
	def.Presentation.CreateLayout = &resource.FormLayout{Tabs: []resource.FormTab{
		{Key: "pick", Title: "Pick", Fields: []string{"category"}},
	}}
	opts.Wizard = &laravelmodel.Wizard[relatedProduct]{Drafts: &laravelmodel.WizardDrafts{
		Fields: []string{"category"}, Version: "v1", Store: &wizardStore{data: map[string]laravelmodel.WizardDraft{}},
		Scope: func(context.Context) (string, error) { return "one", nil },
	}}
	c, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	form, err := c.Form(ctx, "", resource.Create)
	if err != nil || len(form.Choices["category"]) != 50 {
		t.Fatalf("create choices %v: %v", form.Choices, err)
	}
	matches, err := c.SearchChoices(ctx, "", resource.Create, "category", "Outside")
	if err != nil || len(matches) != 1 || matches[0].Value != "51" {
		t.Fatalf("search %v: %v", matches, err)
	}
	w := asCap[laravelmodel.WizardForm](t, c)
	initial, err := w.LoadDraft(ctx)
	if err != nil {
		t.Fatal(err)
	}
	in := laravelmodel.WizardInput{
		Step: "pick", Revision: initial.Revision,
		Values: map[string]json.RawMessage{"category": rawJSON(t, matches[0].Value)},
	}
	choices, err := w.CheckStep(ctx, in)
	if err != nil || len(choices["category"]) != 51 || choices["category"][50].Label != matches[0].Label {
		t.Fatalf("checked selection missing outside first page: %v, %v", choices, err)
	}
	if _, err := w.SaveDraft(ctx, in); err != nil {
		t.Fatal(err)
	}
	state, err := w.LoadDraft(ctx)
	if err != nil || len(state.Choices["category"]) != 51 || state.Choices["category"][50].Label != matches[0].Label {
		t.Fatalf("restored selection missing outside first page: %+v, %v", state, err)
	}
	if _, err := db.Table("related_categories").WhereEq("id", 51).Update(ctx, db.Values{"available": false}); err != nil {
		t.Fatal(err)
	}
	choices, err = w.CheckStep(ctx, in)
	wantWizardProblem(t, err, "category")
	if len(choices) != 0 {
		t.Fatal("revoked selection returned by step check")
	}
	state, err = w.LoadDraft(ctx)
	if err != nil || len(state.Values) != 0 || len(state.Choices) != 0 ||
		len(state.Unavailable) != 1 || state.Unavailable[0] != "category" {
		t.Fatalf("restored revoked category: %+v, %v", state, err)
	}
}

func TestWizardServerPrefix(t *testing.T) {
	t.Parallel()
	ctx := wizardContext(t)
	def, opts := wizardDefinition()
	granted, stepCalls, finalCalls := true, 0, 0
	opts.Authorize = func(context.Context, resource.Operation, *sectionOrder) error {
		if !granted {
			return resource.ErrForbidden
		}
		return nil
	}
	opts.Wizard.ValidateStep = func(_ context.Context, step string, v sectionOrder) (validation.Errors, error) {
		stepCalls++
		if stepCalls == 1 && v.Billing != "" {
			t.Fatal("browser supplied a future field")
		}
		var bad validation.Errors
		if step == "invoice" && v.Billing == "bad" {
			bad.Add("billing", "Incorrect billing address.")
		}
		return bad, nil
	}
	opts.ValidateCreate = func(ctx context.Context, _ sectionOrder) (validation.Errors, error) {
		finalCalls++
		if !db.InTransaction(ctx) {
			t.Fatal("full candidate checked outside the write")
		}
		return nil, nil
	}
	c, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	w := asCap[laravelmodel.WizardForm](t, c)
	in := laravelmodel.WizardInput{
		Step: "options", Values: map[string]json.RawMessage{"delivery": rawJSON(t, true), "billing": rawJSON(t, "bad")},
	}
	check := func() error {
		_, err := w.CheckStep(ctx, in)
		return err
	}
	if err := check(); err != nil || stepCalls != 1 || finalCalls != 0 {
		t.Fatal("wrong validation phase", err)
	}
	in.Step = "invoice"
	wantWizardProblem(t, check(), "shipping")
	in.Values["shipping"] = rawJSON(t, "Ship here")
	wantWizardProblem(t, check(), "billing")
	_, err = c.Create(ctx, resource.Mutation{Values: in.Values})
	wantWizardProblem(t, err, "billing")
	in.Values["billing"] = rawJSON(t, "Bill here")
	in.Values["delivery"] = rawJSON(t, false)
	wantWizardProblem(t, check(), "shipping")
	delete(in.Values, "shipping")
	granted = false
	if !errors.Is(check(), resource.ErrForbidden) {
		t.Fatal("step missed revoked grant")
	}
	if _, err := c.Create(ctx, resource.Mutation{Values: in.Values}); !errors.Is(err, resource.ErrForbidden) {
		t.Fatal("direct write missed grant")
	}
	granted = true
	if _, err := c.Create(ctx, resource.Mutation{Values: in.Values}); err != nil || finalCalls != 1 {
		t.Fatal("missing final validation", err)
	}
}

func wantWizardProblem(t *testing.T, err error, key string) {
	t.Helper()
	problem, ok := errors.AsType[*resource.ValidationError](err)
	if !ok || problem.Fields[key] == "" {
		t.Fatalf("expected error for %q, got %v", key, err)
	}
}

func TestWizardDraftTransaction(t *testing.T) {
	t.Parallel()
	ctx := wizardContext(t)
	def, opts := wizardDefinition()
	storage := &wizardStore{data: map[string]laravelmodel.WizardDraft{}}
	scope := "london"
	opts.Wizard.Drafts = &laravelmodel.WizardDrafts{
		Version: "v1", Fields: []string{"billing"}, Store: storage,
		Scope: func(context.Context) (string, error) { return scope, nil },
	}
	c, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	w := asCap[laravelmodel.WizardForm](t, c)
	initial, err := w.LoadDraft(ctx)
	if err != nil || len(storage.data) != 0 {
		t.Fatal("initial visit stored data", err)
	}
	input := laravelmodel.WizardInput{
		Step: "invoice", Revision: initial.Revision,
		Values: map[string]json.RawMessage{"billing": rawJSON(t, "Address"), "notes": rawJSON(t, "private")},
	}
	if _, err := w.SaveDraft(ctx, input); !errors.Is(err, resource.ErrInvalidQuery) {
		t.Fatal("stored non-allowlisted field", err)
	}
	delete(input.Values, "notes")
	input.Step = "destination" // Delivery is off. Resume on the next visible step.
	saved, err := w.SaveDraft(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.SaveDraft(ctx, input); !errors.Is(err, laravelmodel.ErrDraftChanged) {
		t.Fatal("lost update", err)
	}
	input.Revision = saved.Revision
	scope = "paris"
	other, err := w.LoadDraft(ctx)
	if err != nil || len(other.Values) > 0 || other.Revision == initial.Revision {
		t.Fatal("shared draft across scope", err)
	}
	if _, err := w.SaveDraft(ctx, input); !errors.Is(err, laravelmodel.ErrDraftChanged) {
		t.Fatal("scope not in precondition", err)
	}
	scope = "london"
	storage.conflict = true
	cmd := resource.Mutation{Values: input.Values, WizardRevision: saved.Revision}
	if record, err := c.Create(ctx, cmd); !errors.Is(err, laravelmodel.ErrDraftChanged) || record.ID != "" {
		t.Fatal("lost final CAS", err)
	}
	if n, err := model.Query[sectionOrder]().Count(ctx); err != nil || n != 2 {
		t.Fatal("create escaped rollback", n, err)
	}
	again, err := w.LoadDraft(ctx)
	if err != nil || again.Revision != saved.Revision || again.Step != "invoice" {
		t.Fatal("rollback discarded draft", err)
	}
	storage.conflict = false
	if _, err := c.Create(ctx, cmd); err != nil {
		t.Fatal(err)
	}
	if _, err := w.SaveDraft(ctx, input); !errors.Is(err, laravelmodel.ErrDraftChanged) {
		t.Fatal("completed draft reopened")
	}
}
