package main_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/examples/starter/database/migrations"
	"github.com/assurrussa/flint/examples/starter/models"
)

func productSKUMigration(t *testing.T, name string) db.Migration {
	t.Helper()
	start := slices.IndexFunc(migrations.All, func(m db.Migration) bool {
		return m.Name == name
	})
	if start < 0 {
		t.Fatalf("missing SKU migration %s", name)
	}
	return migrations.All[start]
}

func checkLegacySKUs(t *testing.T, app *laraveltest.Client) {
	t.Helper()
	ctx := app.Context()
	for _, statement := range []string{
		"INSERT INTO demo_products (id, name, seller_id) VALUES (12, 'Old stock', 11), (13, 'Retired stock', 11)",
		"UPDATE demo_products SET deleted_at = CURRENT_TIMESTAMP WHERE id = 13",
		"INSERT INTO demo_product_details (product_id, sku) VALUES (12, 'SHARED'), (13, 'SHARED')",
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	if db.From(ctx).Dialect() == db.Postgres {
		// The fixture inserts explicit IDs, bypassing the sequence used by imports.
		if _, err := db.Exec(ctx, "SELECT setval(pg_get_serial_sequence('demo_products', 'id'), 13)"); err != nil {
			t.Fatal(err)
		}
	}
	add := productSKUMigration(t, "2026_12_13_100000_add_demo_product_sku")
	for _, fixture := range []struct{ first, second, problem string }{
		{"SHARED", "SHARED", "12 and 13"},
		{" BOTH ", "BOTH", "12 and 13"},
		{"\u20030012 ", "\t ", "product_id=13"},
	} {
		_, err := db.Exec(ctx, "UPDATE demo_product_details SET sku = CASE product_id WHEN 12 THEN ? ELSE ? END",
			fixture.first, fixture.second)
		if err != nil {
			t.Fatal(err)
		}
		if err := add.Run(ctx); err == nil || !strings.Contains(err.Error(), fixture.problem) {
			t.Fatalf("invalid legacy SKUs: want %q, got %v", fixture.problem, err)
		}
		if exists, err := schema.HasColumn(ctx, "demo_products", "sku"); err != nil || exists {
			t.Fatalf("failed preflight changed the product schema: %v", err)
		}
	}
	if _, err := db.Exec(ctx, "UPDATE demo_product_details SET sku = 'Old-1' WHERE product_id = 13"); err != nil {
		t.Fatal(err)
	}
	checkCustomDetails(t, app, add)
	if exists, err := schema.HasColumn(ctx, "demo_products", "sku"); err != nil || exists {
		t.Fatalf("failed schema preflight changed the product schema: %v", err)
	}
	// Simulate a DDL commit before the framework recorded the migration.
	if err := add.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if err := productSKUMigration(t, "2026_12_13_100001_copy_demo_product_skus").Run(ctx); err != nil {
		t.Fatal(err)
	}
	checkLegacySKUIndex(t, app)
	checkCustomDetails(t, app, productSKUMigration(t, "2026_12_13_100003_retire_demo_product_details"))
}

func checkLegacySKUIndex(t *testing.T, app *laraveltest.Client) {
	t.Helper()
	ctx := app.Context()
	index := productSKUMigration(t, "2026_12_13_100002_index_demo_product_skus")
	if dialect := db.From(ctx).Dialect(); dialect == db.MySQL || dialect == db.MariaDB {
		// The real migration must resume after the index DDL implicitly committed.
		if err := index.Run(ctx); err != nil {
			t.Fatal(err)
		}
		return
	}
	// A partial unique index leaves the SKUs of trashed products available.
	// Refuse both a name collision and a differently named partial index.
	const partial = " ON demo_products (seller_id, sku) WHERE deleted_at IS NULL"
	for _, name := range []string{"demo_products_seller_sku_unique", "active_product_skus"} {
		if _, err := db.Exec(ctx, "CREATE UNIQUE INDEX "+name+partial); err != nil {
			t.Fatal(err)
		}
		if err := index.Run(ctx); err == nil || !strings.Contains(err.Error(), name) {
			t.Fatalf("expected refusal naming the partial index %s, got %v", name, err)
		}
		if _, err := db.Exec(ctx, "DROP INDEX "+name); err != nil {
			t.Fatal(err)
		}
	}
}

func checkCustomDetails(t *testing.T, app *laraveltest.Client, migration db.Migration) {
	t.Helper()
	ctx := app.Context()
	const references = "supplier_links"
	if err := schema.Create(ctx, references, func(table *schema.Blueprint) {
		table.ForeignID("detail_id").References("demo_product_details").CascadeOnDelete()
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "INSERT INTO supplier_links (detail_id) SELECT id FROM demo_product_details"); err != nil {
		t.Fatal(err)
	}
	if err := migration.Run(ctx); err == nil || !strings.Contains(err.Error(), references) {
		t.Fatalf("%s must reject references to legacy details: %v", migration.Name, err)
	}
	if count, err := db.Table(references).Count(ctx); err != nil || count != 2 {
		t.Fatalf("supplier links were lost: %d, %v", count, err)
	}
	if err := schema.Drop(ctx, references); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "ALTER TABLE demo_product_details ADD COLUMN supplier_code VARCHAR(30)"); err != nil {
		t.Fatal(err)
	}
	if err := migration.Run(ctx); err == nil || !strings.Contains(err.Error(), "supplier_code") {
		t.Fatalf("%s must reject custom detail fields: %v", migration.Name, err)
	}
	if _, err := db.Exec(ctx, "ALTER TABLE demo_product_details DROP COLUMN supplier_code"); err != nil {
		t.Fatal(err)
	}
}

func checkMigratedSKUs(t *testing.T, app *laraveltest.Client) {
	t.Helper()
	ctx := app.Context()
	for id, expected := range map[int64]string{11: "", 12: "0012", 13: "Old-1"} {
		item, err := model.Query[models.DemoProduct]().With("detail").WhereEq("id", id).First(ctx)
		if err != nil || item.Revision != 1 || (item.DeletedAt != nil) != (id == 13) {
			t.Fatalf("legacy product changed: %+v, %v", item, err)
		}
		if expected == "" {
			if item.SKU != nil || item.Detail != nil {
				t.Fatal("product without a detail gained a SKU")
			}
		} else if item.SKU == nil || *item.SKU != expected || item.Detail == nil || item.Detail.SKU != expected {
			t.Fatalf("product %d missing migrated SKU %q or read projection", id, expected)
		}
	}
	if exists, err := schema.HasView(ctx, "demo_product_details"); err != nil || !exists {
		t.Fatalf("missing SKU projection: %v", err)
	}
	if _, err := db.Exec(ctx, "UPDATE demo_product_details SET sku = 'unexpected' WHERE product_id = 12"); err == nil {
		t.Fatal("SKU projection is writable")
	}
	_, err := db.Exec(ctx, "INSERT INTO demo_products (name, seller_id, sku) VALUES ('Blocked stock', 11, 'Old-1')")
	if !db.IsUniqueViolation(err) {
		t.Fatalf("the trash must reserve an exact product key: %v", err)
	}
	if _, err := db.Exec(ctx, "INSERT INTO demo_products (name, seller_id, sku) VALUES ('Case variant', 11, 'old-1')"); err != nil {
		t.Fatal(err)
	}
}

func checkProductSKUWrites(
	t *testing.T, app *laraveltest.Client, browser starterBrowser, headers http.Header, seller models.DemoSeller,
) {
	t.Helper()
	ctx := app.Context()
	sku := "0012"
	other := models.DemoProduct{Name: `"demo_products_seller_sku_unique"`, SellerID: seller.ID, SKU: &sku, Revision: 1}
	if err := model.Create(ctx, &other); err != nil {
		t.Fatal(err)
	}
	// MySQL includes the duplicate product name in its diagnostic. A name
	// resembling another index must still surface on the name field.
	create := fmt.Sprintf(`{"values":{"name":%q,"seller":"%d"}}`, other.Name, seller.ID)
	duplicate := browser.send(http.MethodPost, "/admin/demo-products", create, headers)
	duplicate.wantStatus(t, http.StatusUnprocessableEntity)
	if !strings.Contains(duplicate.body, `"name":"A product with this name already exists."`) {
		t.Fatalf("wrong field for duplicate name: %s", duplicate.body)
	}
	response := browser.send(http.MethodPatch, fmt.Sprintf("/admin/demo-products/%d", other.ID),
		`{"revision":"1","values":{"seller":"11"}}`, headers)
	response.wantStatus(t, http.StatusUnprocessableEntity)
	var validation struct {
		Errors map[string]string `json:"errors"`
	}
	if err := json.Unmarshal([]byte(response.body), &validation); err != nil ||
		!strings.Contains(validation.Errors["seller"], "SKU") {
		t.Fatalf("expected SKU error on seller change: %+v, %v", validation, err)
	}
	inserted := db.Table("demo_products").WhereEq("id", other.ID).WhereEq("seller_id", seller.ID).WhereEq("revision", 1)
	if deleted, err := inserted.Delete(ctx); err != nil || deleted != 1 {
		t.Fatalf("failed move changed the product: %d, %v", deleted, err)
	}
	if _, err := db.Exec(ctx, "UPDATE demo_products SET name = 'Edited lamp' WHERE name = 'Signal Lamp'"); err != nil {
		t.Fatal(err)
	}
	app.Command("db:seed demo-catalog").AssertSuccessful()
	edited := db.Table("demo_products").WhereEq("name", "Edited lamp")
	if changed, err := edited.Update(ctx, db.Values{"name": "Signal Lamp"}); err != nil || changed != 1 {
		t.Fatalf("seed replaced the renamed lamp: %v, %v", changed, err)
	}
}
