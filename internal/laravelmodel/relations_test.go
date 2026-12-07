package laravelmodel_test

import (
	"context"
	"errors"
	"fmt"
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

type relatedProduct struct {
	ID         int64
	CategoryID *int64
	Category   *relatedCategory `model:"belongs_to"`
}

type relatedCategory struct {
	ID        int64
	Name      string
	Available bool
}

type modelScopedProduct struct {
	ID         int64
	CategoryID *int64
	Category   *relatedCategory `model:"belongs_to,scope=Selectable"`
}

func (modelScopedProduct) TableName() string { return "related_products" }

func (relatedCategory) Selectable(q *model.Builder[relatedCategory]) *model.Builder[relatedCategory] {
	return q.WhereEq("available", true)
}

func TestEditableBelongsToUsesNativeScopeBeforeCountingChoices(t *testing.T) {
	conn := relationDB(t)
	ctx := conn.Context(t.Context())
	for n := range 55 {
		category := relatedCategory{Name: fmt.Sprintf("Archived %d", n)}
		if err := model.Create(ctx, &category); err != nil {
			t.Fatal(err)
		}
	}
	shown := relatedCategory{Name: "Published", Available: true}
	if err := model.Create(ctx, &shown); err != nil {
		t.Fatal(err)
	}
	product := relatedProduct{CategoryID: &shown.ID}
	if err := model.Create(ctx, &product); err != nil {
		t.Fatal(err)
	}
	compiled, err := laravelmodel.Compile(resource.Definition[modelScopedProduct]{
		Key: "products", Title: "Products", Concurrency: resource.Concurrency{LastWriteWins: true},
	}, laravelmodel.Options[modelScopedProduct]{
		Scope: func(_ context.Context, q *model.Builder[modelScopedProduct]) *model.Builder[modelScopedProduct] {
			return q
		},
		Authorize: func(context.Context, resource.Operation, *modelScopedProduct) error { return nil },
		Relations: []laravelmodel.Relation[modelScopedProduct]{
			laravelmodel.BelongsTo[modelScopedProduct]("category", "Category", "category",
				func(_ context.Context, q *model.Builder[relatedCategory]) *model.Builder[relatedCategory] {
					return q.WhereRaw("1 = 1")
				}, func(c relatedCategory) string { return c.Name }, fields.Editable()),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	form, err := compiled.Form(ctx, "1", resource.Update)
	choices := form.Choices["category"]
	if err != nil || len(choices) != 1 || choices[0].Label != "Published" {
		t.Fatalf("scoped edit choices = %+v, %v", form, err)
	}
	_, err = compiled.UpdateRecord(ctx, "1", resource.UpdateCommand{Values: map[string]any{"category": int64(1)}})
	var invalid *resource.ValidationError
	if !errors.As(err, &invalid) {
		t.Fatalf("accepted hidden category: %v", err)
	}
}

func TestReadOnlyBelongsToUsesNativeModelScope(t *testing.T) {
	conn := relationDB(t)
	ctx := conn.Context(t.Context())
	for _, c := range []relatedCategory{{Name: "Published", Available: true}, {Name: "Archived", Available: false}} {
		if err := model.Create(ctx, &c); err != nil {
			t.Fatal(err)
		}
		id := c.ID
		if err := model.Create(ctx, &relatedProduct{CategoryID: &id}); err != nil {
			t.Fatal(err)
		}
	}
	def := resource.Definition[modelScopedProduct]{Key: "products", Title: "Products"}
	compiled, err := laravelmodel.Compile(def, laravelmodel.Options[modelScopedProduct]{
		Scope: func(_ context.Context, q *model.Builder[modelScopedProduct]) *model.Builder[modelScopedProduct] {
			return q
		},
		Authorize: func(context.Context, resource.Operation, *modelScopedProduct) error { return nil },
		Relations: []laravelmodel.Relation[modelScopedProduct]{
			laravelmodel.BelongsTo[modelScopedProduct]("category", "Category", "category",
				nil, func(c relatedCategory) string { return c.Name }),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	page, err := compiled.List(ctx, resource.Query{})
	if err != nil || len(page.Records) != 2 || page.Records[0].Values["category"] != "Published" ||
		page.Records[1].Values["category"] != nil {
		t.Fatalf("native scope records = %+v, %v", page, err)
	}
}

func TestBelongsToUsesParentConnectionAndBoundsChoices(t *testing.T) {
	primary, tenant := relationDB(t), relationDB(t)
	ctx := primary.Context(t.Context())
	insert := func(conn *db.DB, name string) relatedCategory {
		t.Helper()
		category := relatedCategory{Name: name, Available: true}
		if err := model.Create(conn.Context(ctx), &category); err != nil {
			t.Fatal(err)
		}
		return category
	}
	insert(primary, "Wrong database")
	for i := 1; i <= 50; i++ {
		insert(tenant, fmt.Sprintf("Category %d", i))
	}
	last := insert(tenant, "Current category")
	tenantCtx := tenant.Context(ctx)
	row := relatedProduct{CategoryID: &last.ID}
	if err := model.Create(tenantCtx, &row); err != nil {
		t.Fatal(err)
	}
	scope := func(_ context.Context, q *model.Builder[relatedCategory]) *model.Builder[relatedCategory] {
		return q.WhereEq("available", true).OrWhereEq("name", "Extra category")
	}
	def, opts := relatedResource(scope)
	opts.Scope = func(_ context.Context, q *model.Builder[relatedProduct]) *model.Builder[relatedProduct] {
		return q.On(tenant)
	}
	compiled, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	page, err := compiled.List(ctx, resource.Query{})
	if err != nil || len(page.Records) != 1 || page.Records[0].Values["category"] != "Current category" {
		t.Fatalf("page = %+v, %v", page, err)
	}
	record, err := compiled.Form(ctx, "1", resource.Update)
	choices := record.Choices["category"]
	if err != nil || len(choices) != 51 || choices[0].Label != "Category 1" ||
		choices[50].Label != "Current category" || record.Values["category"] != "51" {
		t.Fatalf("bounded edit form = %+v, %v", record, err)
	}
	create, err := compiled.Form(ctx, "", resource.Create)
	if err != nil || len(create.Choices["category"]) != 50 {
		t.Fatalf("bounded create form = %+v, %v", create, err)
	}
	_, err = compiled.UpdateRecord(ctx, "1", resource.UpdateCommand{Values: map[string]any{"category": int64(1)}})
	if err == nil || !strings.Contains(err.Error(), "context database connection") {
		t.Fatalf("accepted cross-connection assignment: %v", err)
	}
}

func TestBelongsToRejectsUnsupportedScopesAndMapping(t *testing.T) {
	primary, wrong := relationDB(t), relationDB(t)
	ctx := primary.Context(t.Context())
	for _, test := range []struct {
		name  string
		scope func(*model.Builder[relatedCategory]) *model.Builder[relatedCategory]
	}{
		{"wrong database", func(q *model.Builder[relatedCategory]) *model.Builder[relatedCategory] {
			return q.On(wrong).WhereEq("available", true)
		}},
		{"not a predicate", func(q *model.Builder[relatedCategory]) *model.Builder[relatedCategory] {
			return q.OrderBy("id")
		}},
		{"missing predicates", func(q *model.Builder[relatedCategory]) *model.Builder[relatedCategory] { return q }},
	} {
		t.Run(test.name, func(t *testing.T) {
			def, opts := relatedResource(func(_ context.Context, q *model.Builder[relatedCategory]) *model.Builder[relatedCategory] {
				return test.scope(q)
			})
			compiled, err := laravelmodel.Compile(def, opts)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := compiled.List(ctx, resource.Query{}); err == nil || !strings.Contains(err.Error(), "relationship scope") {
				t.Fatalf("accepted invalid relation scope: %v", err)
			}
		})
	}
	def, opts := relatedResource(func(_ context.Context, q *model.Builder[relatedCategory]) *model.Builder[relatedCategory] {
		return q.WhereEq("available", true)
	})
	def.Fields = append(def.Fields, resource.Field{Key: "raw_category", Column: "category_id", Kind: resource.Integer, Read: true})
	if _, err := laravelmodel.Compile(def, opts); err == nil || !strings.Contains(err.Error(), "foreign key") {
		t.Fatalf("accepted unscoped foreign-key projection: %v", err)
	}
}

type mappedProduct struct {
	ID               int64
	ClassificationID *int64
	Category         *relatedCategory `model:"belongs_to,foreign_key=classification_id"`
}

func TestBelongsToDeclaresOneReadOnlyFieldWithCustomForeignKey(t *testing.T) {
	def := resource.Definition[mappedProduct]{
		Key: "products", Title: "Products", Concurrency: resource.Concurrency{LastWriteWins: true},
		Fields: []resource.Field{fields.Integer("id", "ID")},
	}
	opts := laravelmodel.Options[mappedProduct]{
		Scope:     func(_ context.Context, q *model.Builder[mappedProduct]) *model.Builder[mappedProduct] { return q },
		Authorize: func(context.Context, resource.Operation, *mappedProduct) error { return nil },
		Relations: []laravelmodel.Relation[mappedProduct]{
			laravelmodel.BelongsTo[mappedProduct]("group", "Product category", "category",
				func(_ context.Context, q *model.Builder[relatedCategory]) *model.Builder[relatedCategory] {
					return q.WhereEq("available", true)
				},
				func(c relatedCategory) string { return c.Name }),
		},
	}
	compiled, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	declared := compiled.Definition().Fields
	if len(declared) != 2 || declared[0].Key != "id" {
		t.Fatalf("expected one appended relationship field, got %+v", declared)
	}
	if relation := declared[1]; relation.Key != "group" || relation.Label != "Product category" ||
		relation.Column != "classification_id" || !relation.Nullable || !relation.Read || relation.Create || relation.Update {
		t.Fatalf("unexpected relationship field: %+v", relation)
	}
	def.Fields = append(def.Fields, fields.Integer("group", "Duplicated", fields.Column("classification_id")))
	if _, err := laravelmodel.Compile(def, opts); err == nil || !strings.Contains(err.Error(), "unique public key") {
		t.Fatalf("accepted an ordinary field with the same public key: %v", err)
	}
	def.Fields[1] = resource.Field{Key: "raw", Column: "classification_id", Kind: resource.Integer, Create: true}
	if _, err := laravelmodel.Compile(def, opts); err == nil || !strings.Contains(err.Error(), "foreign key") {
		t.Fatalf("accepted a write-only alias that bypasses relationship validation: %v", err)
	}
}

func relatedResource(scope func(context.Context, *model.Builder[relatedCategory]) *model.Builder[relatedCategory]) (
	resource.Definition[relatedProduct], laravelmodel.Options[relatedProduct],
) {
	return resource.Definition[relatedProduct]{
		Key: "products", Title: "Products", Concurrency: resource.Concurrency{LastWriteWins: true},
	}, laravelmodel.Options[relatedProduct]{
		Scope:     func(_ context.Context, q *model.Builder[relatedProduct]) *model.Builder[relatedProduct] { return q },
		Authorize: func(context.Context, resource.Operation, *relatedProduct) error { return nil },
		Relations: []laravelmodel.Relation[relatedProduct]{
			laravelmodel.BelongsTo[relatedProduct]("category", "Category", "category", scope,
				func(c relatedCategory) string { return c.Name }, fields.Editable()),
		},
	}
}

func relationDB(t *testing.T) *db.DB {
	t.Helper()
	database, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(t.TempDir(), "relations.sqlite")}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	ctx := database.Context(t.Context())
	if err := schema.Create(ctx, "related_categories", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.Boolean("available")
	}); err != nil {
		t.Fatal(err)
	}
	if err := schema.Create(ctx, "related_products", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("category_id").Nullable()
	}); err != nil {
		t.Fatal(err)
	}
	return database
}
