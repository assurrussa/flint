package panel

import (
	"context"
	"path/filepath"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/testdata/resource-modules/models"
	"github.com/assurrussa/flint/access"
)

type staff string

func (s staff) AuthIdentifier() string  { return string(s) }
func (staff) AuthPassword() string      { return "" }
func (staff) AuthRememberToken() string { return "" }

func configFor(client flint.Client) flint.Config {
	return flint.Config{
		Client: client, BasePath: "/office",
		Authorize: func(_ context.Context, principal flint.Principal) error {
			if principal.Namespace == "laravel" && (principal.Subject == "reader" || principal.Subject == "editor") {
				return nil
			}
			return access.ErrDenied
		},
	}
}

func options[T any](scope func(*model.Builder[T]) *model.Builder[T]) func(*flint.Resource[T]) {
	return func(res *flint.Resource[T]) {
		res.Scope = crud.ModelScope(scope)
		res.Authorize = flint.AuthorizeModel(flint.ModelPolicy[staff, T]{
			ViewAny: func() auth.Ability[staff] {
				return func(context.Context, *staff) error { return nil }
			},
			Update: func(*T) auth.Ability[staff] {
				return func(_ context.Context, u *staff) error { return auth.Allow(*u == "editor") }
			},
		})
	}
}

func shopOptions() func(*flint.Resource[models.Product]) {
	return options(func(q *model.Builder[models.Product]) *model.Builder[models.Product] {
		return q.WhereEq("team", 1)
	})
}

func TestHosts(t *testing.T) {
	for _, client := range []flint.Client{flint.React, flint.Vue} {
		t.Run("shop/"+string(client), func(t *testing.T) {
			checkHost(t, client, shop(shopOptions()), "products", "title", "Desk", "1", "2",
				"CREATE TABLE products (id INTEGER PRIMARY KEY, title TEXT, team INTEGER, revision INTEGER)",
				"INSERT INTO products VALUES (1,'Desk',1,1),(2,'Private',2,1)")
		})
		t.Run("warehouse/"+string(client), func(t *testing.T) {
			inventory := warehouse(options(func(q *model.Builder[models.Stock]) *model.Builder[models.Stock] {
				return q.WhereEq("warehouse", 8)
			}))
			checkHost(t, client, inventory, "stocks", "caption", "Rack", "7", "8",
				"CREATE TABLE inventory (id INTEGER PRIMARY KEY, caption TEXT, warehouse INTEGER, version INTEGER)",
				"INSERT INTO inventory VALUES (1,'Rack',8,7),(2,'Private',7,7)")
		})
	}
}

func checkHost(t *testing.T, client flint.Client, module flint.Module, key, field, initial, revision, next string, setup ...string) {
	t.Helper()
	if module.ID != "app.inventory" || len(module.Resources) != 1 || len(module.Routes)+len(module.Permissions) != 0 {
		t.Fatalf("unexpected contribution from %q", module.ID)
	}
	dsn := "sqlite:" + filepath.Join(t.TempDir(), "host.sqlite")
	application := func(extra ...flint.Module) *laraveltest.Client {
		panel := flint.New(configFor(client), append(flint.StandardModules(), extra...)...)
		return laraveltest.New(t, laravel.Options{
			Drivers: []db.Driver{sqlite.Driver}, Packages: []laravel.Package{panel},
		}, laraveltest.Env(map[string]string{"DATABASE_URL": dsn, "SESSION_DRIVER": "memory"}))
	}
	app := application(module)
	for _, sql := range setup {
		if _, err := db.Exec(app.Context(), sql); err != nil {
			t.Fatal(err)
		}
	}
	reader, editor := staff("reader"), staff("editor")
	viewer, owner := app.ActingAs(&reader), app.ActingAs(&editor)
	base := "/office/" + key
	edit := base + "/1/edit"
	write := func(value string) map[string]any {
		return map[string]any{"revision": revision, "values": map[string]string{field: value}}
	}
	viewer.Get(base).AssertOK().AssertInertia("Flint/Resources/Index").AssertProp("total", 1).
		AssertProp("rows.0.values."+field, initial).AssertPropMissing("rows.0.editUrl")
	viewer.Get(edit).AssertStatus(403)
	viewer.PatchJSON(base+"/1", write("Denied")).AssertStatus(403)
	owner.Get(base + "/2/edit").AssertStatus(404)
	owner.PatchJSON(base+"/2", write("Hidden")).AssertStatus(404)
	owner.Get(edit).AssertOK().AssertProp("record.revision", revision).AssertProp("record.values."+field, initial)
	owner.PatchJSON(base+"/1", write("Saved")).AssertOK()
	owner.PatchJSON(base+"/1", write("Stale")).AssertStatus(409)
	removed := application().ActingAs(&editor)
	removed.Get(base).AssertStatus(404)
	removed.Get(edit).AssertStatus(404)
	removed.PatchJSON(base+"/1", write("Removed")).AssertStatus(404)
	application(module).ActingAs(&editor).Get(edit).AssertOK().
		AssertProp("record.revision", next).AssertProp("record.values."+field, "Saved")
}
