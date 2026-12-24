package laravelmodel_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type inlineSource struct {
	ID       int64
	Revision int64
	Title    initialText
	Flag     duplicateFlag
	Detail   *initialText
	Price    int64
	Decoded  inventoryLabel
	Limit    wireTextInteger
}

func inlineResource(p resource.Presentation, declared ...resource.Field) (laravelmodel.Compiled, error) {
	return laravelmodel.Compile(resource.Definition[inlineSource]{
		Key: "products", Title: "Products", Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: declared, Presentation: p,
	}, laravelmodel.Options[inlineSource]{
		Scope:     func(_ context.Context, q *model.Builder[inlineSource]) *model.Builder[inlineSource] { return q },
		Authorize: func(context.Context, resource.Operation, *inlineSource) error { return nil },
	})
}

func TestInlineAndConditionalControlsUsePrimitiveValues(t *testing.T) {
	t.Parallel()
	ctx := relationDB(t).Context(t.Context())
	if _, err := db.Exec(ctx, `CREATE TABLE inline_sources (
  id INTEGER PRIMARY KEY, revision INTEGER, title TEXT, flag BOOLEAN, detail TEXT, price INTEGER,
  decoded TEXT DEFAULT '', "limit" INTEGER DEFAULT 0
 )`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO inline_sources (id, revision, title, flag, detail, price) VALUES
  (1, 1, 'Plain', 0, 'Notes', 123),
  (2, 1, 'Other', 1, NULL, 10)`); err != nil {
		t.Fatal(err)
	}
	compiled, err := inlineResource(resource.Presentation{
		Inline: []string{"title", "flag", "detail", "price"},
		Rules: map[string]resource.FieldRules{
			"price": {
				VisibleWhen:  &resource.When{Field: "flag", Equals: "false"},
				EditableWhen: &resource.When{Field: "title", Equals: "Plain"},
			},
		},
	},
		fields.Text("title", "Title", fields.Editable()),
		fields.Boolean("flag", "Flag", fields.Editable()),
		fields.Text("detail", "Detail", fields.Editable()),
		fields.Integer("price", "Price", fields.Editable()),
	)
	if err != nil {
		t.Fatal(err)
	}
	list, err := compiled.List(ctx, resource.Query{})
	if err != nil || len(list.Records) != 2 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	expected := map[string]string{
		"1": `{"detail":"Notes","flag":false,"price":"123","title":"Plain"}`,
		"2": `{"detail":null,"flag":true,"title":"Other"}`,
	}
	for _, record := range list.Records {
		body, err := json.Marshal(record.InlineValues)
		if err != nil || string(body) != expected[record.ID] {
			t.Errorf("inline values for %s: got %s, %v", record.ID, body, err)
		}
	}
	form, err := compiled.Form(ctx, "1", resource.Update)
	if err != nil {
		t.Fatal(err)
	}
	flag, ok := form.Values["flag"].(bool)
	if !ok || flag || form.Values["title"] != "Plain" {
		t.Fatalf("conditional controls in edit form = %+v", form.Values)
	}
}

func TestInlineAndConditionalControlsRejectCustomDecoders(t *testing.T) {
	t.Parallel()
	for _, field := range []resource.Field{
		fields.Text("decoded", "Name", fields.Editable()),
		fields.Integer("limit", "Limit", fields.Editable()),
	} {
		for _, p := range []resource.Presentation{
			{Inline: []string{field.Key}},
			{Rules: map[string]resource.FieldRules{"title": {VisibleWhen: &resource.When{Field: field.Key}}}},
		} {
			_, err := inlineResource(p, field, fields.Text("title", "Title", fields.Editable()))
			if err == nil || !strings.Contains(err.Error(), "custom decoding") {
				t.Errorf("unexpected result for %s with %+v: %v", field.Key, p, err)
			}
		}
	}
}
