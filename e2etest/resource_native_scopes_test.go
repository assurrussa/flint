package e2etest_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"testing"

	excel "github.com/assurrussa/laravel-go-excel"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/operations"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func nativeScopeRegistration(defaults map[string]string, filters ...crud.Filter[listEntry]) flint.Registration {
	return flint.Model(flint.Resource[listEntry]{
		Key: "entries", Title: "Entries", DirectView: true,
		Fields: []flint.Field{fields.Text("name", "Name", fields.Filterable())},

		Scope: crud.ModelScope(func(q *model.Builder[listEntry]) *model.Builder[listEntry] {
			return q.WhereEq("team", "staff")
		}),
		Authorize:      func(context.Context, resource.Operation, *listEntry) error { return nil },
		Filters:        []crud.Option[listEntry]{crud.ExcludeFilters[listEntry]("name"), crud.WithFilters(filters...)},
		DefaultFilters: defaults,
		Export: operations.Export[listEntry]().Fields("name").Formats(excel.CSV).
			Authorize(func(context.Context) error { return nil }),
	},
	)
}

func TestModelScopeOnBusinessConnection(t *testing.T) {
	t.Parallel()
	business, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(t.TempDir(), "business.sqlite")}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = business.Close() })
	reg := func(key string, scope func(*model.Builder[listEntry]) *model.Builder[listEntry]) flint.Registration {
		return flint.Model(flint.Resource[listEntry]{
			Key: key, Title: "Entries", DirectView: true,
			Fields: []flint.Field{fields.Text("name", "Name", fields.Filterable())},

			Connection: business,
			Scope:      crud.ModelScope(scope),
			Authorize:  func(context.Context, resource.Operation, *listEntry) error { return nil },
		},
		)
	}
	assertStartupError(t, flint.New(panelConfig(), flint.CRUD(reg("missing", nil))), "requires a scope")
	panel := flint.New(panelConfig(), flint.CRUD(
		reg("entries", func(q *model.Builder[listEntry]) *model.Builder[listEntry] {
			return q.WhereEq("team", "staff").OrWhereEq("team", "public")
		}),
		reg("none", func(*model.Builder[listEntry]) *model.Builder[listEntry] { return nil }),
	))
	app := laraveltest.New(t, appearanceAppOptions(t, panel, "fixture_"))
	execConnectionFixture(t, business.Context(t.Context()),
		"CREATE TABLE list_entries (id INTEGER PRIMARY KEY, team TEXT, city INTEGER, name TEXT, active BOOLEAN)",
		"INSERT INTO list_entries VALUES (1,'staff',0,'local',true),(2,'public',0,'featured',true),(3,'other',0,'featured',true)")
	app.Get("/admin/entries?filter.name=featured").AssertOK().AssertProp("total", 1).AssertProp("rows.0.id", "2")
	app.Get("/admin/entries/3/view").AssertStatus(http.StatusNotFound)
	app.Get("/admin/none").AssertOK().AssertProp("total", 0)
}

func showcaseEntries(q *model.Builder[listEntry]) *model.Builder[listEntry] {
	// Only conditions belong to a list filter. Preserve Flint's order and pagination.
	return q.WhereEq("active", true).OrWhereEq("name", "featured").OrderByDesc("id").Limit(1)
}

func TestNativeScopeFiltersStayInsideTheTeam(t *testing.T) {
	t.Parallel()
	const city crud.Key[int64] = "city"
	actor := flint.Principal{Namespace: "staff", Subject: "42"}
	cfg := flint.Config{
		BasePath:         "/office",
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) { return actor, true, nil },
		Authorize:        func(context.Context, flint.Principal) error { return nil },
	}
	calls := 0
	byCity := func(id int64) func(*model.Builder[listEntry]) *model.Builder[listEntry] {
		calls++
		if id < 0 {
			return nil
		}
		return func(q *model.Builder[listEntry]) *model.Builder[listEntry] {
			return q.WhereEq("city", id)
		}
	}
	reg := nativeScopeRegistration(
		map[string]string{"showcase": "true", "legacy": "true", "disabled": "false"},
		crud.ScopeValue(city, "City", byCity),
		crud.ScopeToggle("showcase", "Showcase", showcaseEntries),
		crud.Toggle("legacy", "Include drafts", func(q *model.Builder[listEntry], include bool) *model.Builder[listEntry] {
			return q.WhereEqIf(!include, "active", true)
		}),
		crud.ScopeToggle("disabled", "Second scope", showcaseEntries),
	)
	panel := flint.New(cfg, flint.CRUD(reg))
	app := laraveltest.New(t, appearanceAppOptions(t, panel, "fixture_"))
	execConnectionFixture(t, app.Context(),
		"CREATE TABLE list_entries (id INTEGER PRIMARY KEY, team TEXT, city INTEGER, name TEXT, active BOOLEAN)",
		"INSERT INTO list_entries VALUES (1,'staff',0,'local',true),(2,'staff',0,'featured',false),"+
			"(3,'staff',0,'draft',false),(4,'other',0,'featured',false),(5,'staff',2,'featured',false)")
	const path = "/office/entries"
	for _, query := range []string{"city=north", "city=0&filter.city=2", "city=0&filter.showcase=no", "city=0&filter.name=x"} {
		app.Get(path + "?filter." + query).AssertStatus(http.StatusBadRequest)
	}
	if calls != 0 {
		t.Fatalf("invalid filters ran the factory %d times", calls)
	}
	app.Get(path).AssertOK().AssertProp("total", 3).
		AssertProp("resource.filters.1.key", "showcase").AssertProp("resource.filters.1.defaultChecked", true).
		AssertPropMissing("resource.filters.2.defaultChecked").AssertPropMissing("resource.filters.3.defaultChecked").
		AssertPropMissing("filters.showcase")
	app.Get(path+"?filter.city=0&filter.showcase=true").AssertOK().AssertProp("total", 2).
		AssertProp("rows.0.values.name", "local").AssertProp("rows.1.values.name", "featured")
	app.Get(path+"?filter.city=0&filter.showcase=false").AssertOK().AssertProp("total", 3).
		AssertProp("resource.filters.1.defaultChecked", true).AssertProp("filters.showcase", "false")
	app.Get(path+"?filter.showcase=false&filter.legacy=false").AssertOK().AssertProp("total", 1)
	app.Get(path+"?filter.city=0&filter.showcase=").AssertOK().AssertProp("total", 2)
	app.Get(path+"?filter.city=-1").AssertOK().AssertProp("total", 0)
	app.Get(path + "/4/view?filter.city=0&filter.showcase=true").AssertStatus(http.StatusNotFound)

	ctx := flint.WithPrincipal(app.Context(), actor)
	if _, err := panel.Records().Read(ctx, "entries", "4"); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("other team detail: %v", err)
	}
	file, err := panel.Records().Export(ctx, "entries", operations.ExportRequest{
		Format: excel.CSV, Filters: map[string]string{"city": "0", "showcase": "true"},
	})
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(file)
	if closeErr := file.Close(); err != nil || closeErr != nil || string(body) != "name\nlocal\nfeatured\n" {
		t.Fatalf("scoped CSV %q: %v, %v", body, err, closeErr)
	}
}

func TestNativeScopeRegistrationErrors(t *testing.T) {
	t.Parallel()
	valid := crud.ScopeToggle("showcase", "Showcase", showcaseEntries)
	for _, filter := range []crud.Filter[listEntry]{
		crud.ScopeValue[listEntry, int64]("city", "City", nil),
		crud.ScopeToggle[listEntry]("only_active", "Active", nil),
	} {
		panel := flint.New(panelConfig(), flint.CRUD(nativeScopeRegistration(nil, valid, filter)))
		assertStartupError(t, panel, "requires a label and condition")
	}
	panel := flint.New(panelConfig(), flint.CRUD(nativeScopeRegistration(nil, valid, valid)))
	assertStartupError(t, panel, "duplicate filter key")
	invalid := nativeScopeRegistration(map[string]string{"showcase": "sometimes"}, valid)
	assertStartupError(t, flint.New(panelConfig(), flint.CRUD(invalid)), "invalid default filter")
}
