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
	"github.com/assurrussa/flint/resource/fields"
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

	if err := compiled.ValidateListQuery(resource.Query{Page: 2, Filters: map[string]string{"active": "true"}}); err != nil {
		t.Fatalf("valid return query rejected: %v", err)
	}
	for _, query := range []resource.Query{
		{PageSize: 28},
		{Cursor: "not-a-cursor"},
		{Sort: resource.Sort{Key: "name", Direction: resource.Ascending}},
	} {
		if !errors.Is(compiled.ValidateListQuery(query), resource.ErrInvalidQuery) {
			t.Errorf("return query %+v was not rejected", query)
		}
	}
	for _, input := range []map[string]string{
		{"active": "false", "unknown": ""}, {"active": "not boolean"}, {"name": strings.Repeat("a", 1025)},
	} {
		if err := compiled.ValidateListQuery(resource.Query{Filters: input}); !errors.Is(err, resource.ErrInvalidQuery) {
			t.Errorf("ValidateListQuery returned %v, want ErrInvalidQuery", err)
		}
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

func TestFieldToggleUsesExistingFilterContract(t *testing.T) {
	t.Parallel()
	translations := map[string]string{"ru": "Только активные"}
	field := fields.Boolean("available", "Available",
		fields.Column("enabled"), fields.ToggleFilter("active", "Only active", translations))
	options := laravelmodel.Options[filterExample]{
		Scope:     func(_ context.Context, q *model.Builder[filterExample]) *model.Builder[filterExample] { return q },
		Authorize: func(_ context.Context, _ resource.Operation, _ *filterExample) error { return nil },
	}
	definition := resource.Definition[filterExample]{
		Key: "examples", Title: "Examples",
		Fields: []resource.Field{fields.Text("name", "Name", fields.Column("display_name")), field},
	}
	compiled, err := laravelmodel.Compile(definition, options)
	if err != nil {
		t.Fatal(err)
	}
	translations["ru"] = "mutated"
	metadata := compiled.Definition()
	if len(metadata.Filters) != 2 || metadata.Filters[0].Key != "name" {
		t.Fatalf("inherited name filter order changed: %+v", metadata.Filters)
	}
	got := metadata.Filters[1]
	if got.Key != "active" || got.Kind != resource.Toggle || got.Label != "Only active" || got.Labels["ru"] != "Только активные" {
		t.Fatalf("unexpected named checkbox: %+v", got)
	}
	metadata.Fields[1].ToggleFilter.Labels["ru"] = "mutated"
	if got := compiled.Definition().Filters[1].Labels["ru"]; got != "Только активные" {
		t.Fatalf("compiled label changed to %q", got)
	}
	duplicate := crud.Toggle("active", "Another", func(q *model.Builder[filterExample], v bool) *model.Builder[filterExample] {
		return q.WhereEq("enabled", v)
	})
	options.Filters = []crud.Option[filterExample]{crud.WithFilters(duplicate)}
	_, err = laravelmodel.Compile(definition, options)
	if err == nil || !strings.Contains(err.Error(), `duplicate filter key "active"`) {
		t.Fatal("filter with a duplicate public key must fail")
	}
	options.Filters = []crud.Option[filterExample]{crud.ExcludeFilters[filterExample]("active")}
	compiled, err = laravelmodel.Compile(definition, options)
	if err != nil {
		t.Fatal(err)
	}
	if got := compiled.Definition().Filters; len(got) != 1 || got[0].Key != "name" {
		t.Fatalf("wrong effective filters: %+v", got)
	}
	options.Filters = append(options.Filters, crud.WithFilters(duplicate))
	compiled, err = laravelmodel.Compile(definition, options)
	if err != nil {
		t.Fatal(err)
	}
	if got := compiled.Definition().Filters; len(got) != 2 || got[1].Label != "Another" {
		t.Fatalf("excluded checkbox should be replaceable with a custom filter: %+v", got)
	}

	definition.Fields[1].Read = false
	if _, err := laravelmodel.Compile(definition, options); err == nil || !strings.Contains(err.Error(), "readable boolean") {
		t.Fatalf("hidden field filter was accepted: %v", err)
	}
}

func TestSortRequiresReadableFieldAndValidDirection(t *testing.T) {
	t.Parallel()
	name := fields.Text("name", "Name", fields.Column("display_name"), fields.Sortable())
	definition := resource.Definition[filterExample]{
		Key: "examples", Title: "Examples", Fields: []resource.Field{name},
	}
	options := laravelmodel.Options[filterExample]{
		Scope: func(_ context.Context, builder *model.Builder[filterExample]) *model.Builder[filterExample] {
			t.Error("scope applied before sort validation")
			return builder
		},
		Authorize: func(_ context.Context, _ resource.Operation, _ *filterExample) error { return nil },
	}
	definition.Fields[0].Read = false
	_, err := laravelmodel.Compile(definition, options)
	if err == nil || !strings.Contains(err.Error(), "sorting requires read access") {
		t.Fatalf("Compile returned %v, want unreadable sort rejection", err)
	}
	definition.Fields[0].Read = true
	compiled, err := laravelmodel.Compile(definition, options)
	if err != nil {
		t.Fatal(err)
	}
	for _, sort := range []resource.Sort{{Key: "name"}, {Key: "name", Direction: "sideways"}, {Direction: resource.Descending}} {
		if _, err := compiled.List(t.Context(), resource.Query{Sort: sort}); !errors.Is(err, resource.ErrInvalidQuery) {
			t.Errorf("List returned %v for %+v, want ErrInvalidQuery", err, sort)
		}
	}
}
