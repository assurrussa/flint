package laravelmodel_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"go.laravel.com/model"

	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

type filterExample struct {
	ID      int64
	Name    string `db:"display_name"`
	Enabled bool
}

func TestInvalidFilterDoesNotRunPredicates(t *testing.T) {
	t.Parallel()

	filter := crud.Toggle("active", "Only active", func(query *model.Builder[filterExample], _ bool) *model.Builder[filterExample] {
		t.Error("predicate executed for an invalid query")
		return query
	})
	compiled, err := laravelmodel.Compile(resource.Definition[filterExample]{
		Key: "examples", Title: "Examples",
		Fields: []resource.Field{{Key: "name", Column: "display_name", Kind: resource.Text, Read: true}},
	}, laravelmodel.Options[filterExample]{
		Scope: func(_ context.Context, query *model.Builder[filterExample]) *model.Builder[filterExample] {
			t.Error("scope applied before query validation")
			return query
		},
		Authorize: func(_ context.Context, _ resource.Operation, _ *filterExample) error { return nil },
		Filters:   []crud.Option[filterExample]{crud.WithFilters(filter)},
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, input := range []map[string]string{
		{"active": "false", "unknown": ""}, {"active": "not boolean"}, {"name": strings.Repeat("a", 1025)},
	} {
		if _, err := compiled.List(t.Context(), resource.Query{Filters: input}); !errors.Is(err, resource.ErrInvalidQuery) {
			t.Errorf("List returned %v, want ErrInvalidQuery", err)
		}
	}
}

func (*filterExample) FlintFilters() []crud.Filter[filterExample] {
	return []crud.Filter[filterExample]{crud.Exact[filterExample]("name")}
}

func TestFilterOptionsUseOneNamespace(t *testing.T) {
	t.Parallel()

	definition := resource.Definition[filterExample]{
		Key: "examples", Title: "Examples", Titles: map[string]string{"ru": "Примеры"},
		Fields: []resource.Field{
			{Key: "name", Label: "Name", Column: "display_name", Kind: resource.Text, Read: true},
			{Key: "enabled", Kind: resource.Boolean, Read: true, Filter: true},
		},
	}
	options := laravelmodel.Options[filterExample]{
		Scope: func(_ context.Context, query *model.Builder[filterExample]) *model.Builder[filterExample] {
			return query
		},
		Authorize: func(_ context.Context, _ resource.Operation, _ *filterExample) error {
			return nil
		},
	}
	onlyActive := func(query *model.Builder[filterExample], enabled bool) *model.Builder[filterExample] {
		return query.WhereEq("enabled", enabled)
	}
	active := crud.Toggle("enabled", "Only active", onlyActive).WithLabels(map[string]string{"ru": "Только активные"})
	options.Filters = []crud.Option[filterExample]{crud.WithFilters(active)}
	_, err := laravelmodel.Compile(definition, options)
	if err == nil || !strings.Contains(err.Error(), `duplicate filter key "enabled"`) {
		t.Fatalf("Compile returned %v, want an inherited filter conflict", err)
	}

	options.Filters = append(options.Filters, crud.ExcludeFilters[filterExample]("enabled", "name"))
	compiled, err := laravelmodel.Compile(definition, options)
	if err != nil {
		t.Fatal(err)
	}
	metadata := compiled.Definition()
	if metadata.Fields[1].Filter || len(metadata.Filters) != 1 || metadata.Filters[0].Kind != resource.Toggle {
		t.Fatalf("invalid effective filters: %+v", metadata)
	}
	metadata.Titles["ru"] = "Changed"
	metadata.Filters[0].Labels["ru"] = "Changed"
	metadata = compiled.Definition()
	if metadata.Titles["ru"] != "Примеры" || metadata.Filters[0].Labels["ru"] != "Только активные" {
		t.Fatalf("external metadata mutation changed compiled metadata: %+v", metadata)
	}
}
