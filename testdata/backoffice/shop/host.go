package host

import (
	"context"

	"example.test/backoffice"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	flintaccess "github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/resource"
)

const (
	defaultBase     = "/office"
	sitePath        = "/store"
	loginPath       = sitePath + "/login"
	ownerID         = "42"
	readerID        = "43"
	itemName        = "Desk"
	initialRevision = "1"
	canEdit         = true
	hasField        = false
)

type Product struct {
	ID       int64
	Title    string
	Team     int64
	Revision int64
}

func (Product) TableName() string { return "shop_products" }

func application(base string, client flint.Client, _ bool) (laravel.Options, *flint.Panel) {
	cfg := flint.Config{
		BasePath: base, Client: client, ClientFS: clientFS(client), LoginURL: loginPath, HomeURL: sitePath,
	}
	verifyOwner := func(_ context.Context, p flint.Principal) error {
		if p.Namespace == "laravel" && p.Subject == ownerID {
			return nil
		}
		return flintaccess.ErrDenied
	}
	access := backoffice.Staff(verifyOwner)

	panel := backoffice.New(cfg, backoffice.Binding[Product]{
		NameColumn: "title", RevisionColumn: "revision",
		Scope: func(_ context.Context, q *model.Builder[Product]) *model.Builder[Product] {
			return q.WhereEq("team", 1)
		},
		Authorize: func(_ context.Context, op resource.Operation, _ *Product) error {
			if op == resource.List || op == resource.Update {
				return nil
			}
			return resource.ErrForbidden
		},
	}, access)
	return laravel.Options{
		Drivers: []db.Driver{sqlite.Driver}, Packages: []laravel.Package{panel},
		Migrations: []db.Migration{{Name: "2026_01_01_000000_shop", Run: install}},
		Routes: laravel.Routes{Web: func(r *routing.Router, _ *config.Config) {
			r.Get(sitePath, func(*web.Request) *web.Response { return web.HTML("Site " + sitePath) })
			r.Get(loginPath, func(*web.Request) *web.Response { return web.HTML("Login " + loginPath) })
		}},
	}, panel
}

func install(ctx context.Context) error {
	if _, err := db.Exec(ctx, `CREATE TABLE shop_products (
  id INTEGER PRIMARY KEY, title TEXT NOT NULL, team INTEGER NOT NULL, revision INTEGER NOT NULL
 )`); err != nil {
		return err
	}
	_, err := db.Exec(ctx, "INSERT INTO shop_products VALUES (1,'Desk',1,1),(2,'Private',2,1)")
	return err
}
