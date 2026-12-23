//go:build !flintfast

package commands //nolint:testpackage // Count queries across private diagnostics for aliased connections.

import (
	"context"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"

	"github.com/assurrussa/flint/internal/importing"
)

func TestImportDoctorChecksEachWriterOnce(t *testing.T) {
	var reads atomic.Int64
	conn, err := db.Open(db.Config{
		URL:       "sqlite://" + filepath.Join(t.TempDir(), "writer.sqlite"),
		ReadHosts: []string{"sqlite://" + filepath.Join(t.TempDir(), "replica.sqlite")},
		Listener: func(_ context.Context, query db.ExecutedQuery) {
			if strings.Contains(query.SQL, "sample_import_store") && strings.HasPrefix(strings.ToLower(query.SQL), "select") {
				reads.Add(1)
			}
		},
	}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	for _, m := range importing.BusinessMigrations("sample_") {
		if err := m.Run(conn.Writer().Context(t.Context())); err != nil {
			t.Fatal(err)
		}
	}
	reads.Store(0)
	targets := []importTarget{{resource: "a", connection: conn}, {resource: "b", connection: conn.Writer()}}
	checks := checkImportTargets(t.Context(), "sample_", targets)
	if len(checks) != 2 || checks[0].Status != statusOK || checks[1].Status != statusOK || reads.Load() != 1 {
		t.Fatalf("checks=%v, identity reads=%d", checks, reads.Load())
	}
	if other := checkImportTargets(t.Context(), "other_", targets); other[0].Status != statusFail {
		t.Fatal("a different prefix shared an import diagnostic")
	}
}
