package laravel_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	laravelgo "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/datagrid"
	gridmodel "github.com/assurrussa/flint/datagrid/laravel"
)

type gridProduct struct {
	ID     int64
	Tenant string
	Name   string
	Status string
}

func TestModelSourceScopesBeforeFilteringAndPaging(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	for _, fixture := range []struct {
		name, env string
		driver    db.Driver
	}{
		{"sqlite", "", sqlite.Driver},
		{"postgres", "FLINT_TEST_GRID_POSTGRES_URL", postgres.Driver},
		{"mysql", "FLINT_TEST_GRID_MYSQL_URL", mysql.Driver},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			dsn := "sqlite:" + filepath.Join(t.TempDir(), "grid.sqlite")
			if fixture.env != "" {
				dsn = os.Getenv(fixture.env)
				if dsn == "" {
					t.Skip("Set " + fixture.env + " to a disposable database.")
				}
			}
			checkModelSource(t, dsn, fixture.driver)
		})
	}
}

func checkModelSource(t *testing.T, dsn string, driver db.Driver) {
	t.Helper()
	ctx := laraveltest.New(t, laravelgo.Options{Drivers: []db.Driver{driver}}, laraveltest.Env(
		map[string]string{"DATABASE_URL": dsn},
	)).Context()
	const table = "grid_products"
	if err := schema.Create(ctx, table, func(columns *schema.Blueprint) {
		columns.ID()
		columns.String("tenant")
		columns.String("name")
		columns.String("status")
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := schema.Drop(context.WithoutCancel(ctx), table); err != nil {
			t.Error(err)
		}
	})
	for _, row := range []gridProduct{
		{Tenant: "allowed", Name: "Alpha", Status: "visible"},
		{Tenant: "also-allowed", Name: "Alpha", Status: "visible"},
		{Tenant: "allowed", Name: "Beta", Status: "visible"},
		{Tenant: "allowed", Name: "Alpha", Status: "hidden"},
		{Tenant: "other", Name: "Alpha", Status: "visible"},
	} {
		if err := db.Table(table).Insert(ctx, db.Values{"tenant": row.Tenant, "name": row.Name, "status": row.Status}); err != nil {
			t.Fatal(err)
		}
	}
	sortColumns := map[string]string{"product": "name"}
	source, err := gridmodel.Model(gridmodel.Options[gridProduct]{
		Key: "id", SearchColumns: []string{"name", "status"}, SortColumns: sortColumns,
		FilterColumns: map[string]string{"state": "status"},
		Scope: func(_ context.Context, q *model.Builder[gridProduct]) (*model.Builder[gridProduct], error) {
			return q.WhereEq("tenant", "allowed").OrWhereEq("tenant", "also-allowed"), nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	sortColumns["unexpected"] = "tenant" // The registered allowlist is immutable.
	q := datagrid.Query{
		Page: 2, PageSize: 1, Search: "ALPHA", Sort: "product", Desc: true,
		Filters: map[string]string{"state": "visible"},
	}
	result, err := source(ctx, q)
	if err != nil || result.Total != 2 || result.Page != 2 || len(result.Rows) != 1 || result.Rows[0].Tenant != "also-allowed" {
		t.Fatalf("unexpected model result: %+v, %v", result, err)
	}
	checkNavigation(t, ctx, source, q)
	checkEffectiveScope(t, ctx)
	q.Sort = "unexpected"
	if _, err := source(ctx, q); !errors.Is(err, gridmodel.ErrInvalidQuery) {
		t.Fatalf("unregistered sort should be rejected, got %v", err)
	}
}

func checkNavigation(t *testing.T, ctx context.Context, source datagrid.Source[gridProduct], q datagrid.Query) {
	t.Helper()
	q.Strategy = datagrid.Simple
	q.Page = 1
	first, err := source(ctx, q)
	if err != nil || first.Total != -1 || !first.Navigation.Next || first.Navigation.Previous ||
		len(first.Rows) != 1 || first.Rows[0].Tenant != "allowed" {
		t.Fatalf("simple first: %+v, %v", first, err)
	}
	q.Page++
	second, err := source(ctx, q)
	if err != nil || second.Total != -1 || second.Navigation.Next || !second.Navigation.Previous ||
		len(second.Rows) != 1 || second.Rows[0].Tenant != "also-allowed" {
		t.Fatalf("simple second: %+v, %v", second, err)
	}

	q.Strategy, q.Page = datagrid.Cursor, 0
	first, err = source(ctx, q)
	if err != nil || first.Total != -1 || first.Navigation.NextCursor == "" || first.Navigation.PreviousCursor != "" ||
		len(first.Rows) != 1 || first.Rows[0].Tenant != "allowed" {
		t.Fatalf("cursor first: %+v, %v", first, err)
	}
	q.Cursor = first.Navigation.NextCursor
	second, err = source(ctx, q)
	if err != nil || second.Navigation.NextCursor != "" || second.Navigation.PreviousCursor == "" ||
		len(second.Rows) != 1 || second.Rows[0].Tenant != "also-allowed" {
		t.Fatalf("cursor second: %+v, %v", second, err)
	}
	q.Cursor = second.Navigation.PreviousCursor
	previous, err := source(ctx, q)
	if err != nil || len(previous.Rows) != 1 || previous.Rows[0].Tenant != "allowed" {
		t.Fatalf("cursor previous: %+v, %v", previous, err)
	}
	checkExhaustedCursor(t, ctx, source, q, first.Navigation.NextCursor)

	q.Cursor = "not-a-cursor"
	if _, err := source(ctx, q); !errors.Is(err, gridmodel.ErrInvalidQuery) {
		t.Fatalf("invalid cursor: %v", err)
	}
}

func checkExhaustedCursor(
	t *testing.T, ctx context.Context, source datagrid.Source[gridProduct], q datagrid.Query, cursor string,
) {
	t.Helper()
	q.Cursor = cursor
	q.Filters = map[string]string{"state": "no-such-status"}
	empty, err := source(ctx, q)
	if err != nil || len(empty.Rows) != 0 || !empty.Navigation.Restart || empty.Navigation.Next || empty.Navigation.Previous {
		t.Fatalf("empty cursor can restart at first page: %+v, %v", empty, err)
	}
}

func TestModelRequiresExplicitScope(t *testing.T) {
	if _, err := gridmodel.Model(gridmodel.Options[gridProduct]{Key: "id"}); !errors.Is(err, gridmodel.ErrInvalidOptions) {
		t.Fatalf("a missing scope must not enable a model source: %v", err)
	}
}

func checkEffectiveScope(t *testing.T, ctx context.Context) {
	t.Helper()
	for _, scope := range []func(*model.Builder[gridProduct]) *model.Builder[gridProduct]{
		func(q *model.Builder[gridProduct]) *model.Builder[gridProduct] { return q },
		func(q *model.Builder[gridProduct]) *model.Builder[gridProduct] { return q.OrderBy("name") },
		func(q *model.Builder[gridProduct]) *model.Builder[gridProduct] {
			return q.WhereEq("tenant", "allowed").Limit(1)
		},
		func(q *model.Builder[gridProduct]) *model.Builder[gridProduct] {
			return q.WhereEq("tenant", "allowed").LimitPer("status")
		},
	} {
		load, err := gridmodel.Model(gridmodel.Options[gridProduct]{
			Key: "id", Scope: func(_ context.Context, q *model.Builder[gridProduct]) (*model.Builder[gridProduct], error) {
				return scope(q), nil
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		if page, err := load(ctx, datagrid.Query{}); !errors.Is(err, gridmodel.ErrInvalidOptions) || len(page.Rows) != 0 {
			t.Fatalf("an empty scope must fail closed: %+v, %v", page, err)
		}
	}
	load, err := gridmodel.Model(gridmodel.Options[gridProduct]{
		Key: "id", Scope: func(_ context.Context, q *model.Builder[gridProduct]) (*model.Builder[gridProduct], error) {
			return gridmodel.AllRows(q), nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if page, err := load(ctx, datagrid.Query{}); err != nil || page.Total != 5 {
		t.Fatalf("explicit all-row predicate should work: %+v, %v", page, err)
	}
}

func TestModelRejectsUnknownLaravelColumnsAtRegistration(t *testing.T) {
	for _, options := range []gridmodel.Options[gridProduct]{
		{Key: "typo"},
		{Key: "id", SearchColumns: []string{"typo"}},
		{Key: "id", SortColumns: map[string]string{"name": "typo"}},
		{Key: "id", FilterColumns: map[string]string{"status": "typo"}},
	} {
		options.Scope = func(_ context.Context, q *model.Builder[gridProduct]) (*model.Builder[gridProduct], error) {
			return gridmodel.AllRows(q), nil
		}
		if source, err := gridmodel.Model(options); source != nil || !errors.Is(err, gridmodel.ErrInvalidOptions) {
			t.Fatalf("invalid Laravel mapping accepted: %+v, err=%v", options, err)
		}
	}
}

func TestModelSourcePreservesScopeConnection(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	newDB := func(label string, count int) (context.Context, *db.DB) {
		t.Helper()
		dsn := "sqlite:" + filepath.Join(t.TempDir(), "tenant.sqlite")
		ctx := laraveltest.New(t, laravelgo.Options{Drivers: []db.Driver{sqlite.Driver}}, laraveltest.Env(
			map[string]string{"DATABASE_URL": dsn},
		)).Context()
		if err := schema.Create(ctx, "grid_products", func(columns *schema.Blueprint) {
			columns.ID()
			columns.String("tenant")
			columns.String("name")
			columns.String("status")
		}); err != nil {
			t.Fatal(err)
		}
		values := db.Values{"tenant": "same-key", "name": label, "status": "visible"}
		for range count {
			if err := db.Table("grid_products").Insert(ctx, values); err != nil {
				t.Fatal(err)
			}
		}
		return ctx, db.From(ctx)
	}
	ctx, _ := newDB("Different database fixture", 2)
	_, tenant := newDB("Selected database fixture", 1)
	load, err := gridmodel.Model(gridmodel.Options[gridProduct]{
		Key: "id",
		Scope: func(_ context.Context, q *model.Builder[gridProduct]) (*model.Builder[gridProduct], error) {
			return q.On(tenant).WhereEq("tenant", "same-key"), nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, request := range []context.Context{ctx, t.Context()} {
		page, err := load(request, datagrid.Query{})
		if err != nil || page.Total != 1 || len(page.Rows) != 1 || page.Rows[0].Name != "Selected database fixture" {
			t.Fatalf("scope lost its tenant connection: %+v, %v", page, err)
		}
	}
}
