package laravelmodel_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type (
	billDetails struct{ Subtitle *string }
	fieldBill   struct {
		ID       int64
		Heading  string      `db:"subject"`
		Details  billDetails `db:"details,embed"`
		SellerID int64
		Seller   *fieldSeller `model:"belongs_to,foreign_key=seller_id"`
		Revision int64
	}
)

func (*fieldBill) TableName() string { return "field_invoices" }

type fieldSeller struct {
	ID          int64
	DisplayName string `db:"company"`
}

func (fieldSeller) TableName() string { return "field_sellers" }

func billDefinition() resource.Definition[fieldBill] {
	return resource.Definition[fieldBill]{
		Key: "invoices", Title: "Invoices", Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{
			fields.Text("title", "Title", fields.Column("subject")),
			fields.Text("details_subtitle", "Subtitle"),
			fields.Text("seller.company", "Company"),
		},
	}
}

func billOptions() laravelmodel.Options[fieldBill] {
	return laravelmodel.Options[fieldBill]{
		Scope:     func(_ context.Context, q *model.Builder[fieldBill]) *model.Builder[fieldBill] { return q },
		Authorize: func(context.Context, resource.Operation, *fieldBill) error { return resource.ErrForbidden },
	}
}

func mapping(t *testing.T, report laravelmodel.FieldMap, key string) laravelmodel.FieldMapping {
	t.Helper()
	for _, field := range report.Fields {
		if field.Key == key {
			return field
		}
	}
	t.Fatalf("missing %s in %+v", key, report)
	return laravelmodel.FieldMapping{}
}

func TestFieldMapWriters(t *testing.T) {
	resourceDatabases(t, checkFieldWriters)
}

func TestFieldMapRelationColumns(t *testing.T) {
	t.Parallel()
	type location struct {
		ID       int64  `db:"place_key"`
		Code     string `db:"public_code"`
		Name     string
		BranchID int64
	}
	type branch struct {
		ID          int64 `db:"branch_key"`
		LocationID  int64
		BillingCode string
		Location    *location  `model:"belongs_to"`
		Billing     *location  `model:"belongs_to,foreign_key=billing_code,owner_key=public_code"`
		Locations   []location `model:"has_many,local_key=branch_key,foreign_key=branch_id"`
	}
	def := resource.Definition[branch]{
		Key: "branches", Title: "Branches",
		Fields: []resource.Field{
			fields.Text("location.name", "Place"), fields.Text("billing.name", "Billing"),
			fields.Text("locations.name", "Branches"),
		},
	}
	opts := laravelmodel.Options[branch]{
		Scope:     func(_ context.Context, q *model.Builder[branch]) *model.Builder[branch] { return q },
		Authorize: func(context.Context, resource.Operation, *branch) error { return resource.ErrForbidden },
	}
	compiled, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	report := laravelmodel.InspectFields(t.Context(), compiled, false)
	counts := map[string]int{}
	for _, field := range report.Fields {
		counts[field.Table+"."+field.Column]++
	}
	for _, column := range []string{
		"branches.branch_key", "branches.location_id", "branches.billing_code",
		"locations.place_key", "locations.public_code", "locations.branch_id",
	} {
		if counts[column] != 1 {
			t.Fatalf("expected one mapping for %s: %v", column, counts)
		}
	}
}

func checkFieldWriters(t *testing.T, dsn string, driver db.Driver) {
	t.Helper()
	if testing.Short() {
		t.Skip("full suite")
	}
	app, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(t.TempDir(), "application.sqlite")}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	ctx := app.Context(t.Context())
	catalog, err := db.Open(db.Config{URL: dsn}, driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = catalog.Close() })
	business := catalog.Context(t.Context())
	createFieldTables(t, ctx, true)
	createFieldTables(t, business, false)
	opts := billOptions()
	opts.Connection = catalog
	checkFieldMigration(t, ctx, business, opts)
}

func createFieldTables(t *testing.T, c context.Context, complete bool) {
	t.Helper()
	if err := schema.Create(c, "field_invoices", func(b *schema.Blueprint) {
		b.ID()
		b.BigInteger("revision")
		b.String("details_subtitle").Nullable()
		b.BigInteger("seller_id")
		if complete {
			b.String("subject")
		}
	}); err != nil {
		t.Fatal(err)
	}
	if err := schema.Create(c, "field_sellers", func(b *schema.Blueprint) {
		b.ID()
		if complete {
			b.String("company")
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, name := range []string{"field_sellers", "field_invoices"} {
			if err := schema.DropIfExists(context.WithoutCancel(c), name); err != nil {
				t.Error(err)
			}
		}
	})
}

func checkFieldMigration(t *testing.T, ctx, business context.Context, opts laravelmodel.Options[fieldBill]) {
	t.Helper()
	catalog := opts.Connection
	compiled, err := laravelmodel.Compile(billDefinition(), opts)
	if err != nil {
		t.Fatal(err)
	}
	static := laravelmodel.InspectFields(ctx, compiled, false)
	title := mapping(t, static, "title")
	sub := mapping(t, static, "details_subtitle")
	if !static.OK || title.Status != "unchecked" || title.GoField != "Heading" || title.Column != "subject" ||
		sub.GoField != "Details.Subtitle" || sub.GoType != "*string" {
		t.Fatalf("bad static map: %+v", static)
	}
	report := laravelmodel.InspectFields(ctx, compiled, true)
	related := mapping(t, report, "seller.company")
	if report.OK || report.Connection != "resource" || mapping(t, report, "title").Status != "missing" ||
		mapping(t, report, "details_subtitle").Status != "found" ||
		related.Status != "missing" || related.Table != "field_sellers" ||
		related.Relation != "belongs_to" || related.GoField != "DisplayName" {
		t.Fatalf("wrong writer, embedded field or relationship: %+v", report)
	}
	for _, statement := range []string{
		"ALTER TABLE field_invoices ADD COLUMN subject VARCHAR(255)", "ALTER TABLE field_sellers ADD COLUMN company VARCHAR(255)",
	} {
		if _, err := db.Exec(business, statement); err != nil {
			t.Fatal(err)
		}
	}
	if checked := laravelmodel.InspectFields(ctx, compiled, true); !checked.OK {
		t.Fatalf("migration not picked up: %+v", checked)
	}
	checkMissingRelationKeys(t, ctx, business, compiled)
	opts.Connection = nil
	opts.Scope = func(_ context.Context, q *model.Builder[fieldBill]) *model.Builder[fieldBill] { return q.On(catalog) }
	scoped, err := laravelmodel.Compile(billDefinition(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := schema.Drop(business, "field_sellers"); err != nil {
		t.Fatal(err)
	}
	if check := laravelmodel.InspectFields(ctx, scoped, true); check.OK || mapping(t, check, "seller.company").Status != "missing" {
		t.Fatalf("scope on wrong connection: %+v", check)
	}
	const view = "CREATE VIEW field_sellers AS SELECT DISTINCT id, subject AS company FROM field_invoices"
	if _, err := db.Exec(business, view); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(context.WithoutCancel(business), "DROP VIEW field_sellers"); err != nil {
			t.Error(err)
		}
	})
	if check := laravelmodel.InspectFields(ctx, scoped, true); !check.OK || mapping(t, check, "seller.company").Status != "found" {
		t.Fatalf("read-only projection has an available column: %+v", check)
	}
}

func checkMissingRelationKeys(t *testing.T, ctx, business context.Context, compiled laravelmodel.Compiled) {
	t.Helper()
	for _, key := range []struct{ table, column string }{
		{"field_invoices", "seller_id"}, {"field_sellers", "id"},
	} {
		alter := "ALTER TABLE " + key.table + " RENAME COLUMN "
		if _, err := db.Exec(business, alter+key.column+" TO old_key"); err != nil {
			t.Fatal(err)
		}
		check := laravelmodel.InspectFields(ctx, compiled, true)
		missing := false
		for _, field := range check.Fields {
			if field.Table == key.table && field.Column == key.column && field.Status == "missing" {
				missing = true
			}
		}
		if check.OK || !missing || mapping(t, check, "seller.company").Status != "found" {
			t.Fatalf("expected missing %s.%s with present text projection: %+v", key.table, key.column, check)
		}
		if _, err := db.Exec(business, alter+"old_key TO "+key.column); err != nil {
			t.Fatal(err)
		}
		if restored := laravelmodel.InspectFields(ctx, compiled, true); !restored.OK {
			t.Fatalf("restored relation: %+v", restored)
		}
	}
}

func TestFieldMapComputed(t *testing.T) {
	t.Parallel()
	def, opts := quoteDefinition()
	compiled, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	report := laravelmodel.InspectFields(t.Context(), compiled, true)
	transient := mapping(t, report, "subtotal")
	persisted := mapping(t, report, "total")
	selector := mapping(t, report, "item")
	if report.OK || transient.Column != "" || transient.Status != "virtual" ||
		persisted.Source != "stored" || persisted.Column != "total" ||
		persisted.Status != "unverifiable" || selector.Column != "item_id" ||
		selector.Relation != "belongs_to" || !strings.HasSuffix(selector.Target, ".quoteItem") {
		t.Fatalf("invalid stored or computed field metadata: %+v", report)
	}
}

func TestFieldMapRepeater(t *testing.T) {
	t.Parallel()
	ctx, compiled, _ := basketFixture(t)
	report := laravelmodel.InspectFields(ctx, compiled, true)
	line := mapping(t, report, "lines.quantity")
	if !report.OK || line.Table != "basket_lines" || line.GoField != "Quantity" || line.Relation != "has_many" ||
		line.Status != "found" || mapping(t, report, "total").Source != "stored" {
		t.Fatalf("invalid child bindings: %+v", report)
	}
	if _, err := db.Exec(ctx, "ALTER TABLE basket_lines DROP COLUMN position"); err != nil {
		t.Fatal(err)
	}
	if stale := laravelmodel.InspectFields(ctx, compiled, true); stale.OK {
		t.Fatal("missing ordering column went undetected")
	}
}
