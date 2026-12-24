package guides_test

import (
	"context"
	"path/filepath"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/testdata/docs/guides"
	"github.com/assurrussa/flint/access"
)

type staffUser string

func (u staffUser) AuthIdentifier() string  { return string(u) }
func (staffUser) AuthPassword() string      { return "" }
func (staffUser) AuthRememberToken() string { return "" }

func admitAll(_ context.Context, principal flint.Principal) error {
	if principal.Subject == "" {
		return access.ErrDenied
	}
	return nil
}

func actingAs(app *laraveltest.Client, id string) *laraveltest.Client {
	user := staffUser(id)
	return app.ActingAs(&user)
}

func newTestApp(t *testing.T, panel *flint.Panel, dbName string) *laraveltest.Client {
	t.Helper()
	dsn := "sqlite:" + filepath.Join(t.TempDir(), dbName)
	app := laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{panel},
	}, laraveltest.Env(map[string]string{
		"DATABASE_URL":   dsn,
		"SESSION_DRIVER": "memory",
	}))
	app.Command("migrate --force").AssertSuccessful()
	return app
}

func TestGuideResources(t *testing.T) {
	t.Parallel()

	policy := guides.StorePricePolicy{
		Visible: func(_ context.Context, q *model.Builder[guides.StorePrice]) *model.Builder[guides.StorePrice] {
			return q
		},
		Authorize: func(ctx context.Context, op resource.Operation, _ *guides.StorePrice) error {
			if _, ok := flint.PrincipalFrom(ctx); !ok {
				return resource.ErrForbidden
			}
			switch op {
			case resource.List, resource.Update:
				return nil
			case resource.Create, resource.Delete, resource.Restore, resource.ForceDelete, resource.Export, resource.Import:
				return resource.ErrForbidden
			default:
				return resource.ErrForbidden
			}
		},
	}

	panel := flint.New(
		flint.Config{Client: flint.React, Authorize: admitAll},
		flint.Shell(
			flint.CRUD(
				guides.ProductResource(),
				guides.OrderFieldsResource(),
				guides.StorePriceBatchEdit(policy),
			),
		)...,
	)

	app := newTestApp(t, panel, "guides.sqlite")
	for _, stmt := range []string{
		"CREATE TABLE sellers (id BIGINT PRIMARY KEY, name TEXT)",
		"CREATE TABLE products (id BIGINT PRIMARY KEY, tenant_id BIGINT, sku TEXT, name TEXT, " +
			"seller_id BIGINT, status TEXT, revision BIGINT)",
		"CREATE TABLE orders (id BIGINT PRIMARY KEY, organization_id BIGINT, customer TEXT, " +
			"note TEXT, cost BIGINT, margin BIGINT, settled BOOLEAN, revision BIGINT)",
		"CREATE TABLE store_prices (id BIGINT PRIMARY KEY, sku TEXT, price BIGINT, active BOOLEAN, version BIGINT)",
		"INSERT INTO sellers VALUES (1, 'North Supply')",
		"INSERT INTO products VALUES (1, 1, 'SKU-1', 'Desk', 1, 'active', 1), (2, 2, 'SKU-2', 'Other', 1, 'draft', 1)",
		"INSERT INTO orders VALUES (1, 1, 'Acme', 'Rush', 1200, 400, 0, 1), (2, 1, 'Beta', 'Done', 900, 300, 1, 1)",
		"INSERT INTO store_prices VALUES (1, 'SKU-1', 1500, 1, 1)",
	} {
		if _, err := db.Exec(app.Context(), stmt); err != nil {
			t.Fatal(err)
		}
	}

	manager := actingAs(app, "manager")
	manager.Get("/admin/products").AssertOK().
		AssertProp("total", 1).
		AssertProp("rows.0.values.sku", "SKU-1").
		AssertSee("North Supply")

	manager.Get("/admin/orders").AssertOK().
		AssertProp("total", 2).
		AssertPropMissing("rows.0.values.cost").
		AssertPropMissing("rows.0.values.margin").
		AssertDontSee("1200")

	accountant := actingAs(app, "accountant")
	accountant.Get("/admin/orders").AssertOK().
		AssertProp("total", 2).
		AssertSee("1200").
		AssertSee("400")

	manager.Get("/admin/store-prices").AssertOK().
		AssertProp("total", 1).
		AssertProp("rows.0.values.sku", "SKU-1")
}

func TestGuidePanels(t *testing.T) {
	t.Parallel()

	t.Run("AccessPanel", func(t *testing.T) {
		t.Parallel()
		panel := guides.AccessPanel(flint.Config{Client: flint.React})
		app := newTestApp(t, panel, "access.sqlite")
		if err := panel.Access().Start(app.Context()); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(panel.Access().Stop)
		if err := panel.Access().WaitReady(app.Context()); err != nil {
			t.Fatal(err)
		}
		app.Get("/admin/login").AssertOK()
	})

	t.Run("IndependentAuthPanel", func(t *testing.T) {
		t.Parallel()
		panel := guides.IndependentAuthPanel(nil)
		app := newTestApp(t, panel, "auth.sqlite")
		if err := panel.Access().Start(app.Context()); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(panel.Access().Stop)
		if err := panel.Access().WaitReady(app.Context()); err != nil {
			t.Fatal(err)
		}
		app.Get("/admin/login").AssertOK()
	})

	t.Run("WorkspacePanel", func(t *testing.T) {
		t.Parallel()
		salesModule := flint.Module{
			ID: "reports",
			Routes: flint.Prefix("/reports",
				flint.GetGrid("/sales", func(r *web.Request) *web.Response {
					return flint.RenderGrid(r, flint.Grid{
						Columns: []flint.GridColumn{{Key: "name", Label: "Name"}},
					})
				}).Menu("reports.sales", "Sales"),
			),
		}
		panel := guides.WorkspacePanel(flint.Config{Client: flint.React, Authorize: admitAll}, salesModule)
		app := newTestApp(t, panel, "workspace.sqlite")
		actingAs(app, "manager").Get("/admin/reports/sales").AssertOK()
	})

	t.Run("HostPanel", func(t *testing.T) {
		t.Parallel()
		reports := flint.Module{
			ID: "reports.sales",
			Routes: flint.Prefix("/sales",
				flint.Get("/", func(r *web.Request) *web.Response {
					return flint.Info(r, "Sales", "Select a period.")
				}).Renders(flint.InfoPage).Menu("reports.sales", "Sales"),
			),
		}
		panel := guides.HostPanel(nil, admitAll, reports)
		app := newTestApp(t, panel, "host.sqlite")
		app.Get("/office").AssertRedirect("/staff/sign-in")
		actingAs(app, "manager").Get("/office/sales").AssertOK()
	})
}
