//go:build !flintfast

package laravelmodel_test

import (
	"context"
	"errors"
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
	"github.com/assurrussa/flint/resource/fields"
)

func TestBulkUpdatePreflightsScopePolicyAndRevisionBeforeWrites(t *testing.T) {
	t.Parallel()
	client := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}}, laraveltest.Env(map[string]string{
		"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "bulk-update.sqlite"),
	}))
	ctx := client.Context()
	if err := schema.Create(ctx, "trash_fixtures", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("team_id")
		table.String("name")
		table.BigInteger("revision")
		table.SoftDeletes()
	}); err != nil {
		t.Fatal(err)
	}
	for _, row := range []trashFixture{
		{TeamID: 1, Name: "ordinary", Revision: 1},
		{TeamID: 1, Name: "protected", Revision: 1},
		{TeamID: 2, Name: "outside", Revision: 1},
	} {
		if err := model.Create(ctx, &row); err != nil {
			t.Fatal(err)
		}
	}
	writes := 0
	store, err := laravelmodel.Compile(resource.Definition[trashFixture]{
		Key: "items", Title: "Items", Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{fields.Text("name", "Name", fields.Editable())},
		BulkUpdates: []resource.BulkUpdate{{
			Key: "rename", Label: "Rename", Values: map[string]any{"name": "changed"},
		}},
	}, laravelmodel.Options[trashFixture]{
		Scope: func(_ context.Context, q *model.Builder[trashFixture]) *model.Builder[trashFixture] {
			return q.WhereEq("team_id", 1)
		},
		Authorize: func(_ context.Context, op resource.Operation, row *trashFixture) error {
			if op == resource.Update && row != nil && row.Name == "protected" {
				return resource.ErrForbidden
			}
			return nil
		},
		AfterWrite: func(context.Context, resource.Operation, trashFixture) error {
			writes++
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	actions := asCap[laravelmodel.ActionExecutable](t, store)
	first := resource.RevisionedID{ID: "1", Revision: "1"}
	for _, attempt := range []struct {
		id   string
		want error
	}{{"2", resource.ErrForbidden}, {"3", resource.ErrNotFound}} {
		err := actions.UpdateMany(ctx, "rename", []resource.RevisionedID{first, {ID: attempt.id, Revision: "1"}})
		if !errors.Is(err, attempt.want) || writes != 0 {
			t.Fatalf("rejected batch ran writer: %v, writes=%d", err, writes)
		}
	}
	if err := actions.UpdateMany(ctx, "rename", []resource.RevisionedID{first}); err != nil {
		t.Fatal(err)
	}
	row, err := model.Query[trashFixture]().Find(ctx, 1)
	if err != nil || row.Name != "changed" || row.Revision != 2 || writes != 1 {
		t.Fatalf("wrong model lifecycle: %+v, writes=%d, %v", row, writes, err)
	}
}
