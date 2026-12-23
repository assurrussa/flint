//go:build !flintfast

//nolint:testpackage // Check both private account projections without exporting the queries.
package access

import (
	"path/filepath"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/pagination"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/panelstore"
)

func TestAdministratorQueriesUseInstallationPrefixAndSeparateTrash(t *testing.T) {
	app := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}},
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "directory.sqlite")}))
	ctx := panelstore.WithPrefix(app.Context(), "office_")
	const table = "office_admin_accounts"
	if err := schema.Create(ctx, table, func(t *schema.Blueprint) {
		t.ID()
		t.String("email")
		t.String("display_name")
		t.BigInteger("security_version")
		t.String("deleted_at").Nullable()
	}); err != nil {
		t.Fatal(err)
	}
	for _, row := range []db.Values{
		{"email": "one@example.test", "display_name": "Team!%_A", "security_version": 4},
		{"email": "two@example.test", "display_name": "Team!xyz", "security_version": 9},
		{"email": "gone@example.test", "display_name": "Team!%_B", "security_version": 8, "deleted_at": "2026-01-01"},
	} {
		if err := db.Table(table).Insert(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	legacy, err := listLocalAdministratorAccounts(ctx)
	if err != nil || len(legacy) != 2 || legacy[0].ID != 1 || legacy[1].ID != 2 || legacy[0].SecurityVersion != 0 {
		t.Fatalf("legacy directory selected unexpected accounts or revisions: %+v, %v", legacy, err)
	}
	for _, tc := range []struct {
		trashed     bool
		id, version int64
	}{{false, 1, 4}, {true, 3, 8}} {
		result, err := pageLocalAdministratorAccounts(ctx, "team!%_", tc.trashed, pagination.Page{Number: 1, Size: 1})
		if err != nil {
			t.Fatal(err)
		}
		rows := result.Items()
		if result.Total() != 1 || len(rows) != 1 || rows[0].ID != tc.id || rows[0].SecurityVersion != tc.version {
			t.Fatalf("trashed=%v returned %+v, total=%d", tc.trashed, rows, result.Total())
		}
	}
}
