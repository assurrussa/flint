package e2etest_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	excel "github.com/assurrussa/laravel-go-excel"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/operations"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type listEntry struct {
	ID     int64
	Team   string
	City   int64
	Name   string
	Active bool
}

func (listEntry) TableName() string { return "list_entries" }

func listEntryRegistration(
	defaults map[string]string, scope func(context.Context, map[string]string) (crud.Predicate[listEntry], error),
) flint.Registration {
	return flint.Model(flint.Resource[listEntry]{
		Key: "entries", Title: "Entries", DirectView: true,
		Fields: []flint.Field{
			fields.Text("name", "Name", fields.Filterable(), fields.Searchable()),
			fields.Integer("city", "City"),
		},

		Scope: func(_ context.Context, q *model.Builder[listEntry]) *model.Builder[listEntry] {
			return q.WhereEq("team", "staff")
		},
		Authorize:      func(context.Context, resource.Operation, *listEntry) error { return nil },
		Filters:        []crud.Option[listEntry]{crud.WithFilters(crud.Exact[listEntry]("city"))},
		DefaultFilters: defaults,
		ListScope:      scope,
		TitleAction: func(_ context.Context, list resource.ListContext) (resource.ListTitleAction, error) {
			return resource.ListTitleAction{Label: list.Filters["city"] + ":" + list.Filters[resource.Search]}, nil
		},
		Export: operations.Export[listEntry]().Fields("name").Formats(excel.CSV).Authorize(func(context.Context) error { return nil }),
	},
	)
}

func TestResourceListScope(t *testing.T) {
	t.Parallel()
	actor := flint.Principal{Namespace: "staff", Subject: "42"}
	cfg := flint.Config{
		BasePath:         "/office",
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) { return actor, true, nil },
		Authorize:        func(context.Context, flint.Principal) error { return nil },
	}
	defaults := map[string]string{"city": "1"}
	calls := 0
	scope := func(ctx context.Context, values map[string]string) (crud.Predicate[listEntry], error) {
		calls++
		if principal, _ := flint.PrincipalFrom(ctx); principal.Subject != actor.Subject {
			return nil, resource.ErrForbidden
		}
		if values["city"] == "3" {
			return nil, resource.ErrForbidden
		}
		values["city"] = "mutated"
		if _, search := values[resource.Search]; search {
			return nil, nil //nolint:nilnil // A nil predicate keeps all rows in the authorized search.
		}
		return func(q *model.Builder[listEntry]) *model.Builder[listEntry] {
			return q.WhereEq("active", true).OrWhereEq("name", "outside")
		}, nil
	}
	reg := listEntryRegistration(defaults, scope)
	defaults["city"] = "3"
	panel := flint.New(cfg, flint.CRUD(reg))
	app := laraveltest.New(t, appearanceAppOptions(t, panel, "fixture_"))
	execConnectionFixture(t, app.Context(),
		"CREATE TABLE list_entries (id INTEGER PRIMARY KEY, team TEXT, city INTEGER, name TEXT, active BOOLEAN)",
		"INSERT INTO list_entries VALUES (1,'staff',1,'local',true),(2,'staff',2,'remote',true),"+
			"(3,'staff',1,'inactive',false),(4,'other',1,'outside',false),(5,'staff',2,'',true)")
	const path = "/office/entries"
	app.Get(path+"?filter.search=+++").AssertOK().AssertProp("titleAction.label", "1:").AssertProp("total", 1).
		AssertProp("rows.0.values.name", "local").AssertPropMissing("filters.city")
	app.Get(path+"?filter.city=2").AssertOK().AssertProp("total", 2).AssertProp("filters.city", "2")
	ctx := flint.WithPrincipal(app.Context(), actor)
	if n, err := panel.Records().Count(ctx, "entries"); err != nil || n != 1 {
		t.Fatalf("default count = %d, %v", n, err)
	}
	for _, tc := range []struct {
		filters map[string]string
		name    string
	}{
		{nil, "local"},
		{map[string]string{"city": ""}, "local"},
		{map[string]string{"city": "2", "name": "remote"}, "remote"},
		{map[string]string{"city": "2", "name": ""}, ""},
		{map[string]string{resource.Search: " inactive "}, "inactive"},
	} {
		query := resource.Query{Filters: tc.filters}
		page, err := panel.Records().List(ctx, "entries", query)
		if err != nil || len(page.Records) != 1 || page.Records[0].Values["name"] != tc.name || tc.filters["city"] == "mutated" {
			t.Fatalf("list %v = %+v, %v", tc.filters, page, err)
		}
	}
	assertScopedListExport(t, ctx, panel)
	assertScopedListDetails(t, ctx, panel, app)
	before := calls
	for _, filters := range []map[string]string{{"unknown": "x"}, {"city": "bad"}, {resource.Search: strings.Repeat(" ", 1025)}} {
		_, err := panel.Records().List(ctx, "entries", resource.Query{Filters: filters})
		if !errors.Is(err, resource.ErrInvalidQuery) || calls != before {
			t.Fatalf("invalid input reached list scope: %v, %v", filters, err)
		}
	}
	denied := resource.Query{Filters: map[string]string{"city": "3"}}
	if _, err := panel.Records().List(ctx, "entries", denied); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("list scope error = %v", err)
	}
}

func assertScopedListDetails(t *testing.T, ctx context.Context, panel *flint.Panel, app *laraveltest.Client) {
	t.Helper()
	// The selected city and the search-only result are outside the default
	// list. A link to either record must still enforce the original team.
	for id, want := range map[string]string{"2": "remote", "3": "inactive"} {
		detail, err := panel.Records().Read(ctx, "entries", id)
		if err != nil || detail.Values["name"] != want {
			t.Fatalf("detail %s = %+v, %v", id, detail, err)
		}
		app.Get("/office/entries/"+id+"/view").AssertOK().AssertProp("openRecord.values.name", want)
	}
	if _, err := panel.Records().Read(ctx, "entries", "4"); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("other team detail = %v", err)
	}
	app.Get("/office/entries/4/view").AssertStatus(http.StatusNotFound)
	// The record is readable, but /view must also authorize its background list.
	app.Get("/office/entries/2/view?filter.city=3").AssertStatus(http.StatusForbidden)
}

func assertScopedListExport(t *testing.T, ctx context.Context, panel *flint.Panel) {
	t.Helper()
	for city, want := range map[string]string{"": "local", "2": "remote"} {
		filters := map[string]string{}
		if city != "" {
			filters["city"] = city
			filters["name"] = want
		}
		file, err := panel.Records().Export(ctx, "entries", operations.ExportRequest{Format: excel.CSV, Filters: filters})
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(file)
		if closeErr := file.Close(); closeErr != nil || err != nil || string(body) != "name\n"+want+"\n" {
			t.Fatalf("csv %q: %v, %v", body, err, closeErr)
		}
	}
}

func TestResourceListScopeRejectsInvalidDefaults(t *testing.T) {
	t.Parallel()
	for _, defaults := range []map[string]string{
		{"unknown": "1"}, {"city": ""}, {"city": "north"}, {"name": strings.Repeat("x", 1025)}, {resource.Search: " "},
	} {
		panel := flint.New(panelConfig(), flint.CRUD(listEntryRegistration(defaults, nil)))
		assertStartupError(t, panel, "invalid default filter")
	}
}
