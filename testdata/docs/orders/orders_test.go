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

type ordersHarness struct {
	app         *laraveltest.Client
	journal     *audit.Journal
	members     map[flint.Principal]shop.Membership
	unavailable *error
	reads       *int
	ann, bob    *laraveltest.Client
	cy, dia     *laraveltest.Client
}

func setupOrders(t *testing.T, client flint.Client) ordersHarness {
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
			"customer TEXT, item TEXT, note TEXT, cost BIGINT, margin BIGINT, settled BOOLEAN)",
		"INSERT INTO orders VALUES " +
			"(1,1,1,'West','Desk','Rush',71177219,65599002,0)," +
			"(2,2,1,'East','Lamp','Wait',90271353,39187826,0)," +
			"(3,1,1,'North','Chair','Locked',44112233,12345678,1)",
	} {
		if _, err := db.Exec(app.Context(), sql); err != nil {
			t.Fatal(err)
		}
	}
	login := func(name staff) *laraveltest.Client { return app.ActingAs(&name) }
	return ordersHarness{
		app: app, journal: journal, members: members, unavailable: &unavailable, reads: &reads,
		ann: login("ann"), bob: login("bob"), cy: login("cy"), dia: login("dia"),
	}
}

func checkOrders(t *testing.T, client flint.Client) {
	t.Helper()
	h := setupOrders(t, client)
	const path = "/office/orders"

	detail := checkOrderViews(t, h, path)
	checkOrderWritesAndHistory(t, h, path)
	checkOrderExports(t, h, path)
	checkOrderIsolationAndOutage(t, h, path, detail)
}

func checkOrderViews(t *testing.T, h ordersHarness, path string) string {
	t.Helper()
	manager := h.ann.Get(path).AssertOK().AssertProp("total", 2).AssertProp("rows.0.values.customer", "West").
		AssertPropMissing("rows.0.values.cost").AssertPropMissing("rows.0.values.margin").
		AssertDontSee("71177219").AssertDontSee("65599002").AssertDontSee("East")
	if *h.reads != 1 {
		t.Fatalf("directory reads for one request = %d", *h.reads)
	}
	h.ann.Get(path + "?sort=cost").AssertStatus(400)
	detail := manager.Prop[string]("rows.0.detailUrl")
	h.ann.Get(detail).AssertOK().AssertJSONPath("values.note", "Rush").
		AssertDontSee("71177219").AssertDontSee("65599002")
	h.ann.Get(path+"/1/edit").AssertOK().AssertProp("record.values.note", "Rush").
		AssertPropMissing("record.values.cost").AssertPropMissing("record.values.margin").
		AssertDontSee("71177219").AssertDontSee("65599002")

	accounting := h.bob.Get(path).AssertOK().AssertProp("total", 2).
		AssertSee("71177219").AssertSee("65599002").AssertDontSee("East")
	financialDetail := accounting.Prop[string]("rows.0.detailUrl")
	h.bob.Get(financialDetail).AssertOK().AssertSee("71177219").AssertSee("65599002")
	h.bob.Get(path + "/1/edit").AssertOK().AssertSee("71177219")
	h.bob.Get(path + "?sort=cost").AssertOK()
	h.cy.Get(path).AssertOK().AssertProp("total", 1).AssertProp("rows.0.values.customer", "East").AssertDontSee("90271353")
	h.dia.Get(path).AssertOK().AssertProp("total", 1).AssertSee("90271353").AssertDontSee("71177219")
	return detail
}

func checkOrderWritesAndHistory(t *testing.T, h ordersHarness, path string) {
	t.Helper()
	write := func(rev string, values map[string]string) map[string]any {
		return map[string]any{"revision": rev, "values": values}
	}
	for _, key := range []string{"cost", "margin", "organization_id"} {
		h.ann.PatchJSON(path+"/1", write("1", map[string]string{"note": "Changed", key: "2"})).AssertStatus(422)
	}
	h.ann.PatchJSON(path+"/1", write("1", map[string]string{"note": "Paid"})).AssertOK().AssertDontSee("71177219")
	h.bob.PatchJSON(path+"/1", write("2", map[string]string{"cost": "71177220"})).AssertOK()

	// Settled orders lock cost via AuthorizeRecordFields while keeping note editable.
	h.bob.PatchJSON(path+"/3", write("1", map[string]string{"cost": "99"})).AssertStatus(422).
		AssertJSONPath("errorCodes.cost", "field_readonly")
	h.bob.PatchJSON(path+"/3", write("1", map[string]string{"note": "Checked"})).AssertOK()

	// Same resource history hides cost and margin changes from the manager.
	h.ann.GetJSON(path + "/1/history").AssertOK().AssertSee("Paid").
		AssertDontSee("71177219").AssertDontSee("71177220").AssertDontSee("65599002")
	h.bob.GetJSON(path + "/1/history").AssertOK().AssertSee("Paid").AssertSee("71177220")

	row, err := model.Find[shop.Order](h.app.Context(), 1)
	if err != nil || row.Revision != 3 || row.Note != "Paid" || row.OrganizationID != 1 ||
		row.Cost != 71177220 || row.Margin != 65599002 {
		t.Fatalf("stored order: %+v, %v", row, err)
	}
}

func checkOrderExports(t *testing.T, h ordersHarness, path string) {
	t.Helper()
	for _, format := range []excel.Format{excel.CSV, excel.XLSX} {
		request := url.Values{"format": {string(format)}}
		assertFile(t, h.ann.Post(path+"/export", request).AssertOK().Body, format,
			[]string{"customer", "item"}, [][]string{{"West", "Desk"}, {"North", "Chair"}})
		assertFile(t, h.bob.Post(path+"/export", request).AssertOK().Body, format,
			[]string{"customer", "item", "cost", "margin"},
			[][]string{{"West", "Desk", "71177220", "65599002"}, {"North", "Chair", "44112233", "12345678"}})
		h.ann.Post(path+"/export?sort=cost", request).AssertStatus(400)
		request.Set("fields", `["cost"]`)
		h.ann.Post(path+"/export", request).AssertStatus(400)
	}
}

func checkOrderIsolationAndOutage(t *testing.T, h ordersHarness, path, detail string) {
	t.Helper()
	write := func(rev string, values map[string]string) map[string]any {
		return map[string]any{"revision": rev, "values": values}
	}
	for _, blocked := range []string{detail, path + "/1/edit", path + "/1/history"} {
		h.cy.Get(blocked).AssertStatus(404)
	}
	h.cy.PatchJSON(path+"/1", write("3", map[string]string{"note": "Changed"})).AssertStatus(404)

	count := func(namespace, name string, want int) {
		t.Helper()
		ctx := flint.WithPrincipal(h.app.Context(), flint.Principal{Namespace: namespace, Subject: name})
		page, err := h.journal.History(ctx, audit.Subject("orders", "1"))
		if err != nil || len(page.Entries) != want {
			t.Fatalf("journal for %s/%s: %d entries, %v", namespace, name, len(page.Entries), err)
		}
	}
	count("laravel", "bob", 2)
	count("laravel", "dia", 0)
	count("other", "bob", 0)

	// A transfer never makes an old snapshot available in the new organization.
	if _, err := db.Exec(h.app.Context(), "UPDATE orders SET organization_id = 2 WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
	count("laravel", "bob", 0)
	count("laravel", "dia", 0)
	h.dia.Get(path + "/1/edit").AssertOK().AssertSee("71177220")
	h.dia.GetJSON(path + "/1/history").AssertOK().AssertDontSee("71177219")

	// Demoting an accountant immediately hides financial fields on the same URL.
	h.members[flint.Principal{Namespace: "laravel", Subject: "bob"}] = shop.Membership{OrganizationID: 1, Role: "manager"}
	h.bob.Get(path).AssertOK().AssertDontSee("44112233").AssertDontSee("12345678")
	delete(h.members, flint.Principal{Namespace: "laravel", Subject: "bob"})
	h.bob.Get(path).AssertStatus(403).AssertDontSee("North").AssertDontSee("44112233")

	// Even a previous positive membership cannot authorize a fresh request on error.
	*h.unavailable = errors.New("private directory outage")
	h.ann.Get(path).AssertStatus(503).AssertDontSee("North").AssertDontSee("44112233").AssertDontSee((*h.unavailable).Error())
	h.dia.PatchJSON(path+"/1", write("3", map[string]string{"cost": "2"})).AssertStatus(503).AssertDontSee("71177220")
	if after, err := model.Find[shop.Order](h.app.Context(), 1); err != nil || after.Cost != 71177220 || after.Revision != 3 {
		t.Fatalf("changed during directory outage: %+v, %v", after, err)
	}
	*h.unavailable = nil
	h.dia.Get(path).AssertOK().AssertSee("71177220")
	for _, invalid := range []shop.Membership{{Role: "manager"}, {OrganizationID: 1, Role: "guest"}} {
		h.members[flint.Principal{Namespace: "laravel", Subject: "ann"}] = invalid
		h.ann.Get(path).AssertStatus(403)
	}
}

func assertFile(t *testing.T, body string, format excel.Format, columns []string, wantRows [][]string) {
	t.Helper()
	var gotRows [][]string
	file := strings.NewReader(body)
	err := excel.Read(t.Context(), file, file.Size(), format, excel.ReadOptions{}, func(row excel.Record) error {
		if !slices.Equal(columns, row.Headers) || len(row.Errors) != 0 {
			t.Fatalf("%s downloaded %+v", format, row)
		}
		gotRows = append(gotRows, slices.Clone(row.Values))
		return nil
	})
	if err != nil || len(gotRows) != len(wantRows) {
		t.Fatalf("%s: got %d rows (%v), want %d, err=%v", format, len(gotRows), gotRows, len(wantRows), err)
	}
	for i := range wantRows {
		if !slices.Equal(gotRows[i], wantRows[i]) {
			t.Fatalf("%s row %d = %v, want %v", format, i, gotRows[i], wantRows[i])
		}
	}
}
