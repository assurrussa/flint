package laravelmodel_test

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func presentationExample() resource.Definition[example] {
	return resource.Definition[example]{
		Key: "examples", Title: "Examples",
		Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{
			fields.Text("title", "Title", fields.Column("display_title"), fields.Editable()),
			fields.File("photo", "Photo", resource.Upload{
				Preview: resource.Image, MaxBytes: 1024, MediaTypes: []string{"image/jpeg"},
			}, fields.Column("details_subtitle")),
		},
	}
}

func TestPresentationDescriptor(t *testing.T) {
	t.Parallel()
	def := presentationExample()
	original, err := laravelmodel.Compile(def, options())
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(original.Definition())
	if err != nil || strings.Contains(string(data), `"presentation"`) {
		t.Fatalf("default descriptor changed: %s, %v", data, err)
	}
	def.Presentation = resource.Presentation{
		View: resource.Drawer, Create: resource.Modal, Edit: resource.FullPage, TitleField: "title", PreviewField: "photo",
		Tabs: []resource.FormTab{
			{Key: "media", Title: "Media", Titles: map[string]string{"ru": "Файлы"}, Fields: []string{"photo"}},
			{Key: "general", Title: "General", Fields: []string{"title"}},
		},
	}
	compiled, err := laravelmodel.Compile(def, options())
	if err != nil {
		t.Fatal(err)
	}
	got := compiled.Definition()
	if !reflect.DeepEqual(got.Presentation, &def.Presentation) || !reflect.DeepEqual(got.Fields, original.Definition().Fields) {
		t.Fatalf("unexpected presentation or changed field order: %+v", got)
	}
	def.Presentation.Tabs[0].Fields[0] = "changed"
	def.Presentation.Tabs[0].Titles["ru"] = "changed"
	got.Presentation.Edit = resource.Drawer
	got.Presentation.Tabs[1].Fields[0] = "changed"
	got.Presentation.Tabs[0].Title = "changed"
	got.Presentation.Tabs[0].Titles["ru"] = "changed again"
	data, err = json.Marshal(compiled.Definition())
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{
		`"presentation":{`, `"view":"drawer"`, `"create":"modal"`, `"edit":"page"`, `"titleField":"title"`, `"previewField":"photo"`,
		`"title":"Media"`, `"ru":"Файлы"`, `"fields":["photo"]`, `"fields":["title"]`,
	} {
		if !strings.Contains(string(data), token) {
			t.Errorf("metadata missing %s in %s", token, data)
		}
	}
}

func TestFormTabsAcceptNativeRelations(t *testing.T) {
	t.Parallel()
	def, opts := relatedResource(func(_ context.Context, q *model.Builder[relatedCategory]) *model.Builder[relatedCategory] {
		return q.WhereEq("available", true)
	})
	def.Presentation.Tabs = []resource.FormTab{{Key: "links", Title: "Links", Fields: []string{"category"}}}
	compiled, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(compiled.Definition().Presentation, &def.Presentation) {
		t.Fatal("compiled form did not retain the native relationship tab")
	}
}

func TestInvalidPresentation(t *testing.T) {
	t.Parallel()
	tab := resource.FormTab{Key: "main", Title: "Main", Fields: []string{"title"}}
	for _, tc := range []struct {
		name string
		p    resource.Presentation
	}{
		{"invalid viewer", resource.Presentation{View: resource.FullPage}},
		{"invalid create", resource.Presentation{Create: "popup"}},
		{"invalid edit", resource.Presentation{Edit: "popup"}},
		{"missing title field", resource.Presentation{TitleField: "unknown"}},
		{"file title", resource.Presentation{TitleField: "photo"}},
		{"text preview", resource.Presentation{PreviewField: "title"}},
		{"missing preview field", resource.Presentation{PreviewField: "unknown"}},
		{"invalid tab", resource.Presentation{Tabs: []resource.FormTab{{Key: "!", Title: "Main", Fields: tab.Fields}}}},
		{"blank title", resource.Presentation{Tabs: []resource.FormTab{{Key: "main", Title: "  ", Fields: tab.Fields}}}},
		{"empty tab", resource.Presentation{Tabs: []resource.FormTab{{Key: "main", Title: "Main"}}}},
		{"repeated key", resource.Presentation{Tabs: []resource.FormTab{tab, {Key: "main", Title: "B", Fields: []string{"photo"}}}}},
		{"unknown field", resource.Presentation{Tabs: []resource.FormTab{{Key: "a", Title: "A", Fields: []string{"other"}}}}},
		{"repeated field", resource.Presentation{Tabs: []resource.FormTab{tab, {Key: "b", Title: "B", Fields: tab.Fields}}}},
		{"within tab", resource.Presentation{Tabs: []resource.FormTab{{Key: "a", Title: "A", Fields: []string{"title", "title"}}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			def := presentationExample()
			def.Presentation = tc.p
			if _, err := laravelmodel.Compile(def, options()); err == nil {
				t.Errorf("accepted invalid presentation %+v", tc.p)
			}
		})
	}
}

func TestPresentationRespectsFieldVisibility(t *testing.T) {
	t.Parallel()
	for i, p := range []resource.Presentation{{TitleField: "title"}, {PreviewField: "photo"}} {
		for _, hidden := range []bool{true, false} {
			def := presentationExample()
			def.Presentation = p
			def.Fields[i].Read = hidden
			def.Fields[i].HideOnDetail = hidden
			if _, err := laravelmodel.Compile(def, options()); err == nil {
				t.Errorf("exposed %s in a custom presentation", def.Fields[i].Key)
			}
		}
	}
}
