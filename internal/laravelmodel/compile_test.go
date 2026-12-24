package laravelmodel_test

import (
	"context"
	"strings"
	"testing"

	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

type metadata struct {
	Subtitle *string
}

type example struct {
	ID          int64
	Title       string   `db:"display_title" json:"unrelated"`
	Metadata    metadata `db:"details,embed"`
	Revision    int64
	InternalKey string `db:"-"`
}

func options() laravelmodel.Options[example] {
	return laravelmodel.Options[example]{
		Scope: func(_ context.Context, builder *model.Builder[example]) *model.Builder[example] {
			return builder
		},
		Authorize: func(_ context.Context, _ resource.Operation, _ *example) error {
			return nil
		},
	}
}

func TestCompileUsesLaravelFieldMappings(t *testing.T) {
	t.Parallel()

	compiled, err := laravelmodel.Compile(resource.Definition[example]{
		Key: "examples", Title: "Examples",
		Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{
			{Key: "title", Column: "display_title", Kind: resource.Text, Read: true, Update: true},
			{Key: "details_subtitle", Kind: resource.Textarea, Read: true, Update: true},
		},
	}, options())
	if err != nil {
		t.Fatal(err)
	}

	descriptor := compiled.Definition()
	if !descriptor.Versioned || descriptor.Fields[0].Key != "title" ||
		descriptor.Fields[0].Column != "display_title" || !descriptor.Fields[1].Nullable {
		t.Fatalf("incorrect resource descriptor: %+v", descriptor)
	}
}

func TestCompileRejectsInvalidRowActions(t *testing.T) {
	t.Parallel()

	valid := laravelmodel.Action[example]("rename", "Rename").
		Authorize(func(context.Context, example) error { return nil }).
		Writes("title").
		Handle(func(context.Context, example) (map[string]any, error) { return map[string]any{"title": "New"}, nil })
	versioned := resource.Concurrency{RevisionColumn: "revision"}
	badKey := laravelmodel.Action[example]("a/b", "Rename").
		Authorize(func(context.Context, example) error { return nil }).
		Writes("title").
		Handle(func(context.Context, example) (map[string]any, error) { return map[string]any{"title": "New"}, nil })
	noPolicy := laravelmodel.Action[example]("rename", "Rename").
		Writes("title").
		Handle(func(context.Context, example) (map[string]any, error) { return map[string]any{"title": "New"}, nil })
	noChanges := laravelmodel.Action[example]("rename", "Rename").
		Authorize(func(context.Context, example) error { return nil }).
		Writes("title")
	for _, tc := range []struct {
		name    string
		mode    resource.Concurrency
		actions []laravelmodel.RecordAction[example]
	}{
		{"versionless", resource.Concurrency{LastWriteWins: true}, []laravelmodel.RecordAction[example]{valid}},
		{"duplicate", versioned, []laravelmodel.RecordAction[example]{valid, valid}},
		{"invalid key", versioned, []laravelmodel.RecordAction[example]{badKey}},
		{"missing policy", versioned, []laravelmodel.RecordAction[example]{noPolicy}},
		{"missing changes", versioned, []laravelmodel.RecordAction[example]{noChanges}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			opts := options()
			opts.Actions = tc.actions
			_, err := laravelmodel.Compile(resource.Definition[example]{
				Key: "examples", Title: "Examples", Concurrency: tc.mode,
				Fields: []resource.Field{{Key: "title", Column: "display_title", Kind: resource.Text, Read: true, Update: true}},
			}, opts)
			if err == nil || !strings.Contains(err.Error(), "action") {
				t.Fatalf("expected action error, got %v", err)
			}
		})
	}
}

func TestCompileRejectsUnsafeDeclarations(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		fields []resource.Field
		want   string
	}{
		{
			name: "json tag is not an ORM mapping", want: "unrelated",
			fields: []resource.Field{{Key: "unrelated", Kind: resource.Text, Read: true}},
		},
		{
			name: "unmapped field", want: "internal_key",
			fields: []resource.Field{{Key: "internal_key", Kind: resource.Text, Read: true}},
		},
		{
			name: "hidden filter", want: "filtering requires read access",
			fields: []resource.Field{{Key: "display_title", Kind: resource.Text, Filter: true}},
		},
		{
			name: "identity write", want: "belongs to record identity",
			fields: []resource.Field{{Key: "id", Kind: resource.Integer, Update: true}},
		},
		{
			name: "ambiguous write", want: "duplicates writable column",
			fields: []resource.Field{
				{Key: "title", Column: "display_title", Kind: resource.Text, Update: true},
				{Key: "display_title", Kind: resource.Text, Update: true},
			},
		},
		{
			name: "concurrency missing", want: "requires an explicit write concurrency policy",
			fields: []resource.Field{{Key: "display_title", Kind: resource.Text, Update: true}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := laravelmodel.Compile(resource.Definition[example]{
				Key: "examples", Title: "Examples", Fields: tc.fields,
			}, options())
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Compile returned %v, want an error containing %q", err, tc.want)
			}
		})
	}
}

func TestCompileHTMLField(t *testing.T) {
	t.Parallel()

	definition := resource.Definition[example]{
		Key: "examples", Title: "Examples",
		Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{
			{Key: "details_subtitle", Kind: resource.HTML, Read: true, Update: true, Filter: true, Searchable: true},
		},
	}
	compiled, err := laravelmodel.Compile(definition, options())
	if err != nil {
		t.Fatal(err)
	}
	descriptor := compiled.Definition()
	if field := descriptor.Fields[0]; field.Kind != resource.HTML || !field.Nullable {
		t.Fatalf("HTML field did not support pointer to string: %+v", field)
	}
	if filter := descriptor.Filters[0]; filter.Kind != resource.Text {
		t.Fatalf("HTML equality filter did not use a text control: %+v", filter)
	}
	if search := descriptor.Filters[1]; search.Kind != resource.Search {
		t.Fatalf("HTML search filter was not declared: %+v", search)
	}

	definition.Fields[0] = resource.Field{Key: "revision", Kind: resource.HTML, Read: true}
	_, err = laravelmodel.Compile(definition, options())
	if err == nil || !strings.Contains(err.Error(), "does not support Go type int64") {
		t.Fatalf("HTML bound to an integer produced %v", err)
	}
}
