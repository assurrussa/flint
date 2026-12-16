// Test-only comparisons. The prototype tables never participate in a Flint install.
package benchmarks_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	audit "github.com/assurrussa/laravel-go-audit"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
)

const (
	native  = "Journal"
	batch   = "Batch"
	outbox  = "Outbox"
	receipt = "ReceiptOnly"
)

func setup(tb testing.TB, n int) (context.Context, *audit.Journal) {
	tb.Helper()
	conn, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(tb.TempDir(), "audit.sqlite")}, sqlite.Driver)
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { _ = conn.Close() })
	ctx := conn.Context(tb.Context())
	j := audit.New(audit.Config{})
	for _, m := range j.Migrations() {
		if err := m.Run(ctx); err != nil {
			tb.Fatal(err)
		}
	}
	for _, ddl := range []string{
		"CREATE TABLE products (id INTEGER PRIMARY KEY, price INTEGER, slug TEXT)",
		"CREATE TABLE receipts (id INTEGER PRIMARY KEY, mode TEXT, affected INTEGER)",
		"CREATE TABLE pending (id INTEGER PRIMARY KEY, payload TEXT)",
		"CREATE TABLE events (run INTEGER, item INTEGER, kind TEXT, PRIMARY KEY(run,item))",
		"CREATE TABLE versions (run INTEGER, item INTEGER, prev TEXT, next TEXT, PRIMARY KEY(run,item))",
	} {
		if _, err := db.Exec(ctx, ddl); err != nil {
			tb.Fatal(err)
		}
	}
	_, err = db.Exec(ctx, `WITH RECURSIVE ids(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM ids WHERE i < ?)
 INSERT INTO products SELECT i, i, '' FROM ids`, n)
	if err != nil {
		tb.Fatal(err)
	}
	return ctx, j
}

type product struct {
	ID      int `json:"id"`
	Price   int `json:"before"`
	Updated int `json:"after"`
}

func apply(ctx context.Context, j *audit.Journal, mode string, run int) error {
	return db.Transaction(ctx, func(tx context.Context) error {
		result, err := db.Exec(tx, "INSERT INTO receipts VALUES (?, ?, 0) ON CONFLICT(id) DO NOTHING", run, mode)
		if err != nil {
			return err
		}
		claimed, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if claimed == 0 {
			previous, err := db.Select[string](tx, "SELECT mode FROM receipts WHERE id = ?", run)
			if err != nil {
				return err
			}
			if len(previous) != 1 || previous[0] != mode {
				return errors.New("different command for existing key")
			}
			return nil
		}
		if mode == receipt {
			result, err = db.Exec(tx, "UPDATE products SET slug = 'product-' || id || '-' || ?", run)
		} else {
			rows, readErr := db.Select[product](tx, "SELECT id, price, price + 1 AS updated FROM products")
			if readErr != nil {
				return readErr
			}
			result, err = db.Exec(tx, "UPDATE products SET price = price + 1")
			if err == nil {
				err = record(tx, j, mode, run, rows)
			}
		}
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		_, err = db.Exec(tx, "UPDATE receipts SET affected = ? WHERE id = ?", count, run)
		return err
	})
}

func record(ctx context.Context, j *audit.Journal, mode string, run int, rows []product) error {
	switch mode {
	case native:
		for _, r := range rows {
			err := j.Append(ctx, audit.Entry{
				Kind: audit.Updated, Resource: "products", RecordID: strconv.Itoa(r.ID),
				Actor: audit.Actor{Namespace: "staff", Subject: "1"}, GroupID: strconv.Itoa(run),
				Before: map[string]any{"price": r.Price}, After: map[string]any{"price": r.Updated},
			})
			if err != nil {
				return err
			}
		}
		return nil
	case batch:
		return insertSnapshots(ctx, run, rows)
	case outbox:
		data, err := json.Marshal(rows)
		if err != nil {
			return err
		}
		_, err = db.Exec(ctx, "INSERT INTO pending VALUES (?,?)", run, string(data))
		return err
	default:
		return errors.New("unknown operation")
	}
}

func insertSnapshots(ctx context.Context, run int, rows []product) error {
	for len(rows) > 0 {
		n := min(len(rows), 100)
		events, versions := make([]db.Values, n), make([]db.Values, n)
		for i, r := range rows[:n] {
			events[i] = db.Values{"run": run, "item": r.ID, "kind": audit.Updated}
			versions[i] = db.Values{
				"run": run, "item": r.ID,
				"prev": fmt.Sprintf(`{"price":%d}`, r.Price), "next": fmt.Sprintf(`{"price":%d}`, r.Updated),
			}
		}
		if err := db.Table("events").Insert(ctx, events...); err != nil {
			return err
		}
		if err := db.Table("versions").Insert(ctx, versions...); err != nil {
			return err
		}
		rows = rows[n:]
	}
	return nil
}

func project(ctx context.Context, run int) error {
	return db.Transaction(ctx, func(tx context.Context) error {
		payload, err := db.Select[string](tx, "SELECT payload FROM pending WHERE id = ?", run)
		if err != nil || len(payload) == 0 {
			return err
		}
		var rows []product
		if err := json.Unmarshal([]byte(payload[0]), &rows); err != nil {
			return err
		}
		if err := insertSnapshots(tx, run, rows); err != nil {
			return err
		}
		_, err = db.Exec(tx, "DELETE FROM pending WHERE id = ?", run)
		return err
	})
}

func checkCount(ctx context.Context, tb testing.TB, table string, want int) {
	tb.Helper()
	count, err := db.Table(table).Count(ctx)
	if err != nil || count != want {
		tb.Fatalf("%s: got %d want %d, err %v", table, count, want, err)
	}
}

func TestBulkStudy(t *testing.T) {
	for _, mode := range []string{native, batch, outbox, receipt} {
		t.Run(mode, func(t *testing.T) {
			ctx, j := setup(t, 1000)
			for range 2 {
				if err := apply(ctx, j, mode, 1); err != nil {
					t.Fatal(err)
				}
			}
			checkCount(ctx, t, "receipts", 1)
			count, err := db.SelectOne[int](ctx, "SELECT affected FROM receipts WHERE id = 1")
			if err != nil || count != 1000 {
				t.Fatalf("affected %d: %v", count, err)
			}
			if err := apply(ctx, j, "different", 1); err == nil {
				t.Fatal("mismatched replay")
			}
			checkSnapshots(ctx, t, mode)
		})
	}
}

func checkSnapshots(ctx context.Context, t *testing.T, mode string) {
	t.Helper()
	switch mode {
	case native:
		checkCount(ctx, t, "audit_events", 1000)
		checkCount(ctx, t, "audit_versions", 1000)
		return
	case receipt:
		checkCount(ctx, t, "versions", 0)
		checkCount(ctx, t, "events", 0)
		return
	case outbox:
		checkCount(ctx, t, "pending", 1)
		checkCount(ctx, t, "versions", 0)
		for range 2 {
			if err := project(ctx, 1); err != nil {
				t.Fatal(err)
			}
		}
		checkCount(ctx, t, "pending", 0)
	}
	checkCount(ctx, t, "events", 1000)
	checkCount(ctx, t, "versions", 1000)
	values, err := db.Select[string](ctx, "SELECT prev || next FROM versions WHERE item=1")
	if err != nil || len(values) != 1 || values[0] != `{"price":1}{"price":2}` {
		t.Fatalf("snapshot %v %v", values, err)
	}
}

func TestFailedProjection(t *testing.T) {
	ctx, j := setup(t, 1000)
	if _, err := db.Exec(ctx, `CREATE TRIGGER fail BEFORE INSERT ON versions
 WHEN NEW.item = 500 BEGIN SELECT RAISE(ABORT,'fail'); END`); err != nil {
		t.Fatal(err)
	}
	if err := apply(ctx, j, batch, 1); err == nil {
		t.Fatal("accepted missing version")
	}
	checkCount(ctx, t, "receipts", 0)
	prices, err := db.Select[int](ctx, "SELECT price FROM products WHERE id=1")
	if err != nil || len(prices) != 1 || prices[0] != 1 {
		t.Fatal(prices, err)
	}
	if err := apply(ctx, j, outbox, 1); err != nil {
		t.Fatal(err)
	}
	if err := project(ctx, 1); err == nil {
		t.Fatal("expected projection failure")
	}
	checkCount(ctx, t, "events", 0)
	checkCount(ctx, t, "versions", 0)
	checkCount(ctx, t, "pending", 1)
	checkCount(ctx, t, "receipts", 1)
}

func BenchmarkBulkAudit(b *testing.B) {
	for _, mode := range []string{native, batch, outbox, receipt} {
		n := 1000
		if mode == receipt {
			n = 50000
		}
		b.Run(mode+"/"+strconv.Itoa(n), func(b *testing.B) {
			ctx, j := setup(b, n)
			var commit time.Duration
			run := 0
			for b.Loop() {
				run++
				start := time.Now()
				if err := apply(ctx, j, mode, run); err != nil {
					b.Fatal(err)
				}
				commit += time.Since(start)
				if mode == outbox {
					if err := project(ctx, run); err != nil {
						b.Fatal(err)
					}
				}
			}
			checkCount(ctx, b, "receipts", run)
			b.ReportMetric(float64(commit)/float64(b.N)/1e6, "commit-ms")
		})
	}
}
