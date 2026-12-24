package panel

import (
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource/fields"
	"github.com/assurrussa/flint/testdata/resource-modules/models"
)

func TestGeneratedFieldsDenyAccessUntilReviewed(t *testing.T) {
	for _, client := range []flint.Client{flint.React, flint.Vue} {
		panel := flint.New(configFor(client), flint.CRUD(InvoiceResource(),
			SampleResource(flint.Concurrency{RevisionColumn: "revision"})))
		app := laraveltest.New(t, laravel.Options{
			Drivers: []db.Driver{sqlite.Driver}, Packages: []laravel.Package{panel},
		}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:", "SESSION_DRIVER": "memory"}))
		editor := staff("editor")
		viewer := app.ActingAs(&editor)
		for _, path := range []string{"/office/invoices", "/office/samples"} {
			viewer.Get(path).AssertStatus(403)
			viewer.Get(path + "/create").AssertStatus(403)
			viewer.PostJSON(path, map[string]any{"values": map[string]string{"subject": "Hidden"}}).AssertStatus(403)
		}
	}
}

func TestRegistrations(t *testing.T) {
	items := shop(shopOptions()).Resources
	module := InventoryModule(items...)
	items[0] = flint.Registration{}
	opts := shopOptions()
	title := fields.Text("title", "Title", fields.Editable())
	wrongType := InventoryModule(MismatchResource(opts, title))
	missing := InventoryModule(UnknownResource(opts, title))
	primary := InventoryModule(PrimaryResource(opts, title))
	unscoped := shop(func(r *flint.Resource[models.Product]) {
		opts(r)
		r.Scope = nil
	})
	noPolicy := shop(func(r *flint.Resource[models.Product]) {
		opts(r)
		r.Authorize = nil
	})
	for _, tc := range []struct {
		name string
		add  []flint.Module
		want string
	}{
		{"independent registration slice", []flint.Module{module}, ""},
		{"invalid revision type", []flint.Module{wrongType}, "requires its own int64 column"},
		{"missing revision", []flint.Module{missing}, "requires its own int64 column"},
		{"primary key revision", []flint.Module{primary}, "requires its own int64 column"},
		{"nil scope", []flint.Module{unscoped}, "requires a scope and authorization policy"},
		{"nil policy", []flint.Module{noPolicy}, "requires a scope and authorization policy"},
		{"duplicate ID", []flint.Module{module, InventoryModule()}, "duplicate module ID"},
		{"duplicate key", []flint.Module{module, {ID: "app.other", Resources: module.Resources}}, "duplicate resource"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			panel := flint.New(configFor(flint.React), append(flint.StandardModules(), tc.add...)...)
			app, err := laravel.New(laravel.Options{
				Env: config.NewEnv(map[string]string{"APP_ENV": "testing"}), Packages: []laravel.Package{panel},
			})
			if err == nil {
				defer app.Close()
			}
			if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("registration error = %v, want %q", err, tc.want)
			}
		})
	}
}
