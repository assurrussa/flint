package laravelmodel_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/validation"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type sectionOrder struct {
	ID       int64
	Revision int64
	Shipping string
	Billing  string
	Delivery bool
	Notes    string
}

func sectionDefinition() resource.Definition[sectionOrder] {
	return resource.Definition[sectionOrder]{
		Key: "orders", Title: "Orders", Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{
			fields.Text("shipping", "Shipping", fields.Editable()),
			fields.Text("billing", "Billing", fields.Editable()),
			fields.Boolean("delivery", "Delivery", fields.Editable()),
			fields.Text("notes", "Notes", fields.Editable()),
		},
		Presentation: resource.Presentation{
			EditLayout: &resource.FormLayout{Tabs: []resource.FormTab{{
				Key: "addresses", Title: "Addresses", Sections: []resource.FormSection{
					{Key: "ship", Title: "Ship", Fields: []string{"shipping"}, SaveIndependently: true},
					{Key: "bill", Title: "Bill", Fields: []string{"billing"}, SaveIndependently: true},
				},
			}}},
			Rules: map[string]resource.FieldRules{"shipping": {EditableWhen: resource.Equal("delivery", "true")}},
		},
	}
}

func sectionOptions() laravelmodel.Options[sectionOrder] {
	return laravelmodel.Options[sectionOrder]{
		Scope:     func(_ context.Context, q *model.Builder[sectionOrder]) *model.Builder[sectionOrder] { return q },
		Authorize: func(context.Context, resource.Operation, *sectionOrder) error { return nil },
	}
}

func sectionData(t *testing.T, ctx context.Context) {
	t.Helper()
	if err := schema.Create(ctx, "section_orders", func(b *schema.Blueprint) {
		b.ID()
		b.BigInteger("revision").Default(1)
		b.String("shipping")
		b.String("billing")
		b.Boolean("delivery")
		b.String("notes")
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO section_orders (id, shipping, billing, delivery, notes)
 VALUES (1,'a','b',true,'initial'), (2,'a','b',true,'initial')`); err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentSections(t *testing.T) {
	resourceDatabases(t, func(t *testing.T, dsn string, driver db.Driver) {
		t.Helper()
		app := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}},
			laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC)}))
		business := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{driver}},
			laraveltest.Env(map[string]string{"DATABASE_URL": dsn}))
		ctx := panel.WithPrincipal(app.Context(), panel.Principal{Namespace: "staff", Subject: "1"})
		sectionData(t, ctx)
		sectionData(t, business.Context())
		for _, snapshot := range []bool{false, true} {
			def, opts := sectionDefinition(), sectionOptions()
			id := "1"
			if snapshot {
				def.Concurrency = resource.Concurrency{Snapshot: true}
				id = "2"
			}
			opts.Connection = db.From(business.Context())
			opts.ValidateUpdate = func(tx context.Context, row sectionOrder) (validation.Errors, error) {
				if !db.InTransaction(tx) || db.From(tx).Pool() != opts.Connection.Pool() || row.Shipping == "" || row.Billing == "" {
					return nil, errors.New("invalid candidate or connection")
				}
				return nil, nil
			}
			opts.AfterWrite = func(tx context.Context, _ resource.Operation, row sectionOrder) error {
				if row.Billing == "rollback" {
					return errInventoryAudit
				}
				if !db.InTransaction(tx) || db.From(tx).Pool() != opts.Connection.Pool() {
					return errors.New("wrong hook connection")
				}
				return nil
			}
			c, err := laravelmodel.Compile(def, opts)
			if err != nil {
				t.Fatal(err)
			}
			checkSectionWriters(t, ctx, c, id)
		}
		sentinel, err := model.Find[sectionOrder](ctx, 1)
		if err != nil || sentinel.Revision != 1 || sentinel.Shipping != "a" {
			t.Fatalf("app row changed: %+v %v", sentinel, err)
		}
	})
}

func sectionInput(d resource.SectionDescriptor, key, value string) laravelmodel.SectionInput {
	return laravelmodel.SectionInput{
		Snapshot: d.Snapshot, Values: map[string]json.RawMessage{key: json.RawMessage(`"` + value + `"`)},
	}
}

func checkSectionWriters(t *testing.T, ctx context.Context, c laravelmodel.Compiled, id string) {
	t.Helper()
	sec := asCap[laravelmodel.SectionEditable](t, c)
	read := func() *laravelmodel.SectionState {
		_, state, err := sec.EditSections(ctx, id)
		if err != nil || state == nil {
			t.Fatalf("section state: %+v %v", state, err)
		}
		return state
	}
	first := read()
	secondActor := panel.WithPrincipal(ctx, panel.Principal{Namespace: "staff", Subject: "2"})
	_, second, err := sec.EditSections(secondActor, id)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var a, b error
	wg.Go(func() {
		_, a = sec.SaveSection(ctx, id, "ship", sectionInput(first.Sections["ship"], "shipping", "new"))
	})
	wg.Go(func() {
		_, b = sec.SaveSection(secondActor, id, "bill", sectionInput(second.Sections["bill"], "billing", "updated"))
	})
	wg.Wait()
	current := read()
	if a != nil || b != nil || current.Sections["ship"].Values["shipping"] != "new" ||
		current.Sections["bill"].Values["billing"] != "updated" || current.RemainderSnapshot != first.RemainderSnapshot ||
		(id == "1" && current.Revision != "3") || (id == "2" && current.Snapshot == first.Snapshot) {
		t.Fatalf("disjoint updates: %+v %v %v", current, a, b)
	}
	_, err = c.UpdateWithOutcome(ctx, id, resource.Mutation{
		Revision: first.Revision, Snapshot: first.Snapshot,
		Values: map[string]json.RawMessage{"shipping": json.RawMessage(`"stale"`)},
	})
	if _, ok := errors.AsType[*resource.ConflictError](err); !ok {
		t.Fatalf("stale full update: %v", err)
	}
	same := func(value string) error {
		_, err := sec.SaveSection(ctx, id, "ship", sectionInput(current.Sections["ship"], "shipping", value))
		return err
	}
	wg.Go(func() { a = same("one") })
	wg.Go(func() { b = same("two") })
	wg.Wait()
	if a == nil {
		a, b = b, a
	}
	if _, ok := errors.AsType[*laravelmodel.SectionConflictError](a); !ok || b != nil {
		t.Fatalf("same section: %v %v", a, b)
	}
	last := read()
	noChange, err := sec.SaveSection(ctx, id, "bill", sectionInput(last.Sections["bill"], "billing", "updated"))
	if err != nil || noChange.Changed || noChange.State.Revision != last.Revision {
		t.Fatalf("no-op %+v %v", noChange, err)
	}
	_, err = sec.SaveSection(ctx, id, "bill", sectionInput(last.Sections["bill"], "billing", "rollback"))
	if !errors.Is(err, errInventoryAudit) || read().Sections["bill"].Snapshot != last.Sections["bill"].Snapshot ||
		read().Revision != last.Revision {
		t.Fatalf("rollback: %v", err)
	}
}
