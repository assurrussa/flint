package laravelmodel_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func translatedOrder(t *testing.T, ctx context.Context, mode fields.Option, flags ...fields.Option) laravelmodel.Compiled {
	t.Helper()
	def, opts := sectionDefinition(), sectionOptions()
	// Reuse the fixture's two strings as the stored language columns.
	base := make([]fields.Option, 0, 3+len(flags))
	base = append(base, fields.Editable(), fields.MaxLength(3, fields.SoftLimit), mode)
	def.Fields = []resource.Field{
		fields.Text("shipping", "Label", append(base, flags...)...),
		fields.Text("notes", "Notes", fields.Editable()),
	}
	def.Presentation = resource.Presentation{EditLayout: &resource.FormLayout{Tabs: []resource.FormTab{{
		Key: "main", Title: "Main", Sections: []resource.FormSection{
			{Key: "shared", Title: "Shared", Fields: []string{"notes"}, SaveIndependently: true},
		},
	}}}}
	opts.Translations = &resource.TranslationColumns{
		Locales: []string{"ru", "en"}, Column: func(string, string) string { return "billing" },
	}
	c, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Authorize(ctx, resource.List); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestTranslationRecords(t *testing.T) {
	t.Parallel()
	app := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}},
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC)}))
	ctx := panel.WithPrincipal(app.Context(), panel.Principal{Namespace: "staff", Subject: "1"})
	sectionData(t, ctx)
	if _, err := db.Exec(ctx, "UPDATE section_orders SET billing = '' WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
	c := translatedOrder(t, ctx, fields.RequiredLocales("en"))
	section := asCap[laravelmodel.SectionEditable](t, c)
	_, state, err := section.EditSections(ctx, "1")
	if err != nil {
		t.Fatal(err)
	}
	saved, err := section.SaveSection(ctx, "1", "shared", sectionInput(state.Sections["shared"], "notes", "new"))
	if err != nil || !saved.Changed {
		t.Fatal("unrelated section refused", err)
	}
	patch := func(key string, value string) error {
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		_, err = c.Update(ctx, "1", resource.Mutation{Revision: saved.State.Revision, Values: map[string]json.RawMessage{key: raw}})
		return err
	}
	for _, field := range []struct{ key, text, problem string }{
		{"notes", "changed", "shipping_en"},
		{"shipping_en", "   ", "shipping_en"},
		{"shipping_en", "Я😀яя", "shipping_en"},
		{"shipping", "Я😀яя", "shipping"},
	} {
		var invalid *resource.ValidationError
		if err := patch(field.key, field.text); !errors.As(err, &invalid) || invalid.Fields[field.problem] == "" {
			t.Fatalf("expected field error on %q, got %v", field.problem, err)
		}
	}
	if err := patch("shipping_en", "Я😀я"); err != nil {
		t.Fatal(err)
	}
	if err := patch("shipping_en", "old"); err == nil {
		t.Fatal("accepted a stale revision")
	}
	for _, mode := range []fields.Option{fields.ShowMissing(), fields.FallbackLocale("ru"), fields.RequiredLocales("en")} {
		compiled := translatedOrder(t, ctx, mode)
		page, err := compiled.List(ctx, resource.Query{})
		if err != nil || len(page.Records) != 2 {
			t.Fatal("translated list", err)
		}
		row := page.Records[0]
		if row.Values["shipping"] != "a" || row.Values["shipping_en"] != "Я😀я" || row.Values["notes"] != "new" {
			t.Fatalf("unexpected list values: %v", row.Values)
		}
	}
	hidden := translatedOrder(t, ctx, fields.FallbackLocale("ru"), fields.HideOnIndex(), fields.HideOnDetail())
	record, err := hidden.FocusedRecord(ctx, "1")
	if err != nil || record.Values["shipping"] != nil || record.Values["shipping_en"] != nil {
		t.Fatalf("hidden translations: %v, %v", record.Values, err)
	}
}
