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

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func TestTextLimitsAndRowHelp(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	t.Parallel()
	app := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}},
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "text.sqlite")}))
	ctx := app.Context()
	if err := schema.Create(ctx, "display_models", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.Boolean("active")
		table.String("image_url")
	}); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(ctx, &displayModel{ID: 1, Name: "legacy"}); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []fields.LimitMode{fields.StrictLimit, fields.SoftLimit} {
		def, opts := displayResource(fields.Textarea("name", "Annotation", fields.Editable(), fields.MaxLength(3, mode),
			fields.Placeholder("Summary"), fields.Counter(), fields.TooltipUsing(func(d displayModel) string { return "For " + d.Name })))
		def.Concurrency.LastWriteWins = true
		def.Fields = append(def.Fields, fields.Boolean("active", "Active", fields.Editable()))
		store, err := laravelmodel.Compile(def, opts)
		if err != nil {
			t.Fatal(err)
		}
		patch := resource.Mutation{Values: map[string]json.RawMessage{"active": json.RawMessage("true")}}
		if _, err := store.Update(ctx, "1", patch); err != nil {
			t.Fatalf("unrelated patch rejected an old description: %v", err)
		}
		write := func(value string) error {
			_, err := store.Update(ctx, "1", resource.Mutation{Values: map[string]json.RawMessage{"name": json.RawMessage(value)}})
			return err
		}
		if err := write(`"я🪶a"`); err != nil {
			t.Fatal(err)
		}
		var invalid *resource.ValidationError
		if err := write(`"я🪶a!"`); !errors.As(err, &invalid) || invalid.Fields["name"] == "" {
			t.Fatalf("excess accepted: %v", err)
		}
		page, err := store.List(ctx, resource.Query{})
		if err != nil || len(page.Records) != 1 || page.Records[0].FieldTooltips["name"] != "For я🪶a" {
			t.Fatalf("tooltip: %+v, %v", page, err)
		}
		opts.Authorize = func(context.Context, resource.Operation, *displayModel) error { return resource.ErrForbidden }
		denied, err := laravelmodel.Compile(def, opts)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = denied.List(ctx, resource.Query{}); !errors.Is(err, resource.ErrForbidden) {
			t.Fatalf("list policy: %v", err)
		}
	}
}

func TestInvalidTextOptions(t *testing.T) {
	t.Parallel()
	for _, field := range []resource.Field{
		fields.Text("name", "Name", fields.Counter()),
		fields.Text("name", "Name", fields.MaxLength(0, fields.StrictLimit)),
		fields.Text("name", "Name", fields.MaxLength(4, fields.LimitMode(8))),
		fields.Text("name", "Name", fields.TooltipUsing(func(int) string { return "wrong model" })),
		fields.Boolean("active", "Active", fields.MaxLength(2, fields.SoftLimit)),
	} {
		def, opts := displayResource(field)
		if _, err := laravelmodel.Compile(def, opts); err == nil {
			t.Errorf("accepted %#v", field)
		}
	}
}
