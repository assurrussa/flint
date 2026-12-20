package orders_test

import (
	"context"
	"errors"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	audit "github.com/assurrussa/laravel-go-audit"
	excel "github.com/assurrussa/laravel-go-excel"
	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	shop "github.com/assurrussa/flint/testdata/docs/orders"
)

type staff string

func (s staff) AuthIdentifier() string  { return string(s) }
func (staff) AuthPassword() string      { return "" }
func (staff) AuthRememberToken() string { return "" }

func TestOrders(t *testing.T) {
	for _, client := range []flint.Client{flint.React, flint.Vue} {
		t.Run(string(client), func(t *testing.T) { checkOrders(t, client) })
	}
}

func checkOrders(t *testing.T, client flint.Client) {
	t.Helper()
	members := map[flint.Principal]shop.Membership{
		{Namespace: "laravel", Subject: "ann"}: {OrganizationID: 1, Role: "manager"},
		{Namespace: "laravel", Subject: "bob"}: {OrganizationID: 1, Role: "accountant"},
		{Namespace: "laravel", Subject: "cy"}:  {OrganizationID: 2, Role: "manager"},
		{Namespace: "laravel", Subject: "dia"}: {OrganizationID: 2, Role: "accountant"},
	}
	var unavailable error
	reads := 0
	panel, journal := shop.Panel(client, func(_ context.Context, p flint.Principal) (shop.Membership, error) {
		reads++
		return members[p], unavailable
	})
	dsn := "sqlite:" + filepath.Join(t.TempDir(), "orders.sqlite")
	app := laraveltest.New(t, laravel.Options{
		Drivers: []db.Driver{sqlite.Driver}, Packages: []laravel.Package{panel}, Migrations: journal.Migrations(),
	}, laraveltest.Env(map[string]string{"DATABASE_URL": dsn, "SESSION_DRIVER": "memory"}))
	app.Command("migrate --force").AssertSuccessful()
	for _, sql := range []string{
		"CREATE TABLE orders (id BIGINT PRIMARY KEY, organization_id BIGINT, revision BIGINT, " +
			"customer TEXT, item TEXT, note TEXT, cost BIGINT, margin BIGINT)",
		"INSERT INTO orders VALUES (1,1,1,'West','Desk','Rush',71177219,65599002), (2,2,1,'East','Lamp','Wait',90271353,39187826)",
	} {
		if _, err := db.Exec(app.Context(), sql); err != nil {
			t.Fatal(err)
		}
	}
	login := func(name staff) *laraveltest.Client { return app.ActingAs(&name) }
	ann, bob, cy, dia := login("ann"), login("bob"), login("cy"), login("dia")
	const orders, books = "/office/orders", "/office/accounting-orders"
	manager := ann.Get(orders).AssertOK().AssertProp("total", 1).AssertProp("rows.0.values.customer", "West").
		AssertPropMissing("rows.0.values.cost").AssertPropMissing("rows.0.values.margin").
		AssertDontSee("71177219").AssertDontSee("65599002").AssertDontSee("East").AssertDontSee(books)
	if reads != 1 {
		t.Fatalf("directory reads for one request = %d", reads)
	}
	detail := manager.Prop[string]("rows.0.detailUrl")
	ann.Get(detail).AssertOK().AssertJSONPath("values.note", "Rush").AssertDontSee("71177219").AssertDontSee("65599002")
	ann.Get(orders+"/1/edit").AssertOK().AssertProp("record.values.note", "Rush").
		AssertPropMissing("record.values.cost").AssertPropMissing("record.values.margin").
		AssertDontSee("71177219").AssertDontSee("65599002")
	accounting := bob.Get(books).AssertOK().AssertProp("total", 1).AssertSee("71177219").AssertSee("65599002").AssertDontSee("East")
	financialDetail := accounting.Prop[string]("rows.0.detailUrl")
	bob.Get(financialDetail).AssertOK().AssertSee("71177219").AssertSee("65599002")
	bob.Get(books + "/1/edit").AssertOK().AssertSee("71177219")
	cy.Get(orders).AssertOK().AssertProp("total", 1).AssertProp("rows.0.values.customer", "East").AssertDontSee("90271353")
	dia.Get(books).AssertOK().AssertProp("total", 1).AssertSee("90271353").AssertDontSee("71177219")
	write := func(rev string, values map[string]string) map[string]any {
		return map[string]any{"revision": rev, "values": values}
	}
	for _, key := range []string{"cost", "margin", "organization_id"} {
		ann.PatchJSON(orders+"/1", write("1", map[string]string{"note": "Changed", key: "2"})).AssertStatus(422)
	}
	ann.PatchJSON(orders+"/1", write("1", map[string]string{"note": "Paid"})).AssertOK().AssertDontSee("71177219")
	bob.PatchJSON(books+"/1", write("2", map[string]string{"cost": "71177220"})).AssertOK()
	ann.GetJSON(orders + "/1/history").AssertOK().AssertSee("Paid").
		AssertDontSee("71177219").AssertDontSee("71177220").AssertDontSee("65599002")
	bob.GetJSON(books + "/1/history").AssertOK().AssertSee("71177220")
	for _, format := range []excel.Format{excel.CSV, excel.XLSX} {
		request := url.Values{"format": {string(format)}}
		assertFile(t, ann.Post(orders+"/export", request).AssertOK().Body, format,
			[]string{"customer", "item"}, []string{"West", "Desk"})
		assertFile(t, bob.Post(books+"/export", request).AssertOK().Body, format,
			[]string{"customer", "item", "cost", "margin"}, []string{"West", "Desk", "71177220", "65599002"})
		ann.Post(books+"/export", request).AssertStatus(403)
		request.Set("fields", `["cost"]`)
		ann.Post(orders+"/export", request).AssertStatus(400)
	}
	for _, path := range []string{books, financialDetail, books + "/1/history"} {
		ann.Get(path).AssertStatus(403)
	}
	for _, path := range []string{detail, orders + "/1/edit", orders + "/1/history"} {
		cy.Get(path).AssertStatus(404)
	}
	ann.Get(books + "/1/edit").AssertStatus(404)
	ann.PatchJSON(books+"/1", write("3", map[string]string{"cost": "2"})).AssertStatus(404)
	cy.PatchJSON(orders+"/1", write("3", map[string]string{"note": "Changed"})).AssertStatus(404)
	row, err := model.Find[shop.Order](app.Context(), 1)
	if err != nil || row.Revision != 3 || row.Note != "Paid" || row.OrganizationID != 1 ||
		row.Cost != 71177220 || row.Margin != 65599002 {
		t.Fatalf("stored order: %+v, %v", row, err)
	}
	count := func(namespace, name string, want int) {
		t.Helper()
		ctx := flint.WithPrincipal(app.Context(), flint.Principal{Namespace: namespace, Subject: name})
		page, err := journal.History(ctx, audit.Subject("accounting-orders", "1"))
		if err != nil || len(page.Entries) != want {
			t.Fatalf("journal for %s/%s: %d entries, %v", namespace, name, len(page.Entries), err)
		}
	}
	count("laravel", "bob", 1)
	count("laravel", "ann", 0)
	count("laravel", "dia", 0)
	count("other", "bob", 0)
	// A transfer never makes an old snapshot available in the new organization.
	if _, err := db.Exec(app.Context(), "UPDATE orders SET organization_id = 2 WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
	count("laravel", "bob", 0)
	count("laravel", "dia", 0)
	dia.Get(books + "/1/edit").AssertOK().AssertSee("71177220")
	dia.GetJSON(books + "/1/history").AssertOK().AssertDontSee("71177219")
	members[flint.Principal{Namespace: "laravel", Subject: "bob"}] = shop.Membership{OrganizationID: 1, Role: "manager"}
	bob.Get(books).AssertStatus(403)
	bob.Get(orders).AssertOK().AssertDontSee("71177220")
	delete(members, flint.Principal{Namespace: "laravel", Subject: "bob"})
	bob.Get(orders).AssertStatus(403).AssertDontSee("West").AssertDontSee("71177220")
	// Even a previous positive membership cannot authorize a fresh request on error.
	unavailable = errors.New("private directory outage")
	ann.Get(orders).AssertStatus(503).AssertDontSee("West").AssertDontSee("71177220").AssertDontSee(unavailable.Error())
	dia.PatchJSON(books+"/1", write("3", map[string]string{"cost": "2"})).AssertStatus(503).AssertDontSee("71177220")
	if after, err := model.Find[shop.Order](app.Context(), 1); err != nil || after.Cost != 71177220 || after.Revision != 3 {
		t.Fatalf("changed during directory outage: %+v, %v", after, err)
	}
	unavailable = nil
	dia.Get(books).AssertOK().AssertSee("71177220")
	for _, invalid := range []shop.Membership{{Role: "manager"}, {OrganizationID: 1, Role: "guest"}} {
		members[flint.Principal{Namespace: "laravel", Subject: "ann"}] = invalid
		ann.Get(orders).AssertStatus(403)
	}
}

func assertFile(t *testing.T, body string, format excel.Format, columns, values []string) {
	t.Helper()
	rows := 0
	file := strings.NewReader(body)
	err := excel.Read(t.Context(), file, file.Size(), format, excel.ReadOptions{}, func(row excel.Record) error {
		rows++
		if !slices.Equal(columns, row.Headers) || !slices.Equal(values, row.Values) || len(row.Errors) != 0 {
			t.Fatalf("%s downloaded %+v", format, row)
		}
		return nil
	})
	if err != nil || rows != 1 {
		t.Fatalf("%s: %d rows, %v", format, rows, err)
	}
}
