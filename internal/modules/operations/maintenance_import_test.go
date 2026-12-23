//go:build !flintfast

package operations //nolint:testpackage // Exercise the private cleanup pass independently of queue dispatch.

import (
	"context"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"

	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panelstore"
)

type receiptResource struct {
	laravelmodel.Compiled
	laravelmodel.Importable
	conn *db.DB
}

func (receiptResource) CanQueueImport() bool       { return false }
func (receiptResource) CanApplyImport() bool       { return true }
func (r receiptResource) ImportConnection() *db.DB { return r.conn }

func TestPruneImportReceiptsOncePerWriterPool(t *testing.T) {
	ctx, root := cleanupFixture(t)
	ctx = panelstore.WithPrefix(ctx, "fixture_")
	conn, err := db.Open(db.Config{
		URL:       "sqlite://" + filepath.Join(root, "catalog.sqlite"),
		ReadHosts: []string{"sqlite://" + filepath.Join(root, "replica.sqlite")},
	}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	// Distinct handles share a writer. The replica has no receipt table.
	writer := conn.Writer()
	service := Service{resources: map[string]laravelmodel.Compiled{
		"staff":    receiptResource{},
		"products": receiptResource{conn: conn},
		"orders":   receiptResource{conn: writer},
	}}
	stores := map[string]context.Context{"panel": ctx, "catalog": writer.Context(ctx)}
	table := panelstore.Table(ctx, panelstore.ImportResults)
	now := date.Now(ctx)
	// One pass removes at most 100 expired receipts. A duplicate pass on
	// the same pool would also remove the 101st, masking unbounded work.
	rows := make([]db.Values, 102)
	for i := range rows {
		rows[i] = db.Values{"id": strconv.Itoa(i), "payload": "receipt", "expires_at": now.Unix()}
	}
	rows[0]["expires_at"] = now.Add(time.Hour).Unix()
	for _, store := range stores {
		if err := importing.Migration().Run(store); err != nil {
			t.Fatal(err)
		}
		if err := db.Table(table).Insert(store, rows...); err != nil {
			t.Fatal(err)
		}
	}
	for pass, want := range []int{2, 1} {
		if err := service.pruneImportReceipts(ctx); err != nil {
			t.Fatal(err)
		}
		for name, store := range stores {
			left, err := db.Table(table).Select("id").OrderBy("id").Get[struct{ ID string }](store)
			if err != nil || len(left) != want || left[0].ID != "0" {
				t.Fatalf("%s pass %d: remaining receipts %+v, want %d including fresh id 0, err %v", name, pass+1, left, want, err)
			}
		}
	}
}
