package laravelmodel_test

import (
	"context"
	"errors"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/validation"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/exporting"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func TestSectionConfiguration(t *testing.T) {
	for _, invalid := range []string{
		"common", "create", "missing key", "duplicate", "bad key", "last wins", "read only", "file", "computed",
		"custom boolean", "inline component", "hidden component",
	} {
		t.Run(invalid, func(t *testing.T) {
			def, options := sectionDefinition(), sectionOptions()
			p := &def.Presentation
			sections := p.EditLayout.Tabs[0].Sections
			switch invalid {
			case "common":
				p.Tabs, p.EditLayout = p.EditLayout.Tabs, nil
			case "create":
				p.CreateLayout, p.EditLayout = p.EditLayout, nil
			case "missing key":
				sections[0].Key = ""
			case "duplicate":
				sections[1].Key = sections[0].Key
			case "bad key":
				sections[0].Key = "evil/path"
			case "last wins":
				def.Concurrency = resource.Concurrency{LastWriteWins: true}
			case "read only":
				def.Fields[1].Update = false
			case "file":
				def.Fields[1] = fields.FileFromProfile("billing", "Billing", "image")
			case "custom boolean":
				p.Rules = nil
				sections[1].Fields = []string{"delivery"}
				def.Fields[2].Component = "test.boolean"
			case "inline component":
				p.Inline = []string{"billing"}
				def.Fields[1].Component = "test.code"
			case "hidden component":
				def.Fields[1].Read = false
				def.Fields[1].Component = "test.code"
			case "computed":
				def.Fields[3].Update, def.Fields[3].Create = false, false
				options.Reactive = []laravelmodel.Reaction[sectionOrder]{
					laravelmodel.Computed("notes", []string{"billing"}, func(context.Context, laravelmodel.Draft[sectionOrder]) (string, error) {
						return "calculated", nil
					}).Persist(),
				}
			}
			if _, err := laravelmodel.Compile(def, options); err == nil {
				t.Fatal("accepted unsupported section")
			}
		})
	}
}

func TestSectionRejectsMaskedWireValue(t *testing.T) {
	t.Parallel()
	layout := sectionDefinition().Presentation.EditLayout
	section := &layout.Tabs[0].Sections[0]
	layout.Tabs[0].Sections = layout.Tabs[0].Sections[:1]
	for _, key := range []string{"title", "decoded"} {
		section.Fields = []string{key}
		for _, component := range []string{"", "test.code"} {
			field := fields.Text(key, "Code", fields.Editable(), fields.Component(component))
			if _, err := inlineResource(resource.Presentation{EditLayout: layout}, field); err == nil {
				t.Errorf("section accepted wire adapter %q with component %q", key, component)
			}
		}
	}
}

func TestSectionFormsRejectInvalidRequests(t *testing.T) {
	t.Parallel()
	ctx := sectionContext(t)
	sectionData(t, ctx)
	c, err := laravelmodel.Compile(sectionDefinition(), sectionOptions())
	if err != nil {
		t.Fatal(err)
	}
	sec := asCap[laravelmodel.SectionEditable](t, c)
	for _, keys := range [][]string{nil, {""}, {"bill", "bill"}, {"bill", "ship"}} {
		if forms, err := sec.SectionForms(ctx, "1", keys); !errors.Is(err, resource.ErrInvalidQuery) || forms != nil {
			t.Errorf("invalid or conditional keys %v: %+v, %v", keys, forms, err)
		}
	}
	if forms, err := sec.SectionForms(ctx, "1", []string{"bill", "other"}); !errors.Is(err, resource.ErrNotFound) || forms != nil {
		t.Fatalf("unknown section: %+v, %v", forms, err)
	}
	restricted := accesscheck.Bind(ctx, batchReadOnlyDecision{})
	if forms, err := sec.SectionForms(restricted, "1", []string{"bill"}); !errors.Is(err, resource.ErrForbidden) || forms != nil {
		t.Fatalf("read-only access: %+v, %v", forms, err)
	}
	forms, err := sec.SectionForms(ctx, "1", []string{"bill"})
	if err != nil || len(forms) != 1 || forms["bill"].Values["billing"] != "b" {
		t.Fatalf("unconditional section: %+v, %v", forms, err)
	}
	_, state, err := sec.EditSections(ctx, "1")
	if err != nil || state == nil || state.Sections["ship"].Snapshot == "" ||
		state.Sections["bill"].Snapshot != forms["bill"].Snapshot {
		t.Fatalf("stock form compatibility: %+v, %v", state, err)
	}
}

func sectionContext(t *testing.T) context.Context {
	t.Helper()
	app := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}},
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC)}))
	return panel.WithPrincipal(app.Context(), panel.Principal{Namespace: "staff", Subject: "1"})
}

func TestSectionChecksIdentityAndDrivers(t *testing.T) {
	t.Parallel()
	ctx := sectionContext(t)
	sectionData(t, ctx)
	opts := sectionOptions()
	tenant := "a"
	allowed := true
	opts.AccessScopes = func(context.Context, sectionOrder) ([]rbac.ScopeRef, error) {
		return []rbac.ScopeRef{{Kind: "team", ID: tenant}}, nil
	}
	opts.AccessScopeQuery = func(context.Context, []rbac.ScopeRef) (*db.Query, error) { return db.Table("section_orders"), nil }
	opts.AuthorizeEdit = func(context.Context, sectionOrder) error {
		if !allowed {
			return resource.ErrForbidden
		}
		return nil
	}
	c, err := laravelmodel.Compile(sectionDefinition(), opts)
	if err != nil {
		t.Fatal(err)
	}
	sec := asCap[laravelmodel.SectionEditable](t, c)
	_, state, err := sec.EditSections(ctx, "1")
	if err != nil {
		t.Fatal(err)
	}
	patch := sectionInput(state.Sections["ship"], "shipping", "new")
	invalid := func(id string) {
		t.Helper()
		_, err := sec.SaveSection(ctx, id, "ship", patch)
		if _, ok := errors.AsType[*resource.ValidationError](err); !ok {
			t.Fatalf("substitution accepted: %v", err)
		}
	}
	invalid("2")
	original := ctx
	ctx = exporting.WithPartition(ctx, "other")
	invalid("1")
	ctx = exporting.WithPartition(ctx, "")
	if _, _, err := sec.EditSections(ctx, "1"); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("unresolved read: %v", err)
	}
	if _, err := sec.SaveSection(ctx, "1", "ship", patch); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("unresolved write: %v", err)
	}
	ctx = original
	tenant = "b"
	invalid("1")
	tenant = "a"
	allowed = false
	if _, err := sec.SaveSection(ctx, "1", "ship", patch); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("revoked: %v", err)
	}
	allowed = true
	change := resource.UpdateCommand{Revision: "1", Values: map[string]any{"delivery": false}}
	if _, err := c.UpdateRecord(ctx, "1", change); err != nil {
		t.Fatal(err)
	}
	_, err = sec.SaveSection(ctx, "1", "ship", patch)
	conflict, ok := errors.AsType[*laravelmodel.SectionConflictError](err)
	if !ok || conflict.Current.RemainderSnapshot == state.RemainderSnapshot {
		t.Fatalf("stale driver: %v", err)
	}
	patch = sectionInput(conflict.Current.Sections["ship"], "shipping", "a")
	invalid("1")
}

func TestSectionValidatesCurrentMembership(t *testing.T) {
	t.Parallel()
	ctx := sectionContext(t)
	lessonTables(t, ctx, "East")
	access := &lessonAccess{panel: db.From(ctx), business: db.From(ctx)}
	def, opts := access.registration()
	def.Presentation.EditLayout = &resource.FormLayout{Tabs: []resource.FormTab{{
		Key: "lesson", Title: "Lesson", Sections: []resource.FormSection{{
			Key: "heading", Title: "Heading", Fields: []string{"name"}, SaveIndependently: true,
		}},
	}}}
	opts.ValidateUpdate = func(_ context.Context, row lesson) (validation.Errors, error) {
		var rejected validation.Errors
		if row.Name == "restricted" && len(row.Mentors) != 0 && row.Mentors[0].ID == 2 {
			rejected.Add("name", "This mentor cannot teach this lesson.")
		}
		return rejected, nil
	}
	c, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := c.Create(ctx, lessonInput(`["1"]`))
	if err != nil {
		t.Fatal(err)
	}
	sec := asCap[laravelmodel.SectionEditable](t, c)
	_, state, err := sec.EditSections(ctx, saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Another editor changes only the membership while the title is in draft.
	if _, err := db.Exec(ctx, "UPDATE lesson_staff SET mentor_id = 2 WHERE lesson_id = ?", saved.ID); err != nil {
		t.Fatal(err)
	}
	access.denyAttach, access.denyDetach = true, true
	d := state.Sections["heading"]
	_, err = sec.SaveSection(ctx, saved.ID, "heading", sectionInput(d, "name", "restricted"))
	if _, ok := errors.AsType[*resource.ValidationError](err); !ok {
		t.Fatalf("expected rejection based on the current mentor: %v", err)
	}
	result, err := sec.SaveSection(ctx, saved.ID, "heading", sectionInput(d, "name", "approved"))
	if err != nil || !result.Changed || result.State == nil || result.State.RemainderSnapshot == state.RemainderSnapshot {
		t.Fatalf("title update after a membership change: %+v %v", result, err)
	}
	row, err := model.Query[lesson]().With("mentors").Find(ctx, saved.ID)
	if err != nil || row.Name != "approved" || len(row.Mentors) != 1 || row.Mentors[0].ID != 2 {
		t.Fatalf("unexpected saved lesson: %+v %v", row, err)
	}
}

func TestSectionValidatesStoredLines(t *testing.T) {
	t.Parallel()
	fixture, _, policy := basketFixture(t)
	ctx := db.From(fixture).Context(sectionContext(t))
	def, opts := policy.definition()
	def.Presentation.EditLayout = &resource.FormLayout{Tabs: []resource.FormTab{{
		Key: "basket", Title: "Basket", Sections: []resource.FormSection{{
			Key: "heading", Title: "Heading", Fields: []string{"name"}, SaveIndependently: true,
		}},
	}}}
	opts.ValidateUpdate = func(_ context.Context, b basket) (validation.Errors, error) {
		if len(b.Lines) != 2 || b.Lines[1].Quantity != 3 || b.Total != 5 {
			return nil, errors.New("lost stored order lines")
		}
		var rejected validation.Errors
		if b.Name == "blocked" {
			rejected.Add("name", "Cannot change an order with two lines.")
		}
		return rejected, nil
	}
	c, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	sec := asCap[laravelmodel.SectionEditable](t, c)
	_, state, err := sec.EditSections(ctx, "1")
	if err != nil {
		t.Fatal(err)
	}
	d := state.Sections["heading"]
	_, err = sec.SaveSection(ctx, "1", "heading", sectionInput(d, "name", "blocked"))
	if _, ok := errors.AsType[*resource.ValidationError](err); !ok {
		t.Fatalf("invalid name: %v", err)
	}
	result, err := sec.SaveSection(ctx, "1", "heading", sectionInput(d, "name", "ok"))
	if err != nil || result.State.RemainderSnapshot != state.RemainderSnapshot || result.State.Revision != "2" {
		t.Fatalf("mutated child rows: %+v %v", result, err)
	}
}
