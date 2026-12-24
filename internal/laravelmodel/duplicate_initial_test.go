package laravelmodel_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

// SQLite supplies an int64 for BOOLEAN, which database/sql cannot convert
// into a named bool unless the type also declares a Scanner.
type duplicateFlag bool

func (f duplicateFlag) MarshalJSON() ([]byte, error) { return initialFlag(f).MarshalJSON() }

func (f *duplicateFlag) Scan(input any) error {
	var value sql.NullBool
	if err := value.Scan(input); err != nil {
		return err
	}
	*f = duplicateFlag(value.Bool)
	return nil
}

type duplicateSource struct {
	ID            int64
	Title         initialText
	Flag          duplicateFlag
	Detail        *initialText
	Sizes         db.JSON[[]string]
	OptionalSizes *db.JSON[[]string]
	Price         int64
	Decoded       inventoryLabel
	Limit         wireTextInteger
}

func duplicateSourceResource(declared ...resource.Field) (laravelmodel.Compiled, error) {
	keys := make([]string, len(declared))
	for i, field := range declared {
		keys[i] = field.Key
	}
	return laravelmodel.Compile(resource.Definition[duplicateSource]{
		Key: "products", Title: "Products", Concurrency: resource.Concurrency{LastWriteWins: true},
		Fields: declared, Presentation: resource.Presentation{Duplicate: keys},
	}, laravelmodel.Options[duplicateSource]{
		Scope:     func(_ context.Context, q *model.Builder[duplicateSource]) *model.Builder[duplicateSource] { return q },
		Authorize: func(context.Context, resource.Operation, *duplicateSource) error { return nil },
	})
}

func TestDuplicateFormPreservesCreateScalarsAndEmptyChoices(t *testing.T) {
	t.Parallel()
	ctx := relationDB(t).Context(t.Context())
	if _, err := db.Exec(ctx, `CREATE TABLE duplicate_sources (
  id INTEGER PRIMARY KEY, title TEXT, flag BOOLEAN, detail TEXT, sizes TEXT, optional_sizes TEXT, price INTEGER,
  decoded TEXT DEFAULT '', "limit" INTEGER DEFAULT 0
 )`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO duplicate_sources (id, title, flag, detail, sizes, optional_sizes, price) VALUES
  (1, 'Plain', 0, NULL, 'null', NULL, 123),
  (2, 'Other', 1, 'Description', '["M"]', '[]', 10)`); err != nil {
		t.Fatal(err)
	}
	choices := []resource.Choice{{Value: "M", Label: "Medium"}}
	compiled, err := duplicateSourceResource(
		fields.Text("title", "Title", fields.Editable()),
		fields.Boolean("flag", "Flag", fields.Editable()),
		fields.Textarea("detail", "Detail", fields.Editable(), fields.Initial("Fallback")),
		fields.MultiSelect("sizes", "Sizes", choices, fields.Editable()),
		fields.MultiSelect("optional_sizes", "Optional sizes", choices, fields.Editable()),
		fields.Integer("price", "Price", fields.Editable()),
	)
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{
		"1": `{"detail":null,"flag":false,"optional_sizes":null,"price":"123","sizes":[],"title":"Plain"}`,
		"2": `{"detail":"Description","flag":true,"optional_sizes":[],"price":"10","sizes":["M"],"title":"Other"}`,
	} {
		form, err := compiled.DuplicateForm(ctx, id, nil)
		if err != nil {
			t.Fatal(err)
		}
		body, err := json.Marshal(form.Values)
		if err != nil || string(body) != want {
			t.Errorf("duplicate %s: got %s, %v; want %s", id, body, err, want)
		}
	}
}

func TestDuplicateRejectsCustomWireDecoders(t *testing.T) {
	t.Parallel()
	for _, field := range []resource.Field{
		fields.Text("decoded", "Name", fields.Editable()),
		fields.Integer("limit", "Limit", fields.Editable()),
	} {
		_, err := duplicateSourceResource(field)
		if err == nil || !strings.Contains(err.Error(), "custom decoding") {
			t.Errorf("duplicate %s accepted unsupported custom decoding: %v", field.Key, err)
		}
	}
}

func TestDuplicateFormUsesOnlyCurrentChoices(t *testing.T) {
	t.Parallel()
	ctx := relationDB(t).Context(t.Context())
	if _, err := db.Exec(ctx, `CREATE TABLE duplicate_sources (
		id INTEGER PRIMARY KEY, title TEXT, flag BOOLEAN DEFAULT 0, detail TEXT, sizes TEXT,
		optional_sizes TEXT, price INTEGER DEFAULT 0, decoded TEXT DEFAULT '', "limit" INTEGER DEFAULT 0
	)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO duplicate_sources (id, title, detail, sizes, optional_sizes) VALUES
		(1, 'XL', 'XS', '["XL","M","XS","S","M"]', '["XL"]'),
		(2, 'S', NULL, '[]', NULL)`); err != nil {
		t.Fatal(err)
	}
	choices := []resource.Choice{{Value: "S", Label: "Small"}, {Value: "M", Label: "Medium"}}
	compiled, err := duplicateSourceResource(
		fields.Select("title", "Title", choices, fields.Editable(), fields.Initial("M")),
		fields.Select("detail", "Detail", choices, fields.Editable()),
		fields.MultiSelect("sizes", "Sizes", choices, fields.Editable(), fields.Initial([]string{"S"})),
		fields.MultiSelect("optional_sizes", "Optional sizes", choices, fields.Editable(), fields.Initial([]string{"M"})),
	)
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{
		"1": `{"optional_sizes":["M"],"sizes":["M","S"],"title":"M"}`,
		"2": `{"detail":null,"optional_sizes":null,"sizes":[],"title":"S"}`,
	} {
		form, err := compiled.DuplicateForm(ctx, id, nil)
		if err != nil {
			t.Fatal(err)
		}
		body, err := json.Marshal(form.Values)
		if err != nil || string(body) != want {
			t.Errorf("duplicate %s: got %s, %v; want %s", id, body, err, want)
		}
		for key, options := range form.Choices {
			if len(options) != len(choices) {
				t.Errorf("duplicate %s: %s includes retired choices: %v", id, key, options)
			}
		}
	}
	edit, err := compiled.Form(ctx, "1", resource.Update)
	if err != nil || edit.Values["title"] != "XL" || len(edit.Choices["title"]) != 3 {
		t.Fatalf("edit must retain the saved selection: %+v, %v", edit, err)
	}
}
