package laravelmodel_test

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

var errInventoryAudit = errors.New("inventory audit unavailable")

const (
	inventoryNeedsNormalization inventoryLabel = "normalize on save"
	inventoryMoveOutsideScope   inventoryLabel = "move outside scope"
	inventoryNormalized         inventoryLabel = "normalized"
	inventoryHidden             inventoryLabel = "hidden"
)

type counterValue int64

type inventoryLabel string

type wireJSONInteger int64

func (n *wireJSONInteger) UnmarshalJSON(raw []byte) error {
	if string(raw) != `"0042"` {
		return errors.New("expected the quoted inventory quantity")
	}
	*n = 21
	return nil
}

type wireTextInteger int64

func (n *wireTextInteger) UnmarshalText(raw []byte) error {
	if string(raw) != "0007" {
		return errors.New("expected a four-digit inventory limit")
	}
	*n = 70
	return nil
}

func (label *inventoryLabel) UnmarshalJSON(raw []byte) error {
	var wire struct {
		Label string `json:"label"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return err
	}
	if wire.Label == "" {
		return errors.New("inventory label is required")
	}
	*label = inventoryLabel(wire.Label)

	return nil
}

type inventoryCounter struct {
	ID       int64
	Quantity counterValue
	Limit    *counterValue
	Label    inventoryLabel
	WireQty  wireJSONInteger
	WireCap  *wireTextInteger
	Revision int64
}

func TestUpdateUsesDecodedFieldValues(t *testing.T) {
	resourceDatabases(t, checkDecodedFieldValues)
}

func resourceDatabases(t *testing.T, check func(*testing.T, string, db.Driver)) {
	t.Helper()
	if testing.Short() {
		t.Skip("full suite")
	}
	for _, fixture := range []struct {
		name, env string
		driver    db.Driver
	}{
		{"sqlite", "", sqlite.Driver},
		{"postgres", "FLINT_TEST_RESOURCE_POSTGRES_URL", postgres.Driver},
		{"mysql", "FLINT_TEST_RESOURCE_MYSQL_URL", mysql.Driver},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			var dsn string
			if fixture.env == "" {
				dsn = "sqlite:" + filepath.Join(t.TempDir(), "inventory.sqlite")
			} else {
				dsn = os.Getenv(fixture.env)
				if dsn == "" {
					t.Skip("Set " + fixture.env + " to a disposable database.")
				}
			}
			check(t, dsn, fixture.driver)
		})
	}
}

func checkDecodedFieldValues(t *testing.T, dsn string, driver db.Driver) {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{driver}}, laraveltest.Env(map[string]string{
		"DATABASE_URL": dsn,
	}))
	ctx := client.Context()
	if err := schema.Create(ctx, "inventory_counters", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("quantity")
		table.BigInteger("limit").Nullable()
		table.String("label")
		table.BigInteger("wire_qty")
		table.BigInteger("wire_cap").Nullable()
		table.BigInteger("revision")
	}); err != nil {
		t.Fatal(err)
	}
	counter := inventoryCounter{Quantity: 1, Label: "new", Revision: 1}
	if err := model.Create(ctx, &counter); err != nil {
		t.Fatal(err)
	}
	compiled, err := laravelmodel.Compile(resource.Definition[inventoryCounter]{
		Key: "counters", Title: "Counters", Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{
			{Key: "quantity", Kind: resource.Integer, Create: true, Update: true, Read: true},
			{Key: "limit", Kind: resource.Integer, Update: true, Read: true},
			{Key: "label", Kind: resource.Text, Create: true, Update: true, Read: true},
			{Key: "wireQty", Column: "wire_qty", Kind: resource.Integer, Update: true, Read: true},
			{Key: "wireCap", Column: "wire_cap", Kind: resource.Integer, Update: true, Read: true},
		},
	}, laravelmodel.Options[inventoryCounter]{
		Scope: func(_ context.Context, builder *model.Builder[inventoryCounter]) *model.Builder[inventoryCounter] {
			return builder.WhereNe("label", inventoryHidden)
		},
		Authorize:  func(context.Context, resource.Operation, *inventoryCounter) error { return nil },
		AfterWrite: afterInventoryWrite,
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := compiled.UpdateWithOutcome(ctx, "1", resource.Mutation{
		Revision: "1", Values: map[string]json.RawMessage{"quantity": json.RawMessage(`"01"`)},
	})
	if err != nil || result.Changed || result.Record.Revision != "1" {
		t.Fatalf("equal decoded quantity yielded %+v, %v", result, err)
	}
	result, err = compiled.UpdateWithOutcome(ctx, "1", resource.Mutation{
		Revision: "1", Values: map[string]json.RawMessage{"limit": json.RawMessage(`0`)},
	})
	if err != nil || !result.Changed || result.Record.Revision != "2" || result.Record.Values["limit"] != "0" {
		t.Fatalf("saving zero in place of null yielded %+v, %v", result, err)
	}
	checkTypedUpdates(t, ctx, compiled)
	checkTypedUpdateRollback(t, ctx, compiled)
	checkCustomScalar(t, ctx, compiled)
	checkAfterWriteProjection(t, ctx, compiled)
	checkCreateProjection(t, ctx, compiled)
	checkQuotedIntegerDecoding(t, ctx, compiled)
}

func checkQuotedIntegerDecoding(t *testing.T, ctx context.Context, compiled laravelmodel.Compiled) {
	t.Helper()
	before, err := compiled.Form(ctx, "1", resource.Update)
	if err != nil {
		t.Fatal(err)
	}
	for _, values := range []map[string]json.RawMessage{
		{"wireQty": json.RawMessage(`"42"`)},
		{"wireCap": json.RawMessage(`"7"`)},
	} {
		if _, err := compiled.UpdateWithOutcome(ctx, "1", resource.Mutation{Revision: before.Revision, Values: values}); err == nil {
			t.Errorf("custom integer decoder accepted %v", values)
		}
	}
	result, err := compiled.UpdateWithOutcome(ctx, "1", resource.Mutation{
		Revision: before.Revision, Values: map[string]json.RawMessage{
			"wireQty": json.RawMessage(`"0042"`), "wireCap": json.RawMessage(`"0007"`),
		},
	})
	if err != nil || !result.Changed || result.Record.Values["wireQty"] != "21" || result.Record.Values["wireCap"] != "70" {
		t.Fatalf("quoted custom integer update: %+v, %v", result, err)
	}
	result, err = compiled.UpdateWithOutcome(ctx, "1", resource.Mutation{
		Revision: result.Record.Revision, Values: map[string]json.RawMessage{"wireCap": json.RawMessage(`null`)},
	})
	if err != nil || !result.Changed || result.Record.Values["wireCap"] != nil {
		t.Fatalf("nullable custom integer update: %+v, %v", result, err)
	}
}

func afterInventoryWrite(ctx context.Context, _ resource.Operation, row inventoryCounter) error {
	if row.Quantity == 13 {
		return errInventoryAudit
	}
	switch row.Label {
	case inventoryNeedsNormalization:
		return model.Update(ctx, &row, db.Values{"label": inventoryNormalized, "revision": row.Revision + 1})
	case inventoryMoveOutsideScope:
		return model.Update(ctx, &row, db.Values{"label": inventoryHidden})
	default:
		return nil
	}
}

func checkTypedUpdates(t *testing.T, ctx context.Context, compiled laravelmodel.Compiled) {
	t.Helper()
	const id = "1"
	result, err := compiled.UpdateRecord(ctx, id, resource.UpdateCommand{
		Revision: "2", Values: map[string]any{"limit": int8(0)},
	})
	if err != nil || result.Changed || result.Record.Revision != "2" {
		t.Fatalf("equal typed zero yielded %+v, %v", result, err)
	}
	_, err = compiled.UpdateRecord(ctx, id, resource.UpdateCommand{Revision: "2", Values: map[string]any{"quantity": "12"}})
	if validation, ok := errors.AsType[*resource.ValidationError](err); !ok || validation.Fields["quantity"] == "" {
		t.Fatalf("Go string for integer should fail validation: %v", err)
	}
	result, err = compiled.UpdateRecord(ctx, id, resource.UpdateCommand{
		Revision: "2", Values: map[string]any{"limit": nil, "quantity": counterValue(math.MaxInt64)},
	})
	if err != nil || !result.Changed || result.Record.Revision != "3" ||
		result.Record.Values["limit"] != nil || result.Record.Values["quantity"] != "9223372036854775807" {
		t.Fatalf("explicit null and exact int64 yielded %+v, %v", result, err)
	}
	_, err = compiled.UpdateRecord(ctx, id, resource.UpdateCommand{
		Revision: "2", Values: map[string]any{"limit": nil},
	})
	if conflict, ok := errors.AsType[*resource.ConflictError](err); !ok || conflict.Current.Revision != "3" {
		t.Fatalf("stale revision should fail even when values match: %v", err)
	}
}

func checkTypedUpdateRollback(t *testing.T, ctx context.Context, compiled laravelmodel.Compiled) {
	t.Helper()
	const id = "1"
	result, err := compiled.UpdateRecord(ctx, id, resource.UpdateCommand{
		Revision: "3", Values: map[string]any{"quantity": 13},
	})
	if !errors.Is(err, errInventoryAudit) || result.Changed {
		t.Fatalf("failed audit reported %+v, %v", result, err)
	}
	record, err := compiled.Form(ctx, id, resource.Update)
	if err != nil || record.Revision != "3" || record.Values["quantity"] != "9223372036854775807" {
		t.Fatalf("failed audit changed stored record %+v, %v", record, err)
	}
}

func checkCustomScalar(t *testing.T, ctx context.Context, compiled laravelmodel.Compiled) {
	t.Helper()
	const id, key = "1", "label"
	_, err := compiled.UpdateWithOutcome(ctx, id, resource.Mutation{
		Revision: "3", Values: map[string]json.RawMessage{key: json.RawMessage(`"ordinary string"`)},
	})
	if validation, ok := errors.AsType[*resource.ValidationError](err); !ok || validation.Fields[key] == "" {
		t.Fatalf("custom JSON codec should reject a bare string: %v", err)
	}
	_, err = compiled.UpdateRecord(ctx, id, resource.UpdateCommand{
		Revision: "3", Values: map[string]any{key: "ordinary string"},
	})
	if validation, ok := errors.AsType[*resource.ValidationError](err); !ok || validation.Fields[key] == "" {
		t.Fatalf("Go value for custom-coded field should require its model type: %v", err)
	}
	result, err := compiled.UpdateWithOutcome(ctx, id, resource.Mutation{
		Revision: "3", Values: map[string]json.RawMessage{key: json.RawMessage(`{"label":"from wire"}`)},
	})
	if err != nil || !result.Changed || result.Record.Values[key] != inventoryLabel("from wire") {
		t.Fatalf("custom JSON codec yielded %+v, %v", result, err)
	}
	result, err = compiled.UpdateRecord(ctx, id, resource.UpdateCommand{
		Revision: "4", Values: map[string]any{key: inventoryLabel("already decoded")},
	})
	if err != nil || !result.Changed || result.Record.Values[key] != inventoryLabel("already decoded") {
		t.Fatalf("predecoded model scalar yielded %+v, %v", result, err)
	}
}

func checkAfterWriteProjection(t *testing.T, ctx context.Context, compiled laravelmodel.Compiled) {
	t.Helper()
	const id = "1"
	result, err := compiled.UpdateRecord(ctx, id, resource.UpdateCommand{
		Revision: "5", Values: map[string]any{"label": inventoryNeedsNormalization},
	})
	if err != nil || !result.Changed || result.Record.Revision != "7" || result.Record.Values["label"] != inventoryNormalized {
		t.Fatalf("update returned the state before the hook: %+v, %v", result, err)
	}

	result, err = compiled.UpdateRecord(ctx, id, resource.UpdateCommand{
		Revision: result.Record.Revision, Values: map[string]any{"label": inventoryMoveOutsideScope},
	})
	if !errors.Is(err, resource.ErrNotFound) || result.Changed {
		t.Fatalf("record moved out of scope by the hook: %+v, %v", result, err)
	}
	record, err := compiled.Form(ctx, id, resource.Update)
	if err != nil || record.Revision != "7" || record.Values["label"] != inventoryNormalized {
		t.Fatalf("update that lost scope did not roll back: %+v, %v", record, err)
	}
}

func checkCreateProjection(t *testing.T, ctx context.Context, compiled laravelmodel.Compiled) {
	t.Helper()
	mutation := func(label inventoryLabel) resource.Mutation {
		wire, err := json.Marshal(map[string]string{"label": string(label)})
		if err != nil {
			t.Fatal(err)
		}
		return resource.Mutation{Values: map[string]json.RawMessage{
			"quantity": json.RawMessage("1"), "label": wire,
		}}
	}
	normalized, err := compiled.Create(ctx, mutation(inventoryNeedsNormalization))
	if err != nil || normalized.Revision != "2" || normalized.Values["label"] != inventoryNormalized {
		t.Errorf("create returned the state before its hook: %+v, %v", normalized, err)
	}
	outside, err := compiled.Create(ctx, mutation(inventoryMoveOutsideScope))
	if err != nil || outside.ID == "" || outside.Values != nil || outside.Revision != "" {
		t.Fatalf("create that loses visibility should return only an ID: %+v, %v", outside, err)
	}
	row, err := model.Query[inventoryCounter]().Find(ctx, outside.ID)
	if err != nil || row.Label != inventoryHidden {
		t.Fatalf("create that lost visibility did not commit: %+v, %v", row, err)
	}
}
