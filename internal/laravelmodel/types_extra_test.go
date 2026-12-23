//go:build !flintfast

package laravelmodel_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type shipmentMeta struct {
	Carrier string   `json:"carrier"`
	Tags    []string `json:"tags,omitempty"`
}

type nativeShipment struct {
	ID         int64
	Status     string
	ShipDate   date.Date
	DueDate    *date.Date
	Dispatched time.Time
	Delivered  *time.Time
	TaxRate    numeric.Decimal
	Discount   *numeric.Decimal
	Weight     float64
	Ratio      *float64
	Metadata   db.JSON[shipmentMeta]
	Extra      *db.JSON[map[string]any]
	Priority   int64
	Revision   int64
}

func TestNativeTypesCRUDFiltersAndLimits(t *testing.T) {
	t.Parallel()

	dsn := "sqlite:" + filepath.Join(t.TempDir(), "native.sqlite")
	client := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}}, laraveltest.Env(map[string]string{
		"DATABASE_URL": dsn,
	}))
	ctx := client.Context()

	if err := schema.Create(ctx, "native_shipments", func(table *schema.Blueprint) {
		table.ID()
		table.String("status")
		table.Date("ship_date")
		table.Date("due_date").Nullable()
		table.DateTime("dispatched")
		table.DateTime("delivered").Nullable()
		table.String("tax_rate")
		table.String("discount").Nullable()
		table.Float("weight")
		table.Float("ratio").Nullable()
		table.JSON("metadata")
		table.JSON("extra").Nullable()
		table.BigInteger("priority")
		table.BigInteger("revision")
	}); err != nil {
		t.Fatal(err)
	}

	statusChoices := []resource.Choice{
		{Value: "draft", Label: "Draft"},
		{Value: "sent", Label: "Sent"},
	}

	compiled, err := laravelmodel.Compile(resource.Definition[nativeShipment]{
		Key:         "shipments",
		Title:       "Shipments",
		Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{
			fields.Select("status", "Status", statusChoices,
				fields.Editable(), fields.Required(), fields.Filterable(), fields.Component("StatusPicker")),
			fields.Date("shipDate", "Ship date", fields.Column("ship_date"),
				fields.Editable(), fields.Required(), fields.Sortable(), fields.Filterable()),
			fields.Date("dueDate", "Due date", fields.Column("due_date"), fields.Editable()),
			fields.DateTime("dispatched", "Dispatched",
				fields.Editable(), fields.Required(), fields.Sortable(), fields.Filterable()),
			fields.DateTime("delivered", "Delivered", fields.Editable()),
			fields.Decimal("taxRate", "Tax rate", fields.Column("tax_rate"),
				fields.Editable(), fields.Required(), fields.Sortable(), fields.Filterable()),
			fields.Decimal("discount", "Discount", fields.Editable()),
			fields.Float("weight", "Weight",
				fields.Editable(), fields.Required(), fields.Sortable(), fields.Filterable()),
			fields.Float("ratio", "Ratio", fields.Editable()),
			fields.JSON("metadata", "Metadata",
				fields.Editable(), fields.MaxJSONBytes(256), fields.MaxJSONDepth(3)),
			fields.JSON("extra", "Extra",
				fields.Editable(), fields.MaxJSONBytes(256), fields.MaxJSONDepth(3)),
			fields.Integer("priority", "Priority", fields.Editable(), fields.Sortable()),
		},
	}, laravelmodel.Options[nativeShipment]{
		Scope: func(_ context.Context, q *model.Builder[nativeShipment]) *model.Builder[nativeShipment] {
			return q
		},
		Authorize: func(context.Context, resource.Operation, *nativeShipment) error { return nil },
		Filters: []crud.Option[nativeShipment]{
			crud.WithFilters(
				crud.IntRange[nativeShipment]("priorityRange", "Priority range", "priority"),
				crud.DateRange[nativeShipment]("shipRange", "Ship range", "ship_date"),
				crud.DateTimeRange[nativeShipment]("dispatchedRange", "Dispatched range", "dispatched"),
				crud.DecimalRange[nativeShipment]("taxRange", "Tax range", "tax_rate"),
				crud.NumberRange[nativeShipment]("weightRange", "Weight range", "weight"),
			),
		},
	})
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}

	def := compiled.Definition()
	var selectFilter *resource.Filter
	for i := range def.Filters {
		if def.Filters[i].Key == "status" {
			selectFilter = &def.Filters[i]
			break
		}
	}
	if selectFilter == nil || selectFilter.Kind != resource.Select || len(selectFilter.Choices) != 2 {
		t.Fatalf("expected select filter with 2 choices, got %+v", selectFilter)
	}

	// Create record 1 via JSON values (HTTP path).
	created1, err := compiled.Create(ctx, resource.Mutation{
		Values: map[string]json.RawMessage{
			"status":     json.RawMessage(`"draft"`),
			"shipDate":   json.RawMessage(`"2026-03-10"`),
			"dueDate":    json.RawMessage(`"2026-03-20"`),
			"dispatched": json.RawMessage(`"2026-03-10T14:30:00+02:00"`),
			"delivered":  json.RawMessage(`null`),
			"taxRate":    json.RawMessage(`"19.123456789012345678"`),
			"discount":   json.RawMessage(`null`),
			"weight":     json.RawMessage(`12.5`),
			"ratio":      json.RawMessage(`0.25`),
			"metadata":   json.RawMessage(`{"carrier":"DHL","tags":["fragile"]}`),
			"extra":      json.RawMessage(`{"region":"eu"}`),
			"priority":   json.RawMessage(`10`),
		},
	})
	if err != nil {
		t.Fatalf("Create record 1 failed: %v", err)
	}

	// Verify exact round-trip representation on Form (edit).
	read1, err := compiled.Form(ctx, created1.ID, resource.Update)
	if err != nil {
		t.Fatalf("Form record 1 failed: %v", err)
	}
	if got := read1.Values["shipDate"]; got != "2026-03-10" {
		t.Fatalf("shipDate = %#v, want 2026-03-10", got)
	}
	if got := read1.Values["dispatched"]; got != "2026-03-10T12:30:00Z" {
		t.Fatalf("dispatched = %#v, want 2026-03-10T12:30:00Z", got)
	}
	if got := read1.Values["taxRate"]; got != "19.123456789012345678" {
		t.Fatalf("taxRate precision lost: got %#v", got)
	}
	if got := read1.Values["weight"]; got != 12.5 {
		t.Fatalf("weight = %#v, want 12.5", got)
	}
	metaJSON, err := json.Marshal(read1.Values["metadata"])
	if err != nil || string(metaJSON) != `{"carrier":"DHL","tags":["fragile"]}` {
		t.Fatalf("metadata = %s (%v)", string(metaJSON), err)
	}

	// Create record 2 for range/exact filtering.
	if _, err := compiled.Create(ctx, resource.Mutation{
		Values: map[string]json.RawMessage{
			"status":     json.RawMessage(`"sent"`),
			"shipDate":   json.RawMessage(`"2026-04-15"`),
			"dispatched": json.RawMessage(`"2026-04-15T23:45:00Z"`),
			"taxRate":    json.RawMessage(`"07.50"`),
			"weight":     json.RawMessage(`42.75`),
			"metadata":   json.RawMessage(`{"carrier":"UPS"}`),
			"priority":   json.RawMessage(`50`),
		},
	}); err != nil {
		t.Fatalf("Create record 2 failed: %v", err)
	}

	// Select exact filter + invalid choice rejection.
	sentPage, err := compiled.List(ctx, resource.Query{Filters: map[string]string{"status": "sent"}})
	if err != nil || len(sentPage.Records) != 1 {
		t.Fatalf("status=sent page = %+v, err = %v", sentPage, err)
	}
	if _, err := compiled.List(ctx, resource.Query{Filters: map[string]string{"status": "unknown"}}); !errors.Is(
		err, resource.ErrInvalidQuery,
	) {
		t.Fatalf("unknown select choice err = %v, want ErrInvalidQuery", err)
	}

	// Range filters: int_range, date_range, datetime_range (end-of-day inclusive!), number_range.
	for _, tc := range []struct {
		name    string
		filters map[string]string
		want    int
	}{
		{"int_range_mid", map[string]string{"priorityRange": "5..20"}, 1},
		{"int_range_all", map[string]string{"priorityRange": "10..50"}, 2},
		{"date_range_march", map[string]string{"shipRange": "2026-03-01..2026-03-31"}, 1},
		{"datetime_range_end_day", map[string]string{"dispatchedRange": "2026-04-15..2026-04-15"}, 1},
		{"number_range", map[string]string{"weightRange": "40.0..50.0"}, 1},
		{"exact_date", map[string]string{"shipDate": "2026-03-10"}, 1},
		{"exact_decimal", map[string]string{"taxRate": "07.50"}, 1},
	} {
		page, err := compiled.List(ctx, resource.Query{Filters: tc.filters})
		if err != nil || len(page.Records) != tc.want {
			t.Errorf("%s: got %d rows (err=%v), want %d", tc.name, len(page.Records), err, tc.want)
		}
	}

	// Reject NaN/Inf on float and byte/depth limits on JSON.
	for _, tc := range []struct {
		name  string
		field string
		raw   string
	}{
		{"float_nan", "weight", `"NaN"`},
		{"float_inf", "weight", `"Inf"`},
		{"json_too_large", "metadata", `{"carrier":"` + strings.Repeat("x", 300) + `"}`},
		{"json_too_deep", "extra", `{"a":{"b":{"c":{"d":1}}}}`},
	} {
		patch := resource.Mutation{
			Revision: read1.Revision,
			Values:   map[string]json.RawMessage{tc.field: json.RawMessage(tc.raw)},
		}
		if _, err := compiled.Update(ctx, created1.ID, patch); err == nil {
			t.Errorf("%s: expected validation error, got nil", tc.name)
		}
	}

	// Reject sorting/filtering on JSON at compile time.
	if _, err := laravelmodel.Compile(resource.Definition[nativeShipment]{
		Key:   "bad-json",
		Title: "Bad JSON",
		Fields: []resource.Field{
			fields.JSON("metadata", "Metadata", fields.Sortable()),
		},
	}, laravelmodel.Options[nativeShipment]{
		Scope:     func(_ context.Context, q *model.Builder[nativeShipment]) *model.Builder[nativeShipment] { return q },
		Authorize: func(context.Context, resource.Operation, *nativeShipment) error { return nil },
	}); err == nil {
		t.Fatal("expected compile error for sortable JSON field")
	}

	// Nullable clear & update.
	updated, err := compiled.Update(ctx, created1.ID, resource.Mutation{
		Revision: read1.Revision,
		Values: map[string]json.RawMessage{
			"dueDate": json.RawMessage(`null`),
			"extra":   json.RawMessage(`null`),
			"ratio":   json.RawMessage(`null`),
		},
	})
	if err != nil {
		t.Fatalf("Update nullable fields failed: %v", err)
	}
	if updated.Values["dueDate"] != nil || updated.Values["extra"] != nil || updated.Values["ratio"] != nil {
		t.Fatalf("expected nil cleared values, got dueDate=%#v extra=%#v ratio=%#v",
			updated.Values["dueDate"], updated.Values["extra"], updated.Values["ratio"])
	}
}
