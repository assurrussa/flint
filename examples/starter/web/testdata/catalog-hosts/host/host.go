// Package host builds the private database and Laravel app used by the two
// catalog examples. None of this setup is part of the installable module.
package host

import (
	"context"

	catalog "example.test/flint-catalog"
	"example.test/flint-consumer/bootstrap"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
)

// Supplier is the second host model using the package's code editor.
type Supplier struct {
	ID         int64
	VendorCode string
	Active     bool `db:",default"`
	Revision   int64
}

func (Supplier) ActiveOnly(q *model.Builder[Supplier]) *model.Builder[Supplier] {
	return q.WhereEq("active", true)
}

// Run keeps the host's Laravel login, migrations, sessions and site routes.
func Run[P any](prefix, sku, title string, cfg catalog.Config[P, Supplier]) error {
	conn, err := db.Open(db.Config{URL: "sqlite::memory:", MaxConnections: 1}, sqlite.Driver)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	if err := seed(conn.Context(context.Background()), sku, title); err != nil {
		return err
	}
	cfg.Connection = conn
	cfg.SupplierScope = (Supplier{}).ActiveOnly
	env := config.ReadEnv(".").With(map[string]string{
		"FLINT_BASE_PATH": prefix, "FLINT_INDEPENDENT_AUTH": "false", "FLINT_REALTIME": "false",
	})
	app, panel := bootstrap.BuildWithModules(env, func([]flint.Module) []flint.Module {
		modules := append(flint.StandardModules(), catalog.Module(cfg), flint.Locale())
		if env.Bool("FLINT_TEST_CATALOG_HINTS", false) {
			modules = append(modules, flint.Page(flint.PageOptions{
				ID: "catalog.guide", Path: "/catalog-guide", Title: "Product code guide", Component: "Catalog/Guide",
			}))
		}
		return modules
	})
	return panel.Run(app)
}

func seed(ctx context.Context, sku, title string) error {
	for _, statement := range []string{
		`CREATE TABLE products (id INTEGER PRIMARY KEY, sku TEXT NOT NULL, title TEXT NOT NULL,
			tags TEXT NOT NULL DEFAULT '[]', price INTEGER NOT NULL, published BOOLEAN NOT NULL DEFAULT 0,
			active BOOLEAN NOT NULL DEFAULT 1, revision INTEGER NOT NULL DEFAULT 1)`,
		`CREATE TABLE suppliers (id INTEGER PRIMARY KEY, vendor_code TEXT NOT NULL,
			active BOOLEAN NOT NULL DEFAULT 1, revision INTEGER NOT NULL DEFAULT 1)`,
		`INSERT INTO suppliers (id, vendor_code, active) VALUES (1, 'SUP-001', 1), (2, 'SUP-HIDDEN', 0)`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	_, err := db.Exec(ctx, `INSERT INTO products (id, sku, title, tags, price, active)
		VALUES (1, ?, ?, '["red"]', 120, 1), (2, 'HIDDEN', 'Inactive product', '[]', 10, 0)`, sku, title)
	return err
}
