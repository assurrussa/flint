package laravelmodel_test

import (
	"context"
	"errors"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

func basketRename(
	t *testing.T, policy *basketPolicy, hook func(context.Context, resource.Operation, basket) error,
) laravelmodel.Compiled {
	t.Helper()
	def, opts := policy.definition()
	opts.Actions = []laravelmodel.RecordAction[basket]{
		laravelmodel.Action[basket]("rename", "Rename").
			Authorize(func(context.Context, basket) error { return nil }).
			Writes("name").AllowBulk().
			Handle(func(context.Context, basket) (map[string]any, error) {
				return map[string]any{"name": "First"}, nil
			}),
	}
	opts.AfterWrite = hook
	compiled, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	return compiled
}

func TestRecordActionSkipsUnrelatedRepeater(t *testing.T) {
	t.Parallel()
	ctx, _, policy := basketFixture(t)
	policy.deny = resource.List
	compiled := asCap[laravelmodel.ActionExecutable](t, basketRename(t, policy, nil))
	result, err := compiled.ExecuteAction(ctx, laravelmodel.ActionRequest{
		Key: "rename", Bulk: true, Confirmed: true,
		Records: []resource.RevisionedID{{ID: "1", Revision: "1"}, {ID: "2", Revision: "1"}},
	})
	if err != nil || result.Changed != 1 || len(result.Records) != 2 ||
		result.Records[0].Revision != "1" || result.Records[1].Revision != "2" {
		t.Fatalf("unchanged and changed parent: %+v, %v", result, err)
	}
	row, err := model.Query[basket]().Find(ctx, 2)
	if err != nil || row.Name != "First" || row.Total != 1 {
		t.Fatalf("renamed basket: %+v, %v", row, err)
	}
}

func TestRecordActionRechecksAfterEarlierHook(t *testing.T) {
	t.Parallel()
	ctx, _, policy := basketFixture(t)
	if _, err := db.Exec(ctx, "UPDATE baskets SET name = 'Original' WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
	renamed := basketRename(t, policy, func(tx context.Context, _ resource.Operation, row basket) error {
		if row.ID != 1 {
			t.Fatal("stale second row reached the write hook")
		}
		_, err := db.Exec(tx, "UPDATE baskets SET revision = 3 WHERE id = 2")
		return err
	})
	compiled := asCap[laravelmodel.ActionExecutable](t, renamed)
	result, err := compiled.ExecuteAction(ctx, laravelmodel.ActionRequest{
		Key: "rename", Bulk: true, Confirmed: true,
		Records: []resource.RevisionedID{{ID: "2", Revision: "1"}, {ID: "1", Revision: "1"}},
	})
	var conflict *resource.ConflictError
	if !errors.As(err, &conflict) || result.Changed != 0 || len(result.Records) != 0 {
		t.Fatalf("failed batch: %+v, %v", result, err)
	}
	for id, name := range map[int64]string{1: "Original", 2: "Second"} {
		row, err := model.Query[basket]().Find(ctx, id)
		if err != nil || row.Name != name || row.Revision != 1 {
			t.Fatalf("rollback: %+v, %v", row, err)
		}
	}
}
