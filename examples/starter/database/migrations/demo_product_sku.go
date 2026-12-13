package migrations

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

const (
	productTable = "demo_products"
	detailTable  = "demo_product_details"
	skuColumn    = "sku"
)

type legacyProductSKU struct {
	ProductID int64
	SellerID  *int64
	SKU       string
}

// Check every legacy detail before the first ALTER, including trashed products.
// Go and the import reader use the same Unicode whitespace and case rules.
func legacyProductSKUs(ctx context.Context) ([]legacyProductSKU, error) {
	rows, err := db.Select[legacyProductSKU](ctx, `SELECT d.product_id, p.seller_id, d.sku
		FROM demo_product_details d LEFT JOIN demo_products p ON p.id = d.product_id ORDER BY d.product_id`)
	if err != nil {
		return nil, err
	}
	type key struct {
		seller int64
		sku    string
	}
	seen := make(map[key]int64, len(rows))
	for i := range rows {
		row := &rows[i]
		row.SKU = strings.TrimSpace(row.SKU)
		if row.SellerID == nil || row.SKU == "" || !utf8.ValidString(row.SKU) ||
			strings.ContainsRune(row.SKU, 0) || utf8.RuneCountInString(row.SKU) > 255 {
			return nil, fmt.Errorf("invalid SKU or missing product for demo_product_details.product_id=%d", row.ProductID)
		}
		k := key{*row.SellerID, row.SKU}
		if first, found := seen[k]; found {
			return nil, fmt.Errorf("duplicate SKU for seller %d on demo products %d and %d", k.seller, first, row.ProductID)
		}
		seen[k] = row.ProductID
	}
	return rows, nil
}

// Replacing the table with a view would discard extra fields. SQLite can
// also cascade a DROP TABLE to rows in tables that reference the old IDs.
func checkDemoDetailSchema(ctx context.Context) error {
	columns, err := schema.Columns(ctx, detailTable)
	if err != nil {
		return err
	}
	for _, column := range columns {
		switch column.Name {
		case "id", "product_id", skuColumn:
		default:
			return fmt.Errorf("migrate custom column %s.%s before upgrading the catalogue", detailTable, column.Name)
		}
	}
	// Inspect incoming references in one query, regardless of the number of
	// host tables. PostgreSQL and MySQL can also reference us across schemas.
	var query string
	switch db.From(ctx).Dialect() {
	case db.Postgres:
		query = `SELECT conrelid::regclass::text FROM pg_constraint
			WHERE contype = 'f' AND confrelid = to_regclass(?) LIMIT 1`
	case db.MySQL, db.MariaDB:
		query = `SELECT CONCAT(table_schema, '.', table_name) FROM information_schema.key_column_usage
			WHERE referenced_table_schema = DATABASE() AND referenced_table_name = ? LIMIT 1`
	case db.SQLite:
		query = `SELECT m.name FROM sqlite_schema m JOIN pragma_foreign_key_list(m.name) fk
			WHERE m.type = 'table' AND fk."table" = ? COLLATE NOCASE LIMIT 1`
	default:
		return fmt.Errorf("cannot check references to %s on this database", detailTable)
	}
	tables, err := db.Select[string](ctx, query, detailTable)
	if err != nil {
		return err
	}
	if len(tables) != 0 {
		return fmt.Errorf("migrate foreign key from %s to %s before upgrading the catalogue", tables[0], detailTable)
	}
	return nil
}

// Each DDL step is independently restartable on MySQL, where changing the
// schema commits before Laravel can record the migration.
func addDemoProductSKU(ctx context.Context) error {
	if err := checkDemoDetailSchema(ctx); err != nil {
		return err
	}
	if _, err := legacyProductSKUs(ctx); err != nil {
		return err
	}
	if exists, err := schema.HasColumn(ctx, productTable, skuColumn); err != nil || exists {
		return err
	}
	return schema.Alter(ctx, productTable, func(table *schema.Blueprint) {
		sku := table.String(skuColumn).Nullable()
		switch db.From(ctx).Dialect() {
		case db.MySQL, db.MariaDB:
			sku.Charset("utf8mb4").Collation("utf8mb4_bin")
		case db.Postgres:
			sku.Collation("C")
		default: // SQLite defaults to BINARY.
		}
	})
}

func copyDemoProductSKUs(ctx context.Context) error {
	rows, err := legacyProductSKUs(ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		product := db.Table(productTable).WhereEq("id", row.ProductID).WhereNull(skuColumn)
		if _, err := product.Update(ctx, db.Values{skuColumn: row.SKU}); err != nil {
			return err
		}
	}
	return verifyDemoProductSKUs(ctx)
}

func verifyDemoProductSKUs(ctx context.Context) error {
	rows, err := db.Select[struct {
		ProductID int64
		SourceSKU string
		StoredSKU *string
	}](ctx, `SELECT d.product_id, d.sku AS source_sku, p.sku AS stored_sku
		FROM demo_product_details d LEFT JOIN demo_products p ON p.id = d.product_id`)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.StoredSKU == nil || strings.TrimSpace(row.SourceSKU) != *row.StoredSKU {
			return fmt.Errorf("SKU mismatch on demo product %d, keeping original details", row.ProductID)
		}
	}
	return nil
}

func indexDemoProductSKUs(ctx context.Context) error {
	const name = "demo_products_seller_sku_unique"
	columns := []string{"seller_id", skuColumn}
	indexes, err := schema.Indexes(ctx, productTable)
	if err != nil {
		return err
	}
	// Only MySQL and MariaDB can commit this DDL before recording the migration.
	// Other unique indexes may cover just active rows or report a different
	// constraint name to the catalogue writer. Leave them for the owner to move.
	dialect := db.From(ctx).Dialect()
	installed := false
	for _, index := range indexes {
		if !index.Unique || len(index.Columns) != 2 ||
			!slices.Contains(index.Columns, columns[0]) || !slices.Contains(index.Columns, columns[1]) {
			continue
		}
		if (dialect == db.MySQL || dialect == db.MariaDB) && index.Name == name && slices.Equal(index.Columns, columns) {
			installed = true
			continue
		}
		return fmt.Errorf("resolve existing unique index %s on demo_products before upgrading the catalogue", index.Name)
	}
	if installed {
		return nil
	}
	return schema.Alter(ctx, productTable, func(table *schema.Blueprint) {
		table.Unique(columns...).Name(name)
	})
}

func retireDemoProductDetails(ctx context.Context) error {
	if exists, err := schema.HasTable(ctx, detailTable); err != nil || !exists {
		return err
	}
	if err := checkDemoDetailSchema(ctx); err != nil {
		return err
	}
	if err := verifyDemoProductSKUs(ctx); err != nil {
		return err
	}
	return schema.Drop(ctx, detailTable)
}

// Keep the original read-only has_one projection and its public grid key.
// DISTINCT prevents MySQL and PostgreSQL from treating this view as writable.
func projectDemoProductDetails(ctx context.Context) error {
	if exists, err := schema.HasView(ctx, detailTable); err != nil || exists {
		return err
	}
	_, err := db.Exec(ctx, `CREATE VIEW demo_product_details AS
		SELECT DISTINCT id, id AS product_id, sku FROM demo_products WHERE sku IS NOT NULL`)
	return err
}
