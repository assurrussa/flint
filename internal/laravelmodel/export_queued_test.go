package laravelmodel_test

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"

	excel "github.com/assurrussa/laravel-go-excel"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"

	"github.com/assurrussa/flint/internal/exporting"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

func queuedOrders(t *testing.T) laravelmodel.Exportable {
	t.Helper()
	def, opts := exportDefinition()
	opts.Export.Authorize(func(context.Context) error { return nil })
	syncOnly, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	opts.Export.AllowQueue()
	orders, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	expOrders := asCap[laravelmodel.Exportable](t, orders)
	if asCap[laravelmodel.Exportable](t, syncOnly).CanQueueExport() || !expOrders.CanQueueExport() {
		t.Fatal("queued exports require an explicit opt-in before registration")
	}
	return expOrders
}

func TestNormalizeQueuedExport(t *testing.T) {
	c := queuedOrders(t)
	ctx := t.Context() // There is no database during admission.
	req := exporting.Request{
		Format: excel.XLSX, RecordIDs: []string{"42", "17"}, Filters: map[string]string{"status": "complete"},
	}
	got, err := exporting.Normalize(ctx, c, req, "")
	if err != nil {
		t.Fatal(err)
	}
	if req.RecordIDs[0] != "42" {
		t.Fatal("mutated caller selection")
	}
	req.Filters["status"], req.RecordIDs[1] = "draft", "1"
	if !slices.Equal(got.RecordIDs, []string{"17", "42"}) || got.Filters["status"] != "complete" ||
		!slices.Equal(got.Fields, c.ExportFields()) {
		t.Fatalf("unexpected stored request %+v", got)
	}
	for _, invalid := range []exporting.Request{
		{Format: excel.CSV, Fields: []string{}},
		{Format: excel.CSV, RecordIDs: []string{}},
		{Format: excel.CSV, RecordIDs: []string{"1", "1"}},
		{Format: excel.CSV, Sort: resource.Sort{Key: "secret", Direction: resource.Ascending}},
		{Format: excel.CSV, Filters: map[string]string{"bad": "x"}},
		{Format: excel.CSV, Fields: []string{"secret"}},
		{Format: "html"},
	} {
		if _, err := exporting.Normalize(ctx, c, invalid, ""); !errors.Is(err, resource.ErrInvalidQuery) {
			t.Errorf("expected invalid query for %+v, got %v", invalid, err)
		}
	}
}

func TestQueuedExportFingerprint(t *testing.T) {
	for _, format := range []excel.Format{excel.CSV, excel.XLSX} {
		t.Run(string(format), func(t *testing.T) {
			checkQueuedFingerprint(t, format)
		})
	}
}

func TestExportSelectionIncludesHostPartition(t *testing.T) {
	ctx := t.Context()
	c := queuedOrders(t)
	req := exporting.Request{Format: excel.CSV, RecordIDs: []string{"17"}}
	key := c.Definition().Key
	original := exporting.SelectionContext(ctx, key, "", nil)
	if original != exporting.SelectionContext(exporting.WithPartition(ctx, ""), key, "", nil) {
		t.Fatal("an empty partition changed the existing selection context")
	}
	north := exporting.WithPartition(ctx, "north")
	south := exporting.WithPartition(ctx, "south")
	selection := exporting.SelectionContext(north, key, "", nil)
	if selection == original || selection == exporting.SelectionContext(south, key, "", nil) {
		t.Fatal("an overlapping ID could be reused in another partition")
	}
	if f, err := exporting.Prepare(south, c, req, selection); f != nil || !errors.Is(err, exporting.ErrSelectionChanged) {
		t.Fatalf("cross-partition sync download: %v, %v", f, err)
	}
}

func checkQueuedFingerprint(t *testing.T, format excel.Format) {
	t.Helper()
	c := queuedOrders(t)
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	conn, err := db.Open(db.Config{URL: "sqlite::memory:", MaxConnections: 1}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	ctx := conn.Context(t.Context())
	exec := func(sql string) {
		t.Helper()
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	exec(`CREATE TABLE export_orders (
		id INTEGER PRIMARY KEY, status TEXT, total INTEGER, deleted_at TEXT,
		org TEXT DEFAULT 'a', secret TEXT DEFAULT '', revision INTEGER DEFAULT 1
	)`)
	exec("INSERT INTO export_orders (id,status,total) VALUES (1,'draft',20),(2,'hidden',20),(3,'draft',30)")
	req := exporting.Request{Format: format, RecordIDs: []string{"1", "2", "3"}, Fields: []string{"total"}}
	var counts []int
	file, sum, err := exporting.Generate(ctx, c, req, "", func(n int) { counts = append(counts, n) })
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if file.Rows != 2 || file.Skipped != 1 || !slices.Equal(counts, []int{1, 2}) || sum == "" {
		t.Fatalf("file %+v, progress %v, digest %q", file, counts, sum)
	}
	check := func(match bool) {
		t.Helper()
		got, err := exporting.Fingerprint(ctx, c, req, "")
		if err != nil || (got == sum) != match {
			t.Fatalf("expected matching digest %t, got %q, %v", match, got, err)
		}
	}
	check(true)
	exec("UPDATE export_orders SET total=25 WHERE id=1")
	check(false)
	exec("UPDATE export_orders SET total=20, status=CASE WHEN id=1 THEN 'hidden' ELSE 'draft' END WHERE id IN (1,2)")
	check(false) // Same projected values, different visible primary keys.
	exec("DELETE FROM export_orders")
	if _, err := exporting.Fingerprint(ctx, c, req, ""); !errors.Is(err, exporting.ErrSelectionEmpty) {
		t.Fatalf("empty selection fingerprint: %v", err)
	}
	if f, _, err := exporting.Generate(ctx, c, req, "", nil); f != nil || !errors.Is(err, exporting.ErrSelectionEmpty) {
		t.Fatalf("empty selection: %v, %v", f, err)
	}
	if files, err := os.ReadDir(tmp); err != nil || len(files) != 0 {
		t.Fatalf("unexpected temporary files: %v, %v", files, err)
	}
}
