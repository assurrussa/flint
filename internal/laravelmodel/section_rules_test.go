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
	layout := sectionDefinition().Presentation.EditLayout
	section := &layout.Tabs[0].Sections[0]
	section.Fields = []string{"title"}
	layout.Tabs[0].Sections = layout.Tabs[0].Sections[:1]
	_, err := inlineResource(resource.Presentation{EditLayout: layout}, fields.Text("title", "Title", fields.Editable()))
	if err == nil {
		t.Fatal("a wire-formatted value must not be exposed as raw data")
	}
}

func sectionContext(t *testing.T) context.Context {
	t.Helper()
	app := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}},
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC)}))
	return panel.WithPrincipal(app.Context(), panel.Principal{Namespace: "staff", Subject: "1"})
}

func TestSectionChecksIdentityAndDrivers(t *testing.T) {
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
