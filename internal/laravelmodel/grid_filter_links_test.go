package laravelmodel_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type filterClaim struct {
	ID       int64
	EntityID int64
	Checked  *bool
}

func claimLinks() (resource.Definition[filterClaim], laravelmodel.Options[filterClaim]) {
	field := fields.Boolean("checked", "Checked", fields.Filterable(), fields.Badges(map[string]resource.Badge{
		"false": {Label: "Pending", Labels: map[string]string{"ru": "К обработке"}, Tone: "neutral"},
		"true":  {Label: "Processed", Tone: "success"},
	}))
	links := &resource.GridFilterLinks{
		Key: "checked", Values: []string{"false", "true"},
		Labels: map[string]map[string]string{"false": {"ru": "Не обработаны"}},
	}
	return resource.Definition[filterClaim]{
		Key: "claims", Title: "Claims", Fields: []resource.Field{field},
		Presentation: resource.Presentation{Grid: &resource.GridPresentation{FilterLinks: links}},
	}, laravelmodel.Options[filterClaim]{
		Scope: func(_ context.Context, q *model.Builder[filterClaim]) *model.Builder[filterClaim] {
			return q.WhereEq("entity_id", 7)
		},
		Authorize: func(context.Context, resource.Operation, *filterClaim) error { return nil },
	}
}

func TestBooleanGridFilterLinkLabels(t *testing.T) {
	t.Parallel()
	def, opts := claimLinks()
	store, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	def.Presentation.Grid.FilterLinks.Labels["false"]["ru"] = "changed"
	def.Fields[0].Badges["false"].Labels["ru"] = "changed"
	returned := store.Definition()
	returned.Presentation.Grid.FilterLinks.Labels["false"]["ru"] = "removed"
	delete(returned.Presentation.Grid.FilterLinks.Labels, "false")
	returned.Fields[0].Badges["false"].Labels["ru"] = "removed"
	got := store.Definition()
	if got.Fields[0].Badges["false"].Labels["ru"] != "К обработке" {
		t.Fatal("link labels or external changes affected the field's badge")
	}
	data, err := json.Marshal(got.Presentation.Grid.FilterLinks)
	const want = `{"key":"checked","values":["false","true"],"labels":{"false":{"ru":"Не обработаны"}}}`
	if err != nil || string(data) != want {
		t.Fatalf("filter links = %s, %v", data, err)
	}
	def.Presentation.Grid.FilterLinks = &resource.GridFilterLinks{Key: "checked", Values: []string{"true"}}
	delete(def.Fields[0].Badges, "false")
	store, err = laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	data, err = json.Marshal(store.Definition().Presentation.Grid.FilterLinks)
	if err != nil || string(data) != `{"key":"checked","values":["true"]}` {
		t.Fatalf("unexpected link overrides: %s, %v", data, err)
	}
}

func TestBooleanGridFilterLinkValidation(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(*resource.Field, *resource.GridFilterLinks){
		"hidden":        func(f *resource.Field, _ *resource.GridFilterLinks) { f.HideOnIndex = true },
		"unreadable":    func(f *resource.Field, _ *resource.GridFilterLinks) { f.Read = false },
		"unfiltered":    func(f *resource.Field, _ *resource.GridFilterLinks) { f.Filter = false },
		"empty":         func(_ *resource.Field, l *resource.GridFilterLinks) { l.Values = nil },
		"duplicate":     func(_ *resource.Field, l *resource.GridFilterLinks) { l.Values[1] = "false" },
		"invalid link":  func(_ *resource.Field, l *resource.GridFilterLinks) { l.Values[1] = "1" },
		"missing badge": func(f *resource.Field, _ *resource.GridFilterLinks) { delete(f.Badges, "false") },
		"invalid badge": func(f *resource.Field, _ *resource.GridFilterLinks) { f.Badges["0"] = f.Badges["false"] },
		"missing text": func(f *resource.Field, _ *resource.GridFilterLinks) {
			f.Badges["true"] = resource.Badge{Label: " ", Tone: "neutral"}
		},
		"formatted value": func(f *resource.Field, _ *resource.GridFilterLinks) {
			fields.DisplayUsing(func(filterClaim) string { return "false" })(f)
		},
		"blank badge translation": func(f *resource.Field, _ *resource.GridFilterLinks) {
			f.Badges["false"].Labels["ru"] = " "
		},
		"blank badge language": func(f *resource.Field, _ *resource.GridFilterLinks) {
			f.Badges["false"].Labels[" "] = "Pending"
		},
		"invalid tone": func(f *resource.Field, _ *resource.GridFilterLinks) {
			f.Badges["true"] = resource.Badge{Label: "Processed", Tone: "custom"}
		},
		"unlisted value":       func(_ *resource.Field, l *resource.GridFilterLinks) { l.Values = []string{"true"} },
		"missing translations": func(_ *resource.Field, l *resource.GridFilterLinks) { l.Labels["true"] = nil },
		"empty language":       func(_ *resource.Field, l *resource.GridFilterLinks) { l.Labels["false"][" "] = "Pending" },
		"empty translation":    func(_ *resource.Field, l *resource.GridFilterLinks) { l.Labels["false"]["ru"] = " " },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			def, opts := claimLinks()
			change(&def.Fields[0], def.Presentation.Grid.FilterLinks)
			if _, err := laravelmodel.Compile(def, opts); err == nil {
				t.Fatal("invalid filter links accepted")
			}
		})
	}
	def, opts := claimLinks()
	opts.Filters = []crud.Option[filterClaim]{crud.ExcludeFilters[filterClaim]("checked")}
	if _, err := laravelmodel.Compile(def, opts); err == nil {
		t.Fatal("links accepted for an excluded field filter")
	}
}

func TestBooleanGridFilterLinksRetainExactFiltering(t *testing.T) {
	t.Parallel()
	ctx := relationDB(t).Context(t.Context())
	const create = "CREATE TABLE filter_claims (id INTEGER PRIMARY KEY, entity_id INTEGER, checked BOOLEAN)"
	if _, err := db.Exec(ctx, create); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "INSERT INTO filter_claims VALUES (1,7,false),(2,7,true),(3,7,NULL),(4,8,false)"); err != nil {
		t.Fatal(err)
	}
	def, opts := claimLinks()
	store, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	check := func(filters map[string]string, want string) {
		t.Helper()
		page, err := store.List(ctx, resource.Query{Filters: filters})
		if err != nil {
			t.Fatal(err)
		}
		got := make(map[string]any)
		for _, row := range page.Records {
			value, ok := row.Values["checked"]
			if !ok {
				t.Fatal("checked value missing")
			}
			got[row.ID] = value
		}
		data, err := json.Marshal(got)
		if err != nil || string(data) != want {
			t.Errorf("filters %v returned %s, %v, want %s", filters, data, err, want)
		}
	}
	check(nil, `{"1":false,"2":true,"3":null}`)
	for _, value := range []string{"false", "0", "F", "False"} {
		check(map[string]string{"checked": value}, `{"1":false}`)
	}
	for _, value := range []string{"true", "1", "T", "True"} {
		check(map[string]string{"checked": value}, `{"2":true}`)
	}
	for _, value := range []string{"", "unknown"} {
		query := resource.Query{Filters: map[string]string{"checked": value}}
		if _, err := store.List(ctx, query); !errors.Is(err, resource.ErrInvalidQuery) {
			t.Errorf("checked=%q returned %v, want ErrInvalidQuery", value, err)
		}
	}
}
