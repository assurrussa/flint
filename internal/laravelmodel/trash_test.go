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
	if err := list.Restore(ctx, "2", "2"); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("outside scoped restore = %v", err)
	}
	if err := list.Delete(ctx, "1", "2"); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("delete tried to remove already-trashed row = %v", err)
	}
}
