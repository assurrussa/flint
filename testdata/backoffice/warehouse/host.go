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
	"github.com/assurrussa/flint/resource/fields"
)

const (
	defaultBase     = "/ops"
	sitePath        = "/depot"
	loginPath       = sitePath + "/login"
	ownerID         = "73"
	readerID        = "74"
	itemName        = "Rack"
	initialRevision = "7"
	canEdit         = false
	hasField        = true
)

type Stock struct {
	ID        int64
	Caption   string
	Warehouse int64
	Version   int64
}

func (Stock) TableName() string { return "inventory" }

func application(base string, client flint.Client, local bool) (laravel.Options, *flint.Panel) {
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
	modules := []flint.Module{access}
	if local {
		modules = append(modules, flint.Module{ID: "warehouse.fields", ResourcePatches: []flint.ResourcePatch{
			flint.ExtendResource[Stock]("items", func(x *flint.ResourceExtension[Stock]) {
				x.Fields = append(x.Fields, fields.Integer("warehouse", "Warehouse"))
			}),
		}})
	}
	panel := backoffice.New(cfg, backoffice.Binding[Stock]{
		NameColumn: "caption", RevisionColumn: "version",
		Scope: func(_ context.Context, q *model.Builder[Stock]) *model.Builder[Stock] {
			return q.WhereEq("warehouse", 8)
		},
		Authorize: func(_ context.Context, op resource.Operation, _ *Stock) error {
			if op == resource.List {
				return nil
			}
			return resource.ErrForbidden
		},
	}, modules...)
	return laravel.Options{
		Drivers: []db.Driver{sqlite.Driver}, Packages: []laravel.Package{panel},
		Migrations: []db.Migration{{Name: "2026_01_01_000000_warehouse", Run: install}},
		Routes: laravel.Routes{Web: func(r *routing.Router, _ *config.Config) {
			r.Get(sitePath, func(*web.Request) *web.Response { return web.HTML("Site " + sitePath) })
			r.Get(loginPath, func(*web.Request) *web.Response { return web.HTML("Login " + loginPath) })
		}},
	}, panel
}

func install(ctx context.Context) error {
	if _, err := db.Exec(ctx, `CREATE TABLE inventory (
  id INTEGER PRIMARY KEY, caption TEXT NOT NULL, warehouse INTEGER NOT NULL, version INTEGER NOT NULL
 )`); err != nil {
		return err
	}
	_, err := db.Exec(ctx, "INSERT INTO inventory VALUES (1,'Rack',8,7),(2,'Private',7,1)")
	return err
}
