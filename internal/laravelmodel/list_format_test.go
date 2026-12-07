package laravelmodel_test

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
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

func TestDisplayUsingRejectsUnsupportedDeclarations(t *testing.T) {
	for _, tt := range []struct {
		name  string
		field resource.Field
		want  string
	}{
		{
			"not readable",
			resource.Field{Key: "name", Kind: resource.Text, ListText: func(displayModel) string { return "hidden" }},
			"readable field",
		},
		{"wrong model", fields.Text("name", "Name", fields.DisplayUsing(func(relatedCategory) string {
			return "Name"
		})), "function for this resource model"},
		{"nil callback", fields.Text("name", "Name", fields.DisplayUsing[displayModel](nil)), "function for this resource model"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			def, opts := displayResource(tt.field)
			if _, err := laravelmodel.Compile(def, opts); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("expected %q, got %v", tt.want, err)
			}
		})
	}
}

type displayModel struct {
	ID     int64
	Name   string
	Active bool
}

func displayResource(field resource.Field) (resource.Definition[displayModel], laravelmodel.Options[displayModel]) {
	return resource.Definition[displayModel]{Key: "models", Title: "Models", Fields: []resource.Field{field}},
		laravelmodel.Options[displayModel]{
			Scope:     func(_ context.Context, q *model.Builder[displayModel]) *model.Builder[displayModel] { return q },
			Authorize: func(context.Context, resource.Operation, *displayModel) error { return nil },
		}
}

func TestDisplayUsingFormatsNonTextWithoutChangingFormValues(t *testing.T) {
	app := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}},
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "display.sqlite")}))
	ctx := app.Context()
	if err := schema.Create(ctx, "display_models", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.Boolean("active")
	}); err != nil {
		t.Fatal(err)
	}
	for _, row := range []displayModel{{ID: 2, Name: "this row"}, {ID: 10, Name: "another", Active: true}} {
		if err := model.Create(ctx, &row); err != nil {
			t.Fatal(err)
		}
	}
	id := fields.Integer("id", "ID", fields.Sortable(), fields.DisplayUsing(func(row displayModel) string {
		return fmt.Sprintf("ID %d", row.ID)
	}))
	def, opts := displayResource(id)
	def.Concurrency.LastWriteWins = true
	def.Fields = append(def.Fields, fields.Boolean("active", "Active", fields.Editable(), fields.Filterable(),
		fields.DisplayUsing(func(row displayModel) string { return "Status of " + row.Name })))
	compiled, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	list, err := compiled.List(ctx, resource.Query{Sort: resource.Sort{Key: "id", Direction: resource.Ascending}})
	if err != nil || len(list.Records) != 2 || list.Records[0].Values["id"] != "ID 2" ||
		list.Records[0].Values["active"] != "Status of this row" || list.Records[1].Values["id"] != "ID 10" {
		t.Fatalf("list projection or numeric sorting = %+v, %v", list, err)
	}
	filtered, err := compiled.List(ctx, resource.Query{Filters: map[string]string{"active": "true"}})
	if err != nil || len(filtered.Records) != 1 || filtered.Records[0].ID != "10" {
		t.Fatalf("boolean filter = %+v, %v", filtered, err)
	}
	form, err := compiled.Form(ctx, "2", resource.Update)
	active, ok := form.Values["active"].(bool)
	if err != nil || !ok || active {
		t.Fatalf("form lost original boolean value: %+v, %v", form, err)
	}
}
