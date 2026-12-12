package flint_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

// Product is the host's Laravel model. It has no panel-specific methods.
type Product struct {
	ID        int64
	Name      string
	Price     int64
	Active    bool
	Revision  int64
	DeletedAt *time.Time
}

// ExampleModel adds a product catalogue to an application's existing Laravel options.
func ExampleModel() {
	var options laravel.Options
	panel := flint.NewWithModules(flint.Config{AuthorizePrincipal: authorizeStaff},
		flint.Sidebar(), flint.CRUD(products()))
	options.Packages = append(options.Packages, panel)
	fmt.Println(panel.URL("/products"))
	// Output: /admin/products
}

func products() flint.Registration {
	return flint.Model(flint.Resource[Product]{
		Key: "products", Title: "Products",
		Fields: []flint.Field{
			fields.Text("name", "Name", fields.Editable(), fields.Required(), fields.Searchable()),
			fields.Integer("price", "Price in cents", fields.Editable(), fields.Required(), fields.Sortable()),
			fields.Boolean("active", "Active", fields.Editable(), fields.Filterable()),
		},
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		SoftDelete:  true,
	}, flint.ModelOptions[Product]{
		Scope: productScope, Authorize: authorizeProduct,
	})
}

// The example host has one staff member. Use the application's membership check here.
func authorizeStaff(_ context.Context, actor flint.Principal) error {
	if actor.Namespace == "laravel" && actor.Subject == "42" {
		return nil
	}
	return resource.ErrForbidden
}

func productScope(_ context.Context, q *model.Builder[Product]) *model.Builder[Product] {
	// Staff share one catalogue. Flint filters by deletion state.
	return q
}

func authorizeProduct(_ context.Context, operation resource.Operation, row *Product) error {
	switch operation {
	case resource.List, resource.Create, resource.Update, resource.Restore:
	case resource.Delete:
		if row == nil || row.Active {
			return resource.ErrForbidden
		}
	default:
		return resource.ErrForbidden
	}
	return nil
}

type exampleUser string

func (u exampleUser) AuthIdentifier() string  { return string(u) }
func (exampleUser) AuthPassword() string      { return "" }
func (exampleUser) AuthRememberToken() string { return "" }

func TestModelWithHostAuth(t *testing.T) {
	const path = "/admin/products"
	const chair = path + "/2"
	for _, frontend := range []flint.Client{flint.React, flint.Vue} {
		t.Run(string(frontend), func(t *testing.T) {
			panel := flint.NewWithModules(flint.Config{AuthorizePrincipal: authorizeStaff, Client: frontend},
				flint.Sidebar(), flint.CRUD(products()))
			client := laraveltest.New(t, laravel.Options{
				Drivers:  []db.Driver{sqlite.Driver},
				Packages: []laravel.Package{panel},
			}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:", "SESSION_DRIVER": "memory"}))
			if err := schema.Create(client.Context(), "products", func(table *schema.Blueprint) {
				table.ID()
				table.String("name")
				table.BigInteger("price")
				table.Boolean("active")
				table.BigInteger("revision")
				table.SoftDeletes()
			}); err != nil {
				t.Fatal(err)
			}
			client.WithoutRedirects().Get(path).AssertRedirect("/login")
			customer, operator := exampleUser("7"), exampleUser("42")
			client.ActingAs(&customer).Get(path).AssertStatus(http.StatusForbidden)
			staff := client.ActingAs(&operator)
			for _, values := range []map[string]any{
				{"name": "Desk", "price": "15000", "active": true},
				{"name": "Chair", "price": "5000", "active": false},
			} {
				staff.PostJSON(path, map[string]any{"values": values}).AssertOK()
			}
			staff.Get(path+"?sort=price").AssertOK().AssertInertia("Flint/Resources/Index").AssertProp("total", 2).
				AssertProp("rows.0.values.name", "Chair").AssertProp("rows.0.deleteUrl", chair)
			staff.Get(path+"?filter.search=Desk").AssertOK().AssertProp("total", 1).
				AssertProp("rows.0.values.name", "Desk").AssertPropMissing("rows.0.deleteUrl")
			staff.Get(path+"?filter.active=false").AssertOK().AssertProp("total", 1).AssertProp("rows.0.values.name", "Chair")
			staff.DeleteJSON(path+"/1", map[string]string{"revision": "1"}).AssertStatus(http.StatusForbidden)

			staff.Get(chair + "/edit").AssertOK().AssertInertia("Flint/Resources/Form")
			staff.PatchJSON(chair, map[string]any{"revision": "1", "values": map[string]string{"price": "5500"}}).AssertOK()
			staff.DeleteJSON(chair, map[string]string{"revision": "2"}).AssertOK()
			staff.Get(path+"?filter.deleted=true").AssertOK().AssertProp("rows.0.restoreUrl", chair+"/restore").
				AssertProp("rows.0.revision", "3")
			ctx := flint.WithPrincipal(client.Context(), flint.Principal{Namespace: "laravel", Subject: operator.AuthIdentifier()})
			if _, err := panel.ReadRecord(ctx, "products", "2"); !errors.Is(err, resource.ErrNotFound) {
				t.Fatalf("read from trash: %v", err)
			}
			staff.PatchJSON(chair+"/restore", map[string]string{"revision": "3"}).AssertOK()
			staff.Get(path+"?filter.search=Chair").AssertOK().
				AssertProp("rows.0.values.price", "5500").AssertProp("rows.0.revision", "4")
			detail, err := panel.ReadRecord(ctx, "products", "2")
			want := map[string]any{"name": "Chair", "price": "5500", "active": false}
			if err != nil || detail.ID != "2" || !maps.Equal(detail.Values, want) {
				t.Fatalf("restored product = %+v, %v", detail, err)
			}
		})
	}
}
