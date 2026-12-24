package laravelmodel_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	excel "github.com/assurrussa/laravel-go-excel"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func slugDefinition() (resource.Definition[exportOrder], laravelmodel.Options[exportOrder]) {
	def, opts := exportDefinition()
	opts.Export = nil
	opts.Authorize = func(context.Context, resource.Operation, *exportOrder) error { return nil }
	def.Fields = []resource.Field{
		fields.Text("title", "Title", fields.Column("status"), fields.Editable()),
		fields.Integer("uid", "UID", fields.Column("total"), fields.Editable()),
		fields.Slug("slug", "Slug", fields.Column("org"), fields.Editable(), fields.Required(),
			fields.SlugFrom("title", "uid"), fields.SlugPrefix("/orders/")),
	}
	return def, opts
}

func slugDB(t *testing.T) context.Context {
	t.Helper()
	ctx := relationDB(t).Context(t.Context())
	_, err := db.Exec(ctx, `CREATE TABLE export_orders (id INTEGER PRIMARY KEY, revision INTEGER NOT NULL,
		org TEXT UNIQUE, status TEXT, total INTEGER, secret TEXT, deleted_at DATETIME)`)
	if err != nil {
		t.Fatal(err)
	}
	return ctx
}

func TestSlugRegistration(t *testing.T) {
	t.Parallel()
	for _, change := range []func([]resource.Field){
		func(f []resource.Field) { f[2].Slug.Sources = nil },
		func(f []resource.Field) { f[2].Slug.Sources = []string{"slug"} },
		func(f []resource.Field) { f[2].Slug.Sources = []string{"unknown"} },
		func(f []resource.Field) { f[2].Slug.Sources = []string{"uid", "uid"} },
		func(f []resource.Field) { f[2].Slug.Prefix = "//other.site/" },
		func(f []resource.Field) { f[0].Read = false },
		func(f []resource.Field) { f[0].HideOnDetail = true },
		func(f []resource.Field) { f[0].ListText = func(exportOrder) string { return "***" } },
		func(f []resource.Field) { f[1].Slug = f[2].Slug },
	} {
		def, opts := slugDefinition()
		change(def.Fields)
		if _, err := laravelmodel.Compile(def, opts); err == nil {
			t.Fatalf("accepted %+v", def.Fields)
		}
	}
}

func TestSlugRejectsMaskedScalarsAndDisabledTargets(t *testing.T) {
	t.Parallel()
	for _, pair := range [][2]string{{"title", "name"}, {"name", "title"}} {
		// initialText has a MarshalText method but no custom decoder.
		if _, err := initialProductForm(
			fields.Text(pair[0], "Title", fields.Editable()),
			fields.Slug(pair[1], "Slug", fields.Editable(), fields.SlugFrom(pair[0])),
		); err == nil {
			t.Fatal("accepted a custom wire format for a slug or its source")
		}
	}
	def, opts := slugDefinition()
	def.Fields[2].Required = false
	def.Presentation.Rules = map[string]resource.FieldRules{"slug": {EditableWhen: resource.Equal("title", "Live")}}
	if _, err := laravelmodel.Compile(def, opts); err == nil {
		t.Fatal("accepted a slug that can be disabled while generating a default")
	}
	def.Presentation.Rules = map[string]resource.FieldRules{"uid": {EditableWhen: resource.Equal("title", "Live")}}
	if _, err := laravelmodel.Compile(def, opts); err == nil || !strings.Contains(err.Error(), "source") {
		t.Fatalf("expected a disabled source to be rejected at registration, got %v", err)
	}
}

func TestSlugRejectsLockedParentOnlyForNestedEditors(t *testing.T) {
	t.Parallel()
	comments := laravelmodel.Related[article, comment]("comments", "comments")
	for _, writable := range []bool{false, true} {
		tab := comments
		if writable {
			tab = tab.AllowCreate()
		}
		resources := articleResources(t, new(editorialAccess), tab)
		child, err := laravelmodel.Compile(resource.Definition[comment]{
			Key: "comments", Title: "Comments", Concurrency: resource.Concurrency{RevisionColumn: "revision"},
			Fields: []resource.Field{
				fields.Integer("article_id", "Article", fields.Editable()),
				fields.Slug("body", "Address", fields.Editable(), fields.SlugFrom("article_id")),
			},
		}, laravelmodel.Options[comment]{
			Scope:     func(_ context.Context, q *model.Builder[comment]) *model.Builder[comment] { return q },
			Authorize: func(context.Context, resource.Operation, *comment) error { return nil },
		})
		if err != nil {
			t.Fatal(err)
		}
		resources["comments"] = child
		err = laravelmodel.BindManagers(resources)
		if writable {
			if err == nil || !strings.Contains(err.Error(), "slug source") {
				t.Fatalf("expected the injected parent to be rejected as a slug source, got %v", err)
			}
		} else if err != nil {
			t.Fatalf("read-only relation: %v", err)
		}
	}
}

func TestSlugPreviewsSupplyDefaultsToNativeReactions(t *testing.T) {
	t.Parallel()
	ctx := slugDB(t)
	def, opts := slugDefinition()
	def.Fields = append(def.Fields, fields.Text("secret", "Preview"))
	opts.Reactive = []laravelmodel.Reaction[exportOrder]{
		laravelmodel.Computed("secret", []string{"slug"}, func(_ context.Context, d laravelmodel.Draft[exportOrder]) (string, error) {
			return "/orders/" + d.Current.Org, nil
		}),
	}
	compiled, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	input := resource.Mutation{Values: map[string]json.RawMessage{"title": rawJSON(t, "First Draft")}}
	got, err := asCap[laravelmodel.ReactiveResource](t, compiled).PreviewForm(ctx, "", input, nil)
	if err != nil || got.Computed["secret"] != "/orders/first-draft" || input.Values["slug"] != nil {
		t.Fatalf("dependent preview: %+v, %v", got, err)
	}
	input.Values["slug"] = rawJSON(t, "")
	var validation *resource.ValidationError
	if _, err := compiled.Create(ctx, input); !errors.As(err, &validation) || validation.Fields["slug"] == "" {
		t.Fatalf("silently regenerated a cleared required address: %v", err)
	}
}

func TestSlugDraftAndWrites(t *testing.T) {
	t.Parallel()
	ctx := slugDB(t)
	def, opts := slugDefinition()
	compiled, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	def.Fields[2].Slug.Sources[0] = "secret"
	compiled.Definition().Fields[2].Slug.Sources[1] = "private"
	preview := asCap[laravelmodel.ReactiveResource](t, compiled)
	input := resource.Mutation{Values: map[string]json.RawMessage{"title": []byte(`"Привет мир!"`), "uid": []byte(`"42"`)}}
	got, err := preview.PreviewForm(ctx, "", input, nil)
	if err != nil || got.SlugSuggestions["slug"]["title"] != "privet-mir" || got.SlugSuggestions["slug"]["uid"] != "42" {
		t.Fatalf("suggestions: %+v, %v", got, err)
	}
	record, err := compiled.Create(ctx, input)
	if err != nil || record.Values["slug"] != "privet-mir" || input.Values["slug"] != nil {
		t.Fatalf("create: %+v %v", record, err)
	}
	input.Values["title"] = []byte("\"Another name\"")
	input.Revision = record.Revision
	record, err = compiled.Update(ctx, record.ID, input)
	if err != nil || record.Values["slug"] != "privet-mir" {
		t.Fatalf("rename: %+v %v", record, err)
	}
	input.Revision = record.Revision
	input.Values["slug"] = []byte("\"../Mixed Case\"")
	var problem *resource.ValidationError
	if _, err = compiled.Update(ctx, record.ID, input); !errors.As(err, &problem) || problem.Fields["slug"] == "" {
		t.Fatalf("bad slug: %v", err)
	}
	input.Values["slug"] = []byte("\"custom-42\"")
	record, err = compiled.Update(ctx, record.ID, input)
	if err != nil || record.Values["slug"] != "custom-42" {
		t.Fatalf("manual: %+v %v", record, err)
	}
	if _, err = preview.PreviewForm(ctx, record.ID, input, nil); err == nil {
		t.Fatal("accepted stale preview")
	}
	input.Revision = ""
	delete(input.Values, "slug")
	input.Values["title"] = []byte("\"!!!\"")
	record, err = compiled.Create(ctx, input)
	if err != nil || record.Values["slug"] != "42" {
		t.Fatalf("fallback: %+v %v", record, err)
	}
	input.Values["secret"] = []byte("\"unknown\"")
	if _, err = preview.PreviewForm(ctx, "", input, nil); !errors.Is(err, resource.ErrInvalidQuery) {
		t.Fatalf("unknown source: %v", err)
	}
}

func TestSlugUnicodeAndImport(t *testing.T) {
	t.Parallel()
	ctx := slugDB(t)
	def, opts := slugDefinition()
	fields.SlugUnicode()(&def.Fields[2])
	opts.Import = new(laravelmodel.ImportOptions[exportOrder]).Fields("title").MatchBy("title").Unique("slug").
		AllowCreate().AllowUpdate().Authorize(func(context.Context) error { return nil })
	compiled, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	record, err := compiled.Create(ctx, resource.Mutation{Values: map[string]json.RawMessage{
		"title": []byte(`"Город Москва"`),
	}})
	if err != nil || record.Values["slug"] != "город-москва" {
		t.Fatalf("unicode: %+v %v", record, err)
	}
	preview, err := asCap[laravelmodel.Importable](t, compiled).PrepareImport(ctx)
	if err != nil {
		t.Fatal(err)
	}
	const csv = "title\nГород Москва\nГород-Москва\nNew title\nNew-title\nFresh\n!!!\n"
	got, err := preview(importing.Request{Format: excel.CSV, Reader: strings.NewReader(csv), Size: int64(len(csv))})
	if err != nil || got.Update != 1 || got.Create != 1 || got.Conflicts != 3 || got.Invalid != 1 {
		t.Fatalf("derived collisions %+v %v", got, err)
	}
	orders, err := model.Query[exportOrder]().Get(ctx)
	if err != nil || len(orders) != 1 {
		t.Fatalf("preview wrote data: %+v %v", orders, err)
	}
}

func slugImporter(t *testing.T, unicode bool) laravelmodel.Importable {
	t.Helper()
	slug := fields.Slug("label", "Address", fields.Editable(), fields.Required(), fields.SlugFrom("name"))
	if unicode {
		fields.SlugUnicode()(&slug)
	}
	compiled, err := laravelmodel.Compile(resource.Definition[queuedItem]{
		Key: "items", Title: "Items", Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{fields.Text("name", "Name", fields.Editable()), slug},
	}, laravelmodel.Options[queuedItem]{
		Scope:     func(_ context.Context, q *model.Builder[queuedItem]) *model.Builder[queuedItem] { return q },
		Authorize: func(context.Context, resource.Operation, *queuedItem) error { return nil },
		History:   laravelmodel.History[queuedItem]().Fields("name", "label").BatchVersions(),
		Import: new(laravelmodel.ImportOptions[queuedItem]).Fields("name").MatchBy("name").Unique("label").
			AllowCreate().AllowUpdate().AllowApply().Authorize(func(context.Context) error { return nil }),
	})
	if err != nil {
		t.Fatal(err)
	}
	return asCap[laravelmodel.Importable](t, compiled)
}

func TestSlugImportConfirmationBindsGeneratedAddress(t *testing.T) {
	t.Parallel()
	ctx, journal, _ := versionFixture(t, true, nil)
	imp := slugImporter(t, false)
	const csv = "name\nA\nCafé Brasil\n"
	req := importing.Request{Format: excel.CSV, Reader: strings.NewReader(csv), Size: int64(len(csv))}
	preview, err := imp.PrepareImport(ctx)
	if err != nil {
		t.Fatal(err)
	}
	result, err := preview(req)
	if err != nil || result.Confirmation == "" || result.Create != 1 || result.Update != 1 {
		t.Fatalf("preview: %+v %v", result, err)
	}
	req.Mapping = result.Mapping
	in := importing.ApplyRequest{Request: req, Confirmation: result.Confirmation}
	changed, err := slugImporter(t, true).PrepareImportApply(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = changed(in); !errors.Is(err, importing.ErrStale) {
		t.Fatalf("accepted a different generated slug: %v", err)
	}
	historyEvents(t, ctx, journal, 0)
	apply, err := imp.PrepareImportApply(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := apply(in); err != nil {
			t.Fatal(err)
		}
	}
	historyEvents(t, ctx, journal, 1)
	for name, want := range map[string]string{"A": "old", "Café Brasil": "cafe-brasil"} {
		row, err := model.Query[queuedItem]().WhereEq("name", name).First(ctx)
		if err != nil || row.Label != want {
			t.Fatalf("%s: %+v, %v", name, row, err)
		}
	}
}
