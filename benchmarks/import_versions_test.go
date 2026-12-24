package benchmarks_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	audit "github.com/assurrussa/laravel-go-audit"
	excel "github.com/assurrussa/laravel-go-excel"
	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint"
	flinthistory "github.com/assurrussa/flint/history"
	"github.com/assurrussa/flint/operations"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type importItem struct {
	ID, Price, Revision int64
	Name                string
}

func (importItem) TableName() string { return "benchmark_products" }

func importResource(conn *db.DB, key string, batching bool) flint.Registration {
	history := flinthistory.For[importItem]().Fields("name", "price").TrackActions()
	if batching {
		history.BatchVersions()
	}
	return flint.Model(flint.Resource[importItem]{
		Key: key, Title: "Products", Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.Text("name", "Name", fields.Editable(), fields.Required()),
			fields.Integer("price", "Price", fields.Editable()),
		},

		Connection: conn,
		Scope: func(_ context.Context, q *model.Builder[importItem]) *model.Builder[importItem] {
			return q.On(conn.Writer())
		},
		Authorize: func(context.Context, resource.Operation, *importItem) error { return nil },
		History:   history,
		Import: operations.Import[importItem]().Fields("name", "price").MatchBy("name").Unique("name").
			AllowUpdate().AllowApply().Authorize(func(context.Context) error { return nil }),
	},
	)
}

// Use empty disposable databases. This creates real tables and leaves them for
// inspection. The application database stays separate from the catalogue.
func measuredCatalog(t *testing.T, driver db.Driver, dsn string, listen db.Listener) (context.Context, *flint.Panel) {
	t.Helper()
	if dsn == "" {
		dsn = "sqlite:" + filepath.Join(t.TempDir(), "catalog.sqlite")
	}
	conn, err := db.Open(db.Config{URL: dsn, Listener: listen}, driver)
	if err != nil {
		t.Fatal("cannot open disposable catalogue")
	}
	t.Cleanup(func() { _ = conn.Close() })
	journal := audit.New(audit.Config{})
	panel := flint.New(flint.Config{Journal: journal, Authorize: func(context.Context, flint.Principal) error { return nil }},
		flint.Dashboard(), flint.CRUD(importResource(conn, "regular", false), importResource(conn, "batched", true)))
	client := laraveltest.New(t, laravel.Options{
		Drivers: []db.Driver{sqlite.Driver}, Packages: []laravel.Package{panel},
		Migrations: journal.Migrations(), QueryListener: listen,
	}, laraveltest.Env(map[string]string{
		"APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "panel.sqlite"),
	}))
	client.Command("migrate --force").AssertSuccessful()
	ctx := flint.WithPrincipal(client.Context(), flint.Principal{Namespace: "staff", Subject: "operator"})
	writer := conn.Context(ctx)
	if err := schema.Create(writer, "benchmark_products", func(b *schema.Blueprint) {
		b.ID()
		b.String("name").Unique()
		b.BigInteger("revision")
		b.BigInteger("price")
	}); err != nil {
		t.Fatal(err)
	}
	migrator := db.Migrator{DB: conn, Migrations: append(journal.Migrations(), operations.ImportMigrations("")...)}
	if _, err = migrator.Migrate(writer); err != nil {
		t.Fatal(err)
	}
	rows := make([]db.Values, 1000)
	for i := range rows {
		rows[i] = db.Values{"name": "item" + strconv.Itoa(i), "price": 0, "revision": 1}
	}
	for chunk := range slices.Chunk(rows, 100) {
		if err = db.Table("benchmark_products").Insert(writer, chunk...); err != nil {
			t.Fatal(err)
		}
	}
	return ctx, panel
}

type importQueries struct {
	count, nanos atomic.Int64
}

func (q *importQueries) query(_ context.Context, sql db.ExecutedQuery) {
	q.count.Add(1)
	q.nanos.Add(sql.Duration.Nanoseconds())
}

type importStep struct {
	wall              time.Duration
	queries, sqlNanos int64
}

func (q *importQueries) finish(start time.Time) importStep {
	return importStep{wall: time.Since(start), queries: q.count.Swap(0), sqlNanos: q.nanos.Swap(0)}
}

func (s importStep) report(t *testing.T, name string) {
	t.Helper()
	t.Logf("FLINT_PROFILE import/%s wall_ns=%d sql_count=%d sql_ns=%d rows=1000",
		name, s.wall.Nanoseconds(), s.queries, s.sqlNanos)
}

func measureImport(
	t *testing.T, ctx context.Context, panel *flint.Panel, key string, price int, meter *importQueries,
) (read, write importStep) {
	t.Helper()
	var file strings.Builder
	_, _ = file.WriteString("name,price\n")
	for i := range 1000 {
		fmt.Fprintf(&file, "item%d,%d\n", i, price)
	}
	req := operations.ImportRequest{Format: excel.CSV, Reader: strings.NewReader(file.String()), Size: int64(file.Len())}
	meter.count.Store(0)
	meter.nanos.Store(0)
	start := time.Now()
	preview, err := panel.Records().PreviewImport(ctx, key, req)
	read = meter.finish(start)
	if err != nil || preview.Confirmation == "" {
		t.Fatalf("preview %d errors: %v", preview.ErrorCount, err)
	}
	req.Mapping = preview.Mapping
	start = time.Now()
	report, err := panel.Records().ApplyImport(ctx, key, operations.ImportApplyRequest{
		Request: req, Confirmation: preview.Confirmation,
	})
	write = meter.finish(start)
	if err != nil || report.Updated != 1000 {
		t.Fatalf("updated %d: %v", report.Updated, err)
	}
	return read, write
}

// TestImportVersionTimings alternates the order after one warmup per method.
// Include preview, validation, mutation, history, receipt and commit. Exclude
// unrelated queue wait, web requests and browser time.
func TestImportVersionTimings(t *testing.T) {
	if os.Getenv("FLINT_MEASURE_IMPORT") != "1" {
		t.Skip("set FLINT_MEASURE_IMPORT=1 for the optional timing study")
	}
	count := 7
	profile := os.Getenv("FLINT_PROFILE_SAMPLES")
	if profile != "" {
		n, err := strconv.Atoi(profile)
		if err != nil || n < 1 {
			t.Fatal("FLINT_PROFILE_SAMPLES must be positive")
		}
		count = n
	}
	for _, backend := range []struct {
		name   string
		driver db.Driver
	}{{"SQLITE", sqlite.Driver}, {"POSTGRES", postgres.Driver}, {"MYSQL", mysql.Driver}} {
		t.Run(backend.name, func(t *testing.T) {
			dsn := os.Getenv("FLINT_BENCH_IMPORT_" + backend.name + "_URL")
			if backend.driver != sqlite.Driver && dsn == "" {
				t.Skip("supply an empty benchmark catalogue")
			}
			compareImportVersions(t, backend.driver, dsn, strings.ToLower(backend.name), count, profile != "")
		})
	}
}

func compareImportVersions(t *testing.T, driver db.Driver, dsn, engine string, count int, profile bool) {
	t.Helper()
	var meter importQueries
	var listen db.Listener
	if profile {
		listen = meter.query
	}
	ctx, panel := measuredCatalog(t, driver, dsn, listen)
	keys := []string{"regular", "batched"}
	samples := make(map[string][]time.Duration)
	for run := range count + 1 {
		for index, key := range keys {
			read, write := measureImport(t, ctx, panel, key, 2*run+index+1, &meter)
			if run == 0 {
				continue
			}
			samples[key] = append(samples[key], read.wall+write.wall)
			if profile {
				read.report(t, engine+"/"+key+"/preview")
				write.report(t, engine+"/"+key+"/apply")
			}
		}
		slices.Reverse(keys)
	}
	for _, key := range keys {
		durations := samples[key]
		slices.Sort(durations)
		middle := durations[count/2]
		if count%2 == 0 {
			middle = (middle + durations[count/2-1]) / 2
		}
		t.Logf("%s median %v, max %v, sorted samples %v", key, middle, durations[count-1], durations)
	}
}
