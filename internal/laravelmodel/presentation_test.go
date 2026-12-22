package laravelmodel_test

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panelweb"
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

func TestLazyDetailRequiresRevision(t *testing.T) {
	def := presentationExample()
	def.Concurrency = resource.Concurrency{}
	def.Presentation.LazyDetail = true
	if _, err := laravelmodel.Compile(def, options()); err == nil {
		t.Fatal("accepted lazy detail without a revision")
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

func TestAdvancedFormDeclarations(t *testing.T) {
	t.Parallel()
	for _, p := range []resource.Presentation{
		{ViewLayout: &resource.FormLayout{Size: "large"}},
		{EditLayout: &resource.FormLayout{Columns: 4}},
		{CreateLayout: &resource.FormLayout{Tabs: []resource.FormTab{{
			Key: "main", Title: "Main", Fields: []string{"title"},
			Sections: []resource.FormSection{{Title: "Duplicate", Fields: []string{"title"}}},
		}}}},
		{Duplicate: []string{"photo"}},
		{Inline: []string{"photo"}},
		{Rules: map[string]resource.FieldRules{"title": {EditableWhen: &resource.When{Field: "missing"}}}},
		{Rules: map[string]resource.FieldRules{"title": {VisibleWhen: &resource.When{Field: "title"}}}},
	} {
		def := presentationExample()
		def.Presentation = p
		if _, err := laravelmodel.Compile(def, options()); err == nil {
			t.Fatalf("expected invalid form configuration to be rejected: %+v", p)
		}
	}
}

func TestOperationLayoutIsSnapshot(t *testing.T) {
	t.Parallel()
	def := presentationExample()
	def.Fields[1] = fields.Text("subtitle", "Subtitle", fields.Column("details_subtitle"), fields.Editable())
	def.Presentation = resource.Presentation{
		EditLayout: &resource.FormLayout{
			Size: "xl", Tabs: []resource.FormTab{{
				Key: "article", Title: "Article",
				Sections: []resource.FormSection{{
					Title: "Content", Titles: map[string]string{"ru": "Текст"}, Fields: []string{"title", "subtitle"},
				}},
			}},
		},
		Rules:  map[string]resource.FieldRules{"subtitle": {EditableWhen: &resource.When{Field: "title", Equals: "Published"}}},
		Inline: []string{"title"}, Duplicate: []string{"title"},
	}
	compiled, err := laravelmodel.Compile(def, options())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []*resource.Presentation{&def.Presentation, compiled.Definition().Presentation} {
		p.EditLayout.Tabs[0].Sections[0].Fields[0] = "changed"
		p.EditLayout.Tabs[0].Sections[0].Titles["ru"] = "changed"
		p.Rules["subtitle"].EditableWhen.Equals = "changed"
		p.Inline[0], p.Duplicate[0] = "changed", "changed"
	}
	got := compiled.Definition().Presentation
	tab := got.EditLayout.Tabs[0]
	if tab.Fields == nil || tab.Sections[0].Fields[0] != "title" || tab.Sections[0].Titles["ru"] != "Текст" ||
		got.Rules["subtitle"].EditableWhen.Equals != "Published" || got.Inline[0] != "title" || got.Duplicate[0] != "title" {
		t.Fatalf("shared mutable layout or missing direct fields: %+v", got)
	}
}

func TestGridPresentationClonesAndChecksPublicFields(t *testing.T) {
	t.Parallel()
	def := presentationExample()
	def.Fields[0].Filter = true
	def.Fields[0].Sortable = true
	layout := resource.GridLayout{Columns: []resource.GridColumn{{Key: "title", Pin: "left", Width: 150}}, Density: "compact"}
	preset := resource.GridView{
		ID: "test", Name: "Example", Sort: "-title",
		Filters: map[string]string{"title": "Office"}, Layout: &layout,
	}
	def.Presentation.Grid = &resource.GridPresentation{
		Layout: layout, Views: []resource.GridView{preset}, SummaryFields: []string{"title"},
	}
	compiled, err := laravelmodel.Compile(def, options())
	if err != nil {
		t.Fatal(err)
	}
	def.Presentation.Grid.SummaryFields[0] = "invalid"
	layout.Columns[0].Key = "invalid"
	preset.Filters["title"] = "Changed"
	saved := compiled.Definition().Presentation.Grid
	if saved.SummaryFields[0] != "title" || saved.Layout.Columns[0].Key != "title" ||
		saved.Views[0].Layout.Columns[0].Key != "title" || saved.Views[0].Filters["title"] != "Office" {
		t.Fatal("registered grid retained caller-owned values")
	}
	for _, invalid := range []resource.GridPresentation{
		{Layout: layout},
		{SummaryFields: []string{"unknown"}},
		{SummaryFields: []string{"title", "title"}},
		{EmptyState: &resource.GridEmptyState{Text: " \t", Translations: map[string]string{"ru": "Нет записей"}}},
		{Layout: resource.GridLayout{Density: "tiny"}},
		{Views: []resource.GridView{{ID: "a", Name: "A", Filters: map[string]string{"bad": "x"}}}},
		{Views: []resource.GridView{{ID: "a", Name: "A", PageSize: 999}}},
		{Views: []resource.GridView{{ID: "a", Name: "A", Sort: "photo"}}},
	} {
		def.Presentation.Grid = &invalid
		if _, err := laravelmodel.Compile(def, options()); err == nil {
			t.Fatalf("accepted invalid grid %+v", invalid)
		}
	}
}

func TestGridFilterLinksUseDeclaredVisibleBadges(t *testing.T) {
	t.Parallel()
	def := presentationExample()
	field := &def.Fields[0]
	field.Filter = true
	field.Badges = map[string]resource.Badge{
		"open": {Label: "Open", Tone: "info"}, "done": {Label: "Done", Tone: "success"},
	}
	links := &resource.GridFilterLinks{Key: "title", Values: []string{"open", "done"}}
	def.Presentation.Grid = &resource.GridPresentation{FilterLinks: links}
	compiled, err := laravelmodel.Compile(def, options())
	if err != nil {
		t.Fatal(err)
	}
	links.Key, links.Values[0] = "changed", "removed"
	returned := compiled.Definition().Presentation.Grid.FilterLinks
	returned.Values[1] = "also removed"
	got := compiled.Definition().Presentation.Grid.FilterLinks
	if got.Key != "title" || !reflect.DeepEqual(got.Values, []string{"open", "done"}) {
		t.Fatalf("grid filter links were mutated: %+v", got)
	}
	for _, invalid := range []resource.GridFilterLinks{
		{Key: "missing", Values: []string{"open"}},
		{Key: "title"},
		{Key: "title", Values: []string{""}},
		{Key: "title", Values: []string{"unknown"}},
		{Key: "title", Values: []string{"done", "done"}},
	} {
		def.Presentation.Grid.FilterLinks = &invalid
		if _, err := laravelmodel.Compile(def, options()); err == nil {
			t.Fatalf("accepted invalid filter links %+v", invalid)
		}
	}
	def.Presentation.Grid.FilterLinks = got
	field.Filter = false
	if _, err := laravelmodel.Compile(def, options()); err == nil {
		t.Fatal("accepted links on a field without a filter")
	}
	field.Filter, field.HideOnIndex = true, true
	if _, err := laravelmodel.Compile(def, options()); err == nil {
		t.Fatal("accepted links on a hidden field")
	}
}

func TestGridEmptyStateIsolatedFromCallerAndDescriptor(t *testing.T) {
	t.Parallel()
	def := presentationExample()
	empty := &resource.GridEmptyState{Text: "No items", Translations: map[string]string{"ru": "Нет записей"}}
	def.Presentation.Grid = &resource.GridPresentation{EmptyState: empty}
	compiled, err := laravelmodel.Compile(def, options())
	if err != nil {
		t.Fatal(err)
	}
	empty.Text = "changed"
	empty.Translations["ru"] = "changed"
	returned := compiled.Definition().Presentation.Grid.EmptyState
	returned.Text = "changed again"
	returned.Translations["ru"] = "changed again"
	got := compiled.Definition().Presentation.Grid.EmptyState
	if got.Text != "No items" || got.Translations["ru"] != "Нет записей" {
		t.Fatalf("grid empty state was mutated: %+v", got)
	}
}

func TestGridEmptyStateSnapshotBeforeBoot(t *testing.T) {
	t.Parallel()
	def := presentationExample()
	empty := &resource.GridEmptyState{Text: "No items", Translations: map[string]string{"ru": "Нет записей"}}
	def.Presentation.Grid = &resource.GridPresentation{EmptyState: empty}
	registration := flint.Model(def, options())
	empty.Text = ""
	empty.Translations["ru"] = "changed"
	compiled, err := panelweb.CompileRegistration(registration, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := compiled.Definition().Presentation.Grid.EmptyState
	if got.Text != "No items" || got.Translations["ru"] != "Нет записей" {
		t.Fatalf("grid changed between registration and boot: %+v", got)
	}
}

func TestGridEmptyStateOptionalJSON(t *testing.T) {
	t.Parallel()
	grid := resource.GridPresentation{}
	data, err := json.Marshal(grid)
	if err != nil || strings.Contains(string(data), `"emptyState"`) {
		t.Fatalf("unexpected default grid: %s, %v", data, err)
	}
	grid.EmptyState = &resource.GridEmptyState{Text: "No items"}
	data, err = json.Marshal(grid)
	if err != nil || !strings.Contains(string(data), `"emptyState":{"text":"No items"}`) {
		t.Fatalf("unexpected grid empty state: %s, %v", data, err)
	}
}

func TestPresentationTooltips(t *testing.T) {
	t.Parallel()
	def := presentationExample()
	def.Presentation.Tooltip = "Catalog"
	def.Presentation.RowActionTooltips = map[resource.RowAction]string{resource.RowView: "Show details"}
	compiled, err := laravelmodel.Compile(def, options())
	if err != nil {
		t.Fatal(err)
	}
	def.Presentation.RowActionTooltips[resource.RowView] = "Changed by host"
	first := compiled.Definition().Presentation
	if first == nil || first.Tooltip != "Catalog" || first.RowActionTooltips[resource.RowView] != "Show details" {
		t.Fatalf("help-only presentation changed after compilation: %+v", first)
	}
	first.RowActionTooltips[resource.RowView] = "Changed by reader"
	if compiled.Definition().Presentation.RowActionTooltips[resource.RowView] != "Show details" {
		t.Fatal("a reader changed shared action help")
	}
	def.Presentation.RowActionTooltips["unknown"] = "Invalid"
	if _, err := laravelmodel.Compile(def, options()); err == nil {
		t.Fatal("unknown built-in action accepted")
	}
}
