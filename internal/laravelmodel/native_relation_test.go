package laravelmodel_test

import (
	"context"
	"encoding/json"
	"errors"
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
	"github.com/assurrussa/flint/resource/fields"
)

type nativeRelationProduct struct {
	ID               int64
	AssignedCategory *string
	Category         *nativeRelationCategory `model:"belongs_to,foreign_key=assigned_category,owner_key=code,scope=PublishedOnly"`
}

func (nativeRelationProduct) TableName() string { return "pilot_products" }

type nativeRelationCategory struct {
	ID        int64
	Code      string
	Published bool
}

func (nativeRelationCategory) TableName() string { return "pilot_categories" }

func (nativeRelationCategory) PublishedOnly(q *model.Builder[nativeRelationCategory]) *model.Builder[nativeRelationCategory] {
	return q.WhereEq("published", true)
}

func TestNativeBelongsToUsesStringOwnerKey(t *testing.T) {
	assertNativeBelongsToUsesStringOwnerKey(t, "sqlite:"+filepath.Join(t.TempDir(), "relations.sqlite"))
}

func TestNativeBelongsToStringOwnerKeyDatabases(t *testing.T) {
	for _, engine := range []string{"POSTGRES", "MYSQL"} {
		t.Run(engine, func(t *testing.T) {
			dsn := os.Getenv("FLINT_TEST_NATIVE_RELATION_" + engine + "_URL")
			if dsn == "" {
				t.Skip("set a dedicated disposable database URL")
			}
			assertNativeBelongsToUsesStringOwnerKey(t, dsn)
		})
	}
}

func assertNativeBelongsToUsesStringOwnerKey(t *testing.T, dsn string) {
	t.Helper()
	c := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver, postgres.Driver, mysql.Driver}},
		laraveltest.Env(map[string]string{"DATABASE_URL": dsn}))
	ctx := c.Context()
	if err := schema.Create(ctx, "pilot_categories", func(b *schema.Blueprint) {
		b.ID()
		b.String("code").Unique()
		b.Boolean("published")
	}); err != nil {
		t.Fatal(err)
	}
	if err := schema.Create(ctx, "pilot_products", func(b *schema.Blueprint) {
		b.ID()
		b.String("assigned_category").Nullable()
	}); err != nil {
		t.Fatal(err)
	}

	allowed := nativeRelationCategory{Code: "sale", Published: true}
	hidden := nativeRelationCategory{Code: "internal"}
	newCategory := nativeRelationCategory{Code: "new", Published: true}
	emptyKey := nativeRelationCategory{Code: "", Published: true}
	for _, row := range []*nativeRelationCategory{&allowed, &hidden, &newCategory, &emptyKey} {
		if err := model.Create(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	var first, second nativeRelationProduct
	model.Associate(&first, "category", &allowed)
	model.Associate(&second, "category", &hidden)
	if first.AssignedCategory == nil || *first.AssignedCategory != "sale" {
		t.Fatalf("wrong foreign field: %+v", first)
	}
	for _, row := range []*nativeRelationProduct{&first, &second} {
		if err := model.Create(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := model.Query[nativeRelationProduct]().With("category").OrderBy("id").Get(ctx)
	if err != nil || len(rows) != 2 || rows[0].Category == nil || rows[0].Category.Code != "sale" || rows[1].Category != nil {
		t.Fatalf("native load didn't preserve scope/keys: %+v, %v", rows, err)
	}
	if ok, err := model.Related[nativeRelationCategory](&second, "category").Exists(ctx); err != nil || ok {
		t.Fatalf("native relation exposed scoped-out category: %v, %v", ok, err)
	}
	candidates := []nativeRelationProduct{first, second}
	if err := model.LoadMany(ctx, candidates, "category"); err != nil ||
		candidates[0].Category == nil || candidates[1].Category != nil {
		t.Fatalf("native batched check didn't preserve scope: %+v, %v", candidates, err)
	}
	assertNativeStringSelector(t, ctx)
}

func assertNativeStringSelector(t *testing.T, ctx context.Context) {
	t.Helper()
	compiled, err := laravelmodel.Compile(resource.Definition[nativeRelationProduct]{
		Key: "products", Title: "Products", Concurrency: resource.Concurrency{LastWriteWins: true},
	}, laravelmodel.Options[nativeRelationProduct]{
		Scope: func(_ context.Context, q *model.Builder[nativeRelationProduct]) *model.Builder[nativeRelationProduct] {
			return q
		},
		Authorize: func(context.Context, resource.Operation, *nativeRelationProduct) error { return nil },
		Relations: []laravelmodel.Relation[nativeRelationProduct]{
			laravelmodel.BelongsTo[nativeRelationProduct]("category", "Category", "category",
				func(_ context.Context, q *model.Builder[nativeRelationCategory]) *model.Builder[nativeRelationCategory] {
					return q.WhereRaw("1 = 1")
				}, func(c nativeRelationCategory) string { return c.Code },
				fields.Editable(), fields.Required(), fields.SearchChoicesBy("code")),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	form, err := compiled.Form(ctx, "1", resource.Update)
	if err != nil || form.Values["category"] != "sale" || len(form.Choices["category"]) != 3 {
		t.Fatalf("selector did not preserve string owner key: %+v, %v", form, err)
	}
	found, err := compiled.SearchChoices(ctx, "1", resource.Update, "category", "internal")
	if err != nil || len(found) != 0 {
		t.Fatalf("search exposed unavailable association: %v, %v", found, err)
	}
	for _, key := range []string{"internal", "NEW"} {
		_, err = compiled.UpdateRecord(ctx, "1", resource.UpdateCommand{Values: map[string]any{"category": key}})
		var invalid *resource.ValidationError
		if !errors.As(err, &invalid) {
			t.Fatalf("accepted hidden or non-canonical owner key %q: %v", key, err)
		}
	}
	if _, err := compiled.Create(ctx, resource.Mutation{
		Values: map[string]json.RawMessage{"category": json.RawMessage(`""`)},
	}); err != nil {
		t.Fatalf("required relation rejected an existing empty owner key: %v", err)
	}
	for _, mutation := range []resource.Mutation{
		{},
		{Values: map[string]json.RawMessage{"category": json.RawMessage(`null`)}},
	} {
		_, err := compiled.Create(ctx, mutation)
		var invalid *resource.ValidationError
		if !errors.As(err, &invalid) {
			t.Fatalf("required relation accepted omitted or null key: %v", err)
		}
	}

	if _, err := compiled.UpdateRecord(ctx, "1", resource.UpdateCommand{Values: map[string]any{"category": "new"}}); err != nil {
		t.Fatal(err)
	}
	row, err := model.Find[nativeRelationProduct](ctx, 1)
	if err != nil || row.AssignedCategory == nil || *row.AssignedCategory != "new" {
		t.Fatalf("resource did not persist the model's key: %+v, %v", row, err)
	}
}
