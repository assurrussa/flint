package laravelmodel_test

import (
	"context"
	"encoding/json"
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
	ID       int64
	Name     string
	Active   bool
	ImageURL string
}

func displayResource(field resource.Field) (resource.Definition[displayModel], laravelmodel.Options[displayModel]) {
	return resource.Definition[displayModel]{Key: "models", Title: "Models", Fields: []resource.Field{field}},
		laravelmodel.Options[displayModel]{
			Scope:     func(_ context.Context, q *model.Builder[displayModel]) *model.Builder[displayModel] { return q },
			Authorize: func(context.Context, resource.Operation, *displayModel) error { return nil },
		}
}

func TestDisplayUsingFormatsNonTextWithoutChangingFormValues(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	t.Parallel()
	app := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}},
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "display.sqlite")}))
	ctx := app.Context()
	if err := schema.Create(ctx, "display_models", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.Boolean("active")
		table.String("image_url")
	}); err != nil {
		t.Fatal(err)
	}
	for _, row := range []displayModel{
		{ID: 2, Name: "this row", ImageURL: "/original.svg"},
		{ID: 10, Name: "another", Active: true},
	} {
		if err := model.Create(ctx, &row); err != nil {
			t.Fatal(err)
		}
	}
	id := fields.Integer("id", "ID", fields.Sortable(), fields.DisplayUsing(func(row displayModel) string {
		return fmt.Sprintf("ID %d", row.ID)
	}))
	def, opts := displayResource(id)
	def.Concurrency.LastWriteWins = true
	def.Fields = append(def.Fields,
		fields.Boolean("active", "Active", fields.Editable(), fields.Filterable(),
			fields.DisplayUsing(func(row displayModel) string { return "Status of " + row.Name })),
		fields.Text("name", "Name", fields.Editable(), fields.Searchable(),
			fields.DisplayUsing(func(displayModel) string { return "Visible title" })),
		fields.Image("image_url", "Image", fields.Editable(),
			fields.DisplayUsing(func(displayModel) string { return "/thumbnail.svg" })),
	)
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
	if err != nil || !ok || active || form.Values["name"] != "this row" || form.Values["image_url"] != "/original.svg" {
		t.Fatalf("form lost original field values: %+v, %v", form, err)
	}
	checkRawSearchAndUpdate(t, ctx, compiled)
}

func checkRawSearchAndUpdate(t *testing.T, ctx context.Context, compiled laravelmodel.Compiled) {
	t.Helper()
	found, err := compiled.List(ctx, resource.Query{Filters: map[string]string{resource.Search: "this row"}})
	if err != nil || len(found.Records) != 1 || found.Records[0].Values["name"] != "Visible title" ||
		found.Records[0].Values["image_url"] != "/thumbnail.svg" {
		t.Fatalf("raw text search and displayed text/image = %+v, %v", found, err)
	}
	label, err := compiled.List(ctx, resource.Query{Filters: map[string]string{resource.Search: "Visible title"}})
	if err != nil || len(label.Records) != 0 {
		t.Fatalf("search found rendered text instead of the mapped column: %+v, %v", label, err)
	}
	updated, err := compiled.Update(ctx, "2", resource.Mutation{Values: map[string]json.RawMessage{
		"active": json.RawMessage("true"), "image_url": json.RawMessage(`"/updated.svg"`),
	}})
	active, ok := updated.Values["active"].(bool)
	if err != nil || !ok || !active || updated.Values["image_url"] != "/updated.svg" {
		t.Fatalf("the update did not retain raw field values: %+v, %v", updated, err)
	}
	persisted, err := model.Query[displayModel]().Find(ctx, 2)
	if err != nil || !persisted.Active || persisted.ImageURL != "/updated.svg" || persisted.Name != "this row" {
		t.Fatalf("stored fields were not updated as supplied: %+v, %v", persisted, err)
	}
}

type nullableLinkModel struct {
	ID   int64
	Name *string
}

func TestLinkUsingProjectsOnlyNonemptyNullableLabels(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	t.Parallel()
	app := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}},
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "links.sqlite")}))
	ctx := app.Context()
	if err := schema.Create(ctx, "nullable_link_models", func(table *schema.Blueprint) {
		table.ID()
		table.String("name").Nullable()
	}); err != nil {
		t.Fatal(err)
	}
	filled, empty, whitespace := "Example", "", "   "
	for i, name := range []*string{&filled, &empty, nil, &whitespace} {
		row := nullableLinkModel{ID: int64(i + 1), Name: name}
		if err := model.Create(ctx, &row); err != nil {
			t.Fatal(err)
		}
	}
	const target = "/office/posts/1/view?source=files#details"
	link := func(_ context.Context, row nullableLinkModel) string {
		if row.ID != 1 {
			t.Errorf("callback invoked for empty label on row %d", row.ID)
		}
		return target
	}
	compiled, err := laravelmodel.Compile(resource.Definition[nullableLinkModel]{
		Key: "links", Title: "Links",
		Fields: []resource.Field{fields.Text("name", "Name", fields.LinkUsing(link))},
	}, laravelmodel.Options[nullableLinkModel]{
		Scope: func(_ context.Context, q *model.Builder[nullableLinkModel]) *model.Builder[nullableLinkModel] {
			return q
		},
		Authorize: func(context.Context, resource.Operation, *nullableLinkModel) error { return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	page, err := compiled.List(ctx, resource.Query{})
	if err != nil || len(page.Records) != 4 {
		t.Fatalf("list = %+v, %v", page, err)
	}
	for _, row := range page.Records {
		want := ""
		if row.ID == "1" {
			want = target
		}
		if got := row.FieldLinks["name"]; got != want {
			t.Errorf("row %s link = %q, want %q", row.ID, got, want)
		}
		focused, err := compiled.FocusedRecord(ctx, row.ID)
		if err != nil || focused.FieldLinks["name"] != want {
			t.Errorf("focused row %s links = %v, %v", row.ID, focused.FieldLinks, err)
		}
	}
}

func TestExternalLinkUsingProjectsOnlyOptedInHTTPS(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	app := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}},
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "external-links.sqlite")}))
	ctx := app.Context()
	if err := schema.Create(ctx, "nullable_link_models", func(table *schema.Blueprint) {
		table.ID()
		table.String("name").Nullable()
	}); err != nil {
		t.Fatal(err)
	}
	name := "Example"
	if err := model.Create(ctx, &nullableLinkModel{ID: 1, Name: &name}); err != nil {
		t.Fatal(err)
	}
	const site = "https://example.test/services?source=flint#hours"
	link := func(context.Context, nullableLinkModel) string { return site }
	for _, test := range []struct {
		name     string
		options  []fields.Option
		external bool
		want     string
	}{
		{"unchanged default", []fields.Option{fields.LinkUsing(link)}, false, ""},
		{"opted in", []fields.Option{fields.ExternalLinkUsing(link)}, true, site},
		{"explicit opt out", []fields.Option{fields.ExternalLinkUsing(link), fields.LinkUsing(link)}, false, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			compiled, err := laravelmodel.Compile(resource.Definition[nullableLinkModel]{
				Key: "links", Title: "Links",
				Fields: []resource.Field{fields.Text("name", "Name", test.options...)},
			}, laravelmodel.Options[nullableLinkModel]{
				Scope: func(_ context.Context, q *model.Builder[nullableLinkModel]) *model.Builder[nullableLinkModel] {
					return q
				},
				Authorize: func(context.Context, resource.Operation, *nullableLinkModel) error { return nil },
			})
			if err != nil {
				t.Fatal(err)
			}
			if f := compiled.Definition().Fields[0]; f.ExternalLink != test.external || f.ListLink != nil {
				t.Fatalf("wrong compiled declaration: %+v", f)
			}
			page, err := compiled.List(ctx, resource.Query{})
			if err != nil || len(page.Records) != 1 || page.Records[0].FieldLinks["name"] != test.want {
				t.Fatalf("unexpected list links: %+v, %v", page, err)
			}
			focused, err := compiled.FocusedRecord(ctx, "1")
			if err != nil || focused.FieldLinks["name"] != test.want {
				t.Fatalf("unexpected focused record links: %+v, %v", focused.FieldLinks, err)
			}
		})
	}
}
