package laravelmodel_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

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

type trashFixture struct {
	ID        int64
	TeamID    int64
	Name      string
	Revision  int64
	DeletedAt *time.Time
}

func (trashFixture) TableName() string { return "trash_fixtures" }

func TestTrashIsScopedAndRestoreRequiresItsOwnGrant(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	t.Parallel()
	client := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}}, laraveltest.Env(map[string]string{
		"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "trash.sqlite"),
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

	now := time.Now().UTC()
	first := trashFixture{TeamID: 1, Name: "mine", Revision: 2, DeletedAt: &now}
	other := trashFixture{TeamID: 2, Name: "theirs", Revision: 2, DeletedAt: &now}
	for _, row := range []*trashFixture{&first, &other} {
		if err := model.Create(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	definition := resource.Definition[trashFixture]{
		Key: "items", Title: "Items", SoftDelete: true,
		Fields: []resource.Field{fields.Text("name", "Name")}, Concurrency: resource.Concurrency{RevisionColumn: "revision"},
	}
	options := laravelmodel.Options[trashFixture]{
		Scope: func(_ context.Context, b *model.Builder[trashFixture]) *model.Builder[trashFixture] {
			return b.WhereEq("team_id", 1)
		},
		Authorize: func(_ context.Context, operation resource.Operation, _ *trashFixture) error {
			if operation == resource.Restore {
				return resource.ErrForbidden
			}
			return nil
		},
	}
	list, err := laravelmodel.Compile(definition, options)
	if err != nil {
		t.Fatal(err)
	}
	page, err := list.List(ctx, resource.Query{Filters: map[string]string{"deleted": "true"}})
	if err != nil || len(page.Records) != 1 || page.Records[0].ID != "1" || page.Records[0].CanRestore ||
		page.Records[0].CanUpdate || page.Records[0].CanDelete {
		t.Fatalf("unexpected trash projection: %+v, %v", page, err)
	}
	if err := list.Restore(ctx, "1", "2"); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("restore with update rights only = %v", err)
	}
	if _, err := list.ReadRecord(ctx, "1"); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("read a trashed row: %v", err)
	}
	if err := list.Restore(ctx, "2", "2"); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("outside scoped restore = %v", err)
	}
	if err := list.Delete(ctx, "1", "2"); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("delete tried to remove already-trashed row = %v", err)
	}
}

func TestBulkRestoreUsesScopedVersionedTransitionsAtomically(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	t.Parallel()
	client := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}}, laraveltest.Env(map[string]string{
		"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "bulk-trash.sqlite"),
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
	now := time.Now().UTC()
	for _, row := range []trashFixture{
		{TeamID: 1, Name: "first", Revision: 2, DeletedAt: &now},
		{TeamID: 1, Name: "second", Revision: 2, DeletedAt: &now},
		{TeamID: 2, Name: "other tenant", Revision: 2, DeletedAt: &now},
		{TeamID: 1, Name: "restricted", Revision: 2, DeletedAt: &now},
	} {
		if err := model.Create(ctx, &row); err != nil {
			t.Fatal(err)
		}
	}
	var observed, committed []int64
	var changeNextRow bool
	store, err := laravelmodel.Compile(resource.Definition[trashFixture]{
		Key: "items", Title: "Items", SoftDelete: true, BulkRestore: true,
		Fields: []resource.Field{fields.Text("name", "Name")}, Concurrency: resource.Concurrency{RevisionColumn: "revision"},
	}, laravelmodel.Options[trashFixture]{
		Scope: func(_ context.Context, b *model.Builder[trashFixture]) *model.Builder[trashFixture] {
			return b.WhereEq("team_id", 1)
		},
		Authorize: func(_ context.Context, op resource.Operation, row *trashFixture) error {
			if op == resource.Restore && row.Name == "restricted" {
				return resource.ErrForbidden
			}
			return nil
		},
		AfterWrite: func(ctx context.Context, operation resource.Operation, row trashFixture) error {
			if operation != resource.Restore || row.Revision != 3 || row.DeletedAt != nil || !db.InTransaction(ctx) {
				t.Fatalf("unexpected restore lifecycle: %v, %+v", operation, row)
			}
			observed = append(observed, row.ID)
			if changeNextRow && row.ID == 1 {
				_, err := model.Query[trashFixture]().WhereEq("id", 2).Update(ctx, db.Values{"revision": 3})
				if err != nil {
					return err
				}
			}
			return db.AfterCommit(ctx, func(context.Context) error { committed = append(committed, row.ID); return nil })
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	first := resource.RevisionedID{ID: "1", Revision: "2"}
	checkBulkRestoreRejections(t, ctx, store, first, &observed, &committed)
	batch := []resource.RevisionedID{{ID: "2", Revision: "2"}, first}
	changeNextRow = true
	var conflict *resource.ConflictError
	if err := store.RestoreMany(ctx, batch); !errors.As(err, &conflict) {
		t.Fatalf("expected conflict after hook changed the next revision, got %v", err)
	}
	if len(observed) != 1 || observed[0] != 1 || len(committed) != 0 {
		t.Fatalf("unexpected lifecycle after rollback: %v, %v", observed, committed)
	}
	assertBulkTrashRow(t, ctx, 1, 2, true)
	assertBulkTrashRow(t, ctx, 2, 2, true)
	changeNextRow = false
	if err := store.RestoreMany(ctx, batch); err != nil {
		t.Fatal(err)
	}
	if len(committed) != 2 || committed[0] != 1 || committed[1] != 2 {
		t.Fatalf("committed lifecycle = %v", committed)
	}
	assertBulkTrashRow(t, ctx, 1, 3, false)
	assertBulkTrashRow(t, ctx, 2, 3, false)
	assertBulkTrashRow(t, ctx, 3, 2, true)
	assertBulkTrashRow(t, ctx, 4, 2, true)
}

func checkBulkRestoreRejections(
	t *testing.T, ctx context.Context, store laravelmodel.Compiled, first resource.RevisionedID, observed, committed *[]int64,
) {
	t.Helper()
	for _, check := range []struct {
		item resource.RevisionedID
		want error
	}{
		{first, resource.ErrInvalidQuery},
		{resource.RevisionedID{ID: "01", Revision: "2"}, resource.ErrInvalidQuery},
		{resource.RevisionedID{ID: "3", Revision: "2"}, resource.ErrNotFound},
		{resource.RevisionedID{ID: "4", Revision: "2"}, resource.ErrForbidden},
		{resource.RevisionedID{ID: "2", Revision: "1"}, nil}, // stale second row
	} {
		err := store.RestoreMany(ctx, []resource.RevisionedID{first, check.item})
		var conflict *resource.ConflictError
		if check.want == nil && !errors.As(err, &conflict) || check.want != nil && !errors.Is(err, check.want) {
			t.Fatalf("restore with %v = %v, want %v", check.item, err, check.want)
		}
		assertBulkTrashRow(t, ctx, 1, 2, true)
		if len(*observed) != 0 || len(*committed) != 0 {
			t.Fatalf("rejected batch ran lifecycle callbacks: %v, %v", *observed, *committed)
		}
	}
}

func assertBulkTrashRow(t *testing.T, ctx context.Context, id int, revision int64, trashed bool) {
	t.Helper()
	row, err := model.Query[trashFixture]().Find(ctx, id)
	if err != nil || (row.DeletedAt != nil) != trashed || row.Revision != revision {
		t.Fatalf("unexpected state for record %d: %+v, %v", id, row, err)
	}
}
