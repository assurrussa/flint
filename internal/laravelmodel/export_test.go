package laravelmodel_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	excel "github.com/assurrussa/laravel-go-excel"
	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type exportOrder struct {
	ID        int64
	Org       string
	Status    string
	Total     int64
	Secret    string
	Revision  int64
	DeletedAt *time.Time
}

func (exportOrder) TableName() string { return "export_orders" }

func orderExport() *laravelmodel.ExportOptions[exportOrder] {
	return new(laravelmodel.ExportOptions[exportOrder]).
		Fields("id", "status", "total").Formats(excel.CSV, excel.XLSX)
}

func exportDefinition() (resource.Definition[exportOrder], laravelmodel.Options[exportOrder]) {
	return resource.Definition[exportOrder]{
		Key: "orders", Title: "Orders", SoftDelete: true,
		Pagination:  datagrid.Pagination{DefaultSize: 1},
		Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{
			fields.Integer("id", "ID"),
			fields.Text("status", "Status", fields.Filterable(), fields.Searchable()),
			fields.Integer("total", "Total", fields.Sortable(), fields.Currency("RUB")),
			fields.Text("secret", "Secret", fields.HideOnIndex()),
			fields.Text("org", "Company", fields.DisplayUsing(func(exportOrder) string { return "***" })),
		},
	}, laravelmodel.Options[exportOrder]{
		Export: orderExport(),
		Scope: func(_ context.Context, q *model.Builder[exportOrder]) *model.Builder[exportOrder] {
			return q.WhereNe("status", "hidden")
		},
		Authorize: func(_ context.Context, op resource.Operation, _ *exportOrder) error {
			if op == resource.List || op == resource.Export {
				return nil
			}
			return resource.ErrForbidden
		},
	}
}

func TestExportHonorsResourcePolicy(t *testing.T) {
	t.Parallel()
	def, opts := exportDefinition()
	opts.Export.Authorize(func(context.Context) error { return nil })
	opts.Authorize = func(_ context.Context, op resource.Operation, row *exportOrder) error {
		if row != nil {
			t.Fatal("collection policy received a record")
		}
		if op == resource.List {
			return nil
		}
		return resource.ErrForbidden
	}
	compiled, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	c := asCap[laravelmodel.Exportable](t, compiled)
	global := exportGrants{"resource.orders.list": {{}}, "resource.orders.export": {{}}}
	for _, ctx := range []context.Context{t.Context(), accesscheck.Bind(t.Context(), global)} {
		if _, err := c.AuthorizeExport(ctx); !errors.Is(err, resource.ErrForbidden) {
			t.Fatalf("ignored resource export denial: %v", err)
		}
	}
}

func TestExportRequiresExplicitProjectionAndGrant(t *testing.T) {
	t.Parallel()
	def, opts := exportDefinition()
	for _, invalid := range []*laravelmodel.ExportOptions[exportOrder]{
		orderExport().Fields(), orderExport().Fields("unknown"), orderExport().Fields("id", "id"),
		orderExport().Fields("secret"), orderExport().Fields("org"), orderExport().Formats(),
		orderExport().Formats("html"), orderExport().Formats(excel.CSV, excel.CSV),
		orderExport().Limits(0, 100), orderExport().Limits(5, -1),
	} {
		opts.Export = invalid
		if _, err := laravelmodel.Compile(def, opts); err == nil {
			t.Fatalf("accepted invalid export %+v", invalid)
		}
	}
	opts.Export = orderExport()
	compiled, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	c := asCap[laravelmodel.Exportable](t, compiled)
	opts.Export.Formats("html")
	c.ExportFormats()[1] = "html"
	opts.Export.Fields("secret")
	c.ExportFields()[0] = "secret"
	if !slices.Equal(c.ExportFields(), []string{"id", "status", "total"}) || c.ExportMaxSelected() != 500 {
		t.Fatal("export field declaration or selection limit changed after compilation")
	}
	if !slices.Equal(c.ExportFormats(), []excel.Format{excel.CSV, excel.XLSX}) {
		t.Fatal("export declarations changed after compilation")
	}
	if rows, size := c.ExportLimits(); rows != 100_000 || size != 32<<20 {
		t.Fatalf("wrong default limits %d rows, %d bytes", rows, size)
	}
	if _, err := c.AuthorizeExport(t.Context()); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("exposed a download without Access or policy: %v", err)
	}
	global := exportGrants{"resource.orders.list": {{}}, "resource.orders.export": {{}}}
	if scope, err := c.AuthorizeExport(accesscheck.Bind(t.Context(), global)); err != nil || scope != "" {
		t.Fatalf("global access: %q, %v", scope, err)
	}
	opts.Export = orderExport().Limits(3, 256).Authorize(func(context.Context) error { return nil })
	compiled, err = laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	c = asCap[laravelmodel.Exportable](t, compiled)
	if rows, size := c.ExportLimits(); rows != 3 || size != 256 || c.ExportMaxSelected() != 3 {
		t.Fatalf("wrong custom limits %d rows, %d bytes", rows, size)
	}
	over := laravelmodel.ExportSelection{RecordIDs: []string{"1", "2", "3", "4"}}
	_, err = c.Export(t.Context(), resource.Query{}, over, excel.CSV, "", io.Discard, 3)
	if !errors.Is(err, laravelmodel.ErrExportLimit) {
		t.Fatalf("ignored lower selection cap: %v", err)
	}
	if scope, err := c.AuthorizeExport(t.Context()); err != nil || scope != "" {
		t.Fatalf("host policy: %q, %v", scope, err)
	}
}

func TestExportRejectsInvalidSelection(t *testing.T) {
	t.Parallel()
	def, opts := exportDefinition()
	compiled, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	c := asCap[laravelmodel.Exportable](t, compiled)
	for _, selection := range []laravelmodel.ExportSelection{
		{Fields: []string{}},
		{Fields: []string{"secret"}},
		{Fields: []string{"total", "total"}},
		{Fields: []string{"id", "status", "total", "secret"}},
		{Fields: []string{"ID"}},
		{RecordIDs: []string{}},
		{RecordIDs: []string{"1", "1"}},
		{RecordIDs: []string{""}},
		{RecordIDs: []string{"01"}},
		{RecordIDs: []string{"9223372036854775808"}},
		{RecordIDs: []string{"1'"}},
	} {
		_, err := c.Export(t.Context(), resource.Query{}, selection, excel.CSV, "", io.Discard, 500)
		if !errors.Is(err, resource.ErrInvalidQuery) {
			t.Errorf("expected invalid selection %+v, got %v", selection, err)
		}
	}
}

type exportGrants map[string][]rbac.ScopeRef

func (g exportGrants) Grants(_ context.Context, key string) ([]rbac.ScopeRef, error) {
	return g[key], nil
}

func (g exportGrants) Check(_ context.Context, key string, scopes ...rbac.ScopeRef) error {
	for _, grant := range g[key] {
		if grant.Global() || slices.Contains(scopes, grant) {
			return nil
		}
	}
	return resource.ErrForbidden
}

func orgExportOptions(scope string) laravelmodel.Options[exportOrder] {
	_, o := exportDefinition()
	o.Export.Scope(func(context.Context) (string, error) { return scope, nil })
	o.AccessScopes = func(_ context.Context, row exportOrder) ([]rbac.ScopeRef, error) {
		return []rbac.ScopeRef{{Kind: "org", ID: row.Org}, {Kind: "tenant", ID: "root"}}, nil
	}
	o.AccessScopeQuery = func(_ context.Context, grants []rbac.ScopeRef) (*db.Query, error) {
		orgs := make([]string, len(grants))
		for i, g := range grants {
			orgs[i] = g.ID
		}
		return db.Table("export_orders AS allowed").WhereColumn("allowed.id", "=", "export_orders.id").
			WhereIn("allowed.org", orgs), nil
	}
	return o
}

func TestExportIntersectsListAndDownloadAccess(t *testing.T) {
	t.Parallel()
	def, _ := exportDefinition()
	a, b := rbac.ScopeRef{Kind: "org", ID: "a"}, rbac.ScopeRef{Kind: "org", ID: "b"}
	grants := exportGrants{"resource.orders.list": {a, b}, "resource.orders.export": {a}}
	ctx := accesscheck.Bind(t.Context(), grants)
	for _, scope := range []string{"", "bad", "org/b", "unknown/a"} {
		compiled, err := laravelmodel.Compile(def, orgExportOptions(scope))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := asCap[laravelmodel.Exportable](t, compiled).AuthorizeExport(ctx); !errors.Is(err, resource.ErrForbidden) {
			t.Fatalf("accepted scope %q: %v", scope, err)
		}
	}
	opts := orgExportOptions("org/a")
	opts.Export.Scope(nil)
	if _, err := laravelmodel.Compile(def, opts); err == nil {
		t.Fatal("accepted a scoped export without a partition")
	}
	compiled, err := laravelmodel.Compile(def, orgExportOptions("org/a"))
	if err != nil {
		t.Fatal(err)
	}
	c := asCap[laravelmodel.Exportable](t, compiled)
	if scope, err := c.AuthorizeExport(ctx); err != nil || scope != "org/a" {
		t.Fatalf("valid partition: %q, %v", scope, err)
	}
	grants["resource.orders.list"] = []rbac.ScopeRef{b}
	if _, err := c.AuthorizeExport(ctx); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("export without list access: %v", err)
	}
}

func TestExportFilteredOrders(t *testing.T) {
	resourceDatabases(t, checkFilteredOrders)
}

func teamExport(t *testing.T) laravelmodel.Exportable {
	t.Helper()
	c, err := laravelmodel.Compile(resource.Definition[initialTeam]{
		Key: "teams", Title: "Teams", Fields: []resource.Field{fields.Boolean("active", "Active")},
	}, laravelmodel.Options[initialTeam]{
		Scope:     func(_ context.Context, q *model.Builder[initialTeam]) *model.Builder[initialTeam] { return q },
		Authorize: func(context.Context, resource.Operation, *initialTeam) error { return nil },
		Export: new(laravelmodel.ExportOptions[initialTeam]).Fields("active").Formats(excel.CSV).
			Authorize(func(context.Context) error { return nil }),
	})
	if err != nil {
		t.Fatal(err)
	}
	return asCap[laravelmodel.Exportable](t, c)
}

func TestExportMatchesExactStringKeys(t *testing.T) {
	resourceDatabases(t, func(t *testing.T, dsn string, driver db.Driver) {
		t.Helper()
		conn, err := db.Open(db.Config{URL: dsn, MaxConnections: 1}, driver)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		ctx := conn.Context(t.Context())
		key := "VARCHAR(128)"
		if conn.Dialect() == db.SQLite {
			key += " COLLATE NOCASE"
		}
		if _, err := db.Exec(ctx, "CREATE TEMPORARY TABLE initial_teams (id "+key+" PRIMARY KEY, active BOOLEAN)"); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(ctx, "INSERT INTO initial_teams VALUES ('ABC', TRUE), ('XYZ', FALSE)"); err != nil {
			t.Fatal(err)
		}
		c := teamExport(t)
		selection := laravelmodel.ExportSelection{RecordIDs: []string{"abc", "XYZ"}}
		var output bytes.Buffer
		n, err := c.Export(ctx, resource.Query{}, selection, excel.CSV, "", &output, 10)
		if err != nil || n != 1 || output.String() != "active\nFALSE\n" {
			t.Fatalf("expected exact matches even without a key column, got %d rows %q, %v", n, output.String(), err)
		}
	})
}

func TestExportInvalidPostgresUUIDPreservesTransaction(t *testing.T) {
	t.Parallel()
	ctx, id := postgresTeamFixture(t)
	c := teamExport(t)
	check := func(ctx context.Context) error {
		selection := laravelmodel.ExportSelection{RecordIDs: []string{"not-a-uuid"}}
		_, err := c.Export(ctx, resource.Query{}, selection, excel.CSV, "", io.Discard, 10)
		if !errors.Is(err, resource.ErrInvalidQuery) {
			t.Errorf("invalid UUID: %v", err)
		}
		selection.RecordIDs = []string{id}
		n, err := c.Export(ctx, resource.Query{}, selection, excel.CSV, "", io.Discard, 10)
		if err == nil && n != 1 {
			t.Errorf("exported %d rows after an invalid UUID, want 1", n)
		}
		return err
	}
	if err := check(ctx); err != nil {
		t.Fatal(err)
	}
	if err := db.Transaction(ctx, check); err != nil {
		t.Fatal(err)
	}
}

func TestExportPostgresNarrowIDPreservesTransaction(t *testing.T) {
	t.Parallel()
	ctx, _ := postgresTeamFixture(t)
	const create = "CREATE TEMP TABLE export_orders (id INTEGER PRIMARY KEY, org TEXT, status TEXT, " +
		"total BIGINT, secret TEXT, revision BIGINT, deleted_at TIMESTAMP)"
	if _, err := db.Exec(ctx, create); err != nil {
		t.Fatal(err)
	}
	def, opts := exportDefinition()
	opts.Export.Authorize(func(context.Context) error { return nil })
	compiled, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	c := asCap[laravelmodel.Exportable](t, compiled)
	err = db.Transaction(ctx, func(tx context.Context) error {
		selection := laravelmodel.ExportSelection{RecordIDs: []string{"2147483648"}}
		_, err := c.Export(tx, resource.Query{}, selection, excel.CSV, "", io.Discard, 10)
		if !errors.Is(err, resource.ErrInvalidQuery) {
			t.Errorf("overflowing int4: %v", err)
		}
		_, err = db.Table("export_orders").Count(tx)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func checkFilteredOrders(t *testing.T, dsn string, driver db.Driver) {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{driver}}, laraveltest.Env(map[string]string{
		"DATABASE_URL": dsn,
	}))
	ctx := accesscheck.Bind(client.Context(), exportGrants{
		"resource.orders.list":   {{Kind: "org", ID: "a"}, {Kind: "org", ID: "b"}},
		"resource.orders.export": {{Kind: "org", ID: "a"}},
	})
	if err := schema.Create(ctx, "export_orders", func(table *schema.Blueprint) {
		table.ID()
		table.String("org")
		table.String("status")
		table.BigInteger("total")
		table.String("secret")
		table.BigInteger("revision")
		table.SoftDeletes()
	}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	for _, row := range []exportOrder{
		{Org: "a", Total: 150, Status: "complete", Secret: "private"},
		{Org: "a", Total: 200, Status: "complete"},
		{Org: "b", Total: 300, Status: "complete"},
		{Org: "a", Total: 400, Status: "complete", DeletedAt: &now},
		{Org: "a", Total: 500, Status: "hidden"},
		{Org: "a", Total: 200, Status: "complete"},
		{Org: "a", Total: 600, Status: "pending"},
	} {
		if err := model.Create(ctx, &row); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("scoped external read", func(t *testing.T) { checkScopedReadProjection(t, client.Context()) })
	t.Run("scoped count", func(t *testing.T) { checkScopedOrderCount(t, client.Context()) })
	def, _ := exportDefinition()
	opts := orgExportOptions("org/a")
	resolve := opts.AccessScopes
	visited := 0
	opts.AccessScopes = func(ctx context.Context, row exportOrder) ([]rbac.ScopeRef, error) {
		visited++
		return resolve(ctx, row)
	}
	compiled, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	c := asCap[laravelmodel.Exportable](t, compiled)
	scope, err := c.AuthorizeExport(ctx)
	if err != nil {
		t.Fatal(err)
	}
	q := resource.Query{
		Page: 2, PageSize: 1, Sort: resource.Sort{Key: "total", Direction: resource.Descending},
		Filters: map[string]string{"status": "complete"},
	}
	expectOrderCSV(t, ctx, c, q, scope, "id,status,total\n2,complete,200\n6,complete,200\n1,complete,150\n", 3)
	checkOrderSelection(t, ctx, c, q, scope)
	visited = 0
	_, err = c.Export(ctx, q, laravelmodel.ExportSelection{}, excel.CSV, scope, io.Discard, 2)
	if !errors.Is(err, laravelmodel.ErrExportLimit) || visited != 2 {
		t.Fatalf("oversized export projected %d rows, want 2 before limit error, got %v", visited, err)
	}
	q.Filters = map[string]string{"deleted": "true"}
	expectOrderCSV(t, ctx, c, q, scope, "id,status,total\n4,complete,400\n", 1)
	q.Filters = map[string]string{"search": "pend"}
	expectOrderCSV(t, ctx, c, q, scope, "id,status,total\n7,pending,600\n", 1)
	q.Filters = map[string]string{"status": "hidden"}
	expectOrderCSV(t, ctx, c, q, scope, "id,status,total\n", 0)
	q.Filters = map[string]string{"invalid": "true"}
	_, err = c.Export(ctx, q, laravelmodel.ExportSelection{}, excel.CSV, scope, io.Discard, 5)
	if !errors.Is(err, resource.ErrInvalidQuery) {
		t.Fatalf("ignored bad filter: %v", err)
	}
	checkMismatchedExportScope(t, ctx)
	checkExportConnections(t, ctx)
}

func checkOrderSelection(t *testing.T, ctx context.Context, c laravelmodel.Exportable, q resource.Query, scope string) {
	t.Helper()
	check := func(selection laravelmodel.ExportSelection, want string, count int) {
		t.Helper()
		var output bytes.Buffer
		rows, err := c.Export(ctx, q, selection, excel.CSV, scope, &output, 500)
		if err != nil || rows != count || output.String() != want {
			t.Fatalf("got %q (%d rows), %v; want %q", output.String(), rows, err, want)
		}
	}
	// Include another partition, a deleted order, a hidden order, a
	// non-matching status and an unknown ID. Ignore request and page order.
	check(laravelmodel.ExportSelection{
		RecordIDs: []string{"1", "6", "3", "4", "5", "7", "99", "2"}, Fields: []string{"total", "id"},
	}, "total,id\n200,2\n200,6\n150,1\n", 3)
	check(laravelmodel.ExportSelection{RecordIDs: []string{"6"}}, "id,status,total\n6,complete,200\n", 1)
	check(laravelmodel.ExportSelection{RecordIDs: []string{"3"}}, "", 0)
	check(laravelmodel.ExportSelection{Fields: []string{"total"}}, "total\n200\n200\n150\n", 3)
	ids := make([]string, 501)
	for i := range ids {
		ids[i] = strconv.Itoa(i + 1)
	}
	check(laravelmodel.ExportSelection{RecordIDs: ids[:500], Fields: []string{"id"}}, "id\n2\n6\n1\n", 3)
	_, err := c.Export(ctx, q, laravelmodel.ExportSelection{RecordIDs: ids}, excel.CSV, scope, io.Discard, 501)
	if !errors.Is(err, laravelmodel.ErrExportLimit) {
		t.Fatalf("accepted more than 500 requested records: %v", err)
	}
	check(laravelmodel.ExportSelection{}, "id,status,total\n2,complete,200\n6,complete,200\n1,complete,150\n", 3)
}

func checkMismatchedExportScope(t *testing.T, ctx context.Context) {
	t.Helper()
	def, _ := exportDefinition()
	opts := orgExportOptions("org/a")
	// The SQL adapter still admits organization A, but it is now a parent.
	// The event scope and each row's exact scope must agree, as in history.
	opts.AccessScopes = func(_ context.Context, row exportOrder) ([]rbac.ScopeRef, error) {
		return []rbac.ScopeRef{{Kind: "team", ID: "west"}, {Kind: "org", ID: row.Org}}, nil
	}
	compiled, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	c := asCap[laravelmodel.Exportable](t, compiled)
	scope, err := c.AuthorizeExport(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, ids := range [][]string{nil, {"1"}} {
		selection := laravelmodel.ExportSelection{RecordIDs: ids}
		_, err = c.Export(ctx, resource.Query{}, selection, excel.CSV, scope, io.Discard, 10)
		if !errors.Is(err, resource.ErrForbidden) {
			t.Fatalf("exposed rows outside the exact export partition: %v", err)
		}
	}
}

func expectOrderCSV(t *testing.T, ctx context.Context, c laravelmodel.Exportable, q resource.Query, scope, want string, n int) {
	t.Helper()
	var output bytes.Buffer
	rows, err := c.Export(ctx, q, laravelmodel.ExportSelection{}, excel.CSV, scope, &output, 10)
	if err != nil || rows != n || output.String() != want {
		t.Fatalf("got %q (%d rows), %v; want %q", output.String(), rows, err, want)
	}
}

func checkExportConnections(t *testing.T, ctx context.Context) {
	t.Helper()
	if testing.Short() {
		t.Skip("full suite")
	}
	checkExportNestedQuery(t, ctx, nil, resource.Query{})
	orders := db.From(ctx)
	checkExportNestedQuery(t, ctx, orders, resource.Query{})
	// Only the caller's transaction can see this row. Opening another
	// transaction on the same pool would silently produce an empty export.
	if err := db.Transaction(ctx, func(tx context.Context) error {
		if err := model.Create(tx, &exportOrder{Org: "a", Status: "draft"}); err != nil {
			return err
		}
		checkExportNestedQuery(t, tx, orders, resource.Query{Filters: map[string]string{"status": "draft"}})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// A host can pin the order query to a tenant database even when the
	// caller has an active transaction on an unrelated connection.
	other, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(t.TempDir(), "other.sqlite")}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = other.Close() })
	if err := db.Transaction(other.Context(ctx), func(tx context.Context) error {
		checkExportNestedQuery(t, tx, orders, resource.Query{})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func checkExportNestedQuery(t *testing.T, ctx context.Context, orders *db.DB, query resource.Query) {
	t.Helper()
	def, _ := exportDefinition()
	opts := orgExportOptions("org/a")
	if orders != nil {
		opts.Scope = func(_ context.Context, q *model.Builder[exportOrder]) *model.Builder[exportOrder] {
			return q.On(orders)
		}
	}
	opts.AccessScopes = func(ctx context.Context, _ exportOrder) ([]rbac.ScopeRef, error) {
		_, err := db.Exec(ctx, "SELECT 1")
		return nil, err
	}
	compiled, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	c := asCap[laravelmodel.Exportable](t, compiled)
	scope, err := c.AuthorizeExport(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, err = c.Export(ctx, query, laravelmodel.ExportSelection{}, excel.CSV, scope, io.Discard, 10)
	if !errors.Is(err, db.ErrCursorOpen) {
		t.Fatalf("nested query inside an export cursor: %v", err)
	}
}
