// Package migrations holds the application's database migrations.
// make:migration writes each one and adds it to All.
package migrations

import "go.laravel.com/db"

// All are the application's migrations, which migrate runs in name order.
var All = []db.Migration{
	{Name: "2026_12_06_143012_create_products_table", Run: createProductsTable},
	{Name: "2026_12_06_151000_add_deleted_at_to_products_table", Run: addDeletedAtToProductsTable},
	{Name: "2026_12_06_153000_add_image_url_to_products_table", Run: addImageURLToProductsTable},
}
