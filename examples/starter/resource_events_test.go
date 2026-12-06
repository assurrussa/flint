package main_test

import (
	"context"
	"net/http"
	"slices"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/examples/starter/models"
)

func TestCategoryResourceNativeEvents(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres", "mysql"} {
		t.Run(dialect, func(t *testing.T) { checkResourceEvents(t, dialect) })
	}
}

func checkResourceEvents(t *testing.T, dialect string) {
	t.Helper()
	var seen []string
	options := databaseOptions(t, dialect)
	register := options.Register
	options.Register = func(r *laravel.Registrar) error {
		if register != nil {
			if err := register(r); err != nil {
				return err
			}
		}
		r.Listeners(
			laravel.Listen(func(_ context.Context, e model.Created[models.Category]) error {
				seen = append(seen, "created:"+e.Model.Name)
				return nil
			}),
			laravel.Listen(func(ctx context.Context, e model.Updated[models.Category]) error {
				persisted, err := model.Query[models.Category]().Find(ctx, e.Model.ID)
				if err != nil {
					return err
				}
				change, ok := e.Changed("display_name")
				if !ok || change.New != persisted.Name || e.Model.SearchName != persisted.SearchName {
					t.Errorf("wrong committed state or model change: %+v / %+v", e, persisted)
				}
				seen = append(seen, "updated:"+persisted.Name)
				return nil
			}),
			laravel.Listen(func(_ context.Context, e model.Deleted[models.Category]) error {
				seen = append(seen, "deleted:"+e.Model.Name)
				return nil
			}),
		)
		return nil
	}
	client := laraveltest.New(t, options)
	client.Command("migrate --force").AssertSuccessful()
	f := newFixture(t, client)
	// Discard the native events for model-created fixture rows.
	seen = nil
	f.client.PostJSON(categoriesURL, changes("", map[string]any{"name": "Resource event example"})).AssertSuccessful()
	row := f.find(t, "Resource event example")
	path := categoryURL(row.ID)
	t.Cleanup(func() {
		ctx := context.WithoutCancel(client.Context())
		if _, err := model.Query[models.CategoryChange]().WhereEq("category_id", row.ID).Delete(ctx); err != nil {
			t.Error(err)
		}
	})
	f.client.PatchJSON(path, changes(revision(row), map[string]any{"name": row.Name})).AssertOK()
	f.client.PatchJSON(path, changes(revision(row), map[string]any{"name": "Rollback example"})).
		AssertStatus(http.StatusInternalServerError)
	checkResourceEventList(t, seen, "created:Resource event example")
	f.client.PatchJSON(path, changes(revision(row), map[string]any{"name": "Updated category"})).AssertOK()
	updated := f.find(t, "Updated category")
	f.client.PatchJSON(path, changes(revision(row), map[string]any{"name": "Stale category"})).AssertStatus(http.StatusConflict)
	f.client.DeleteJSON(path, changes(revision(updated), nil)).AssertSuccessful()
	checkResourceEventList(t, seen, "created:Resource event example", "updated:Updated category", "deleted:Updated category")
}

func checkResourceEventList(t *testing.T, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("native events = %v; want %v", got, want)
	}
}
