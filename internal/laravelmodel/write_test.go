package laravelmodel_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

type counterValue int64

type inventoryCounter struct {
	ID       int64
	Quantity counterValue
	Limit    *counterValue
	Revision int64
}

func TestUpdateUsesDecodedFieldValues(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}}, laraveltest.Env(map[string]string{
		"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "inventory.sqlite"),
	}))
	ctx := client.Context()
	if err := schema.Create(ctx, "inventory_counters", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("quantity")
		table.BigInteger("limit").Nullable()
		table.BigInteger("revision")
	}); err != nil {
		t.Fatal(err)
	}
	counter := inventoryCounter{Quantity: 1, Revision: 1}
	if err := model.Create(ctx, &counter); err != nil {
		t.Fatal(err)
	}
	compiled, err := laravelmodel.Compile(resource.Definition[inventoryCounter]{
		Key: "counters", Title: "Counters", Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{
			{Key: "quantity", Kind: resource.Integer, Update: true},
			{Key: "limit", Kind: resource.Integer, Update: true, Read: true},
		},
	}, laravelmodel.Options[inventoryCounter]{
		Scope: func(_ context.Context, builder *model.Builder[inventoryCounter]) *model.Builder[inventoryCounter] {
			return builder
		},
		Authorize: func(context.Context, resource.Operation, *inventoryCounter) error { return nil },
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
}
