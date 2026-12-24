package laravelmodel_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	excel "github.com/assurrussa/laravel-go-excel"
	"go.laravel.com/model"
	"go.laravel.com/validation"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func TestImportRequiresExplicitFieldsAndAuthority(t *testing.T) {
	t.Parallel()
	def, opts := exportDefinition()
	def.Fields = []resource.Field{
		fields.Text("status", "Status", fields.Editable(), fields.Required()),
		fields.Integer("total", "Total", fields.Editable()),
		fields.Text("secret", "Secret", fields.Editable(), fields.HideOnIndex()),
		fields.Integer("id", "ID"),
	}
	opts.Export = nil
	opts.Authorize = func(context.Context, resource.Operation, *exportOrder) error { return nil }
	spec := func() *laravelmodel.ImportOptions[exportOrder] {
		return new(laravelmodel.ImportOptions[exportOrder]).Fields("status", "total").MatchBy("status").AllowCreate()
	}
	for _, bad := range []*laravelmodel.ImportOptions[exportOrder]{
		spec().Fields(), spec().Fields("status", "status"), spec().Fields("id"), spec().Fields("total").MatchBy("total"),
		spec().Fields("status", "unknown"), spec().MatchBy("missing"), spec().MatchBy("status", "status"),
		spec().Fields("secret", "status").MatchBy("secret"), spec().Fields("secret", "status").Unique("secret"),
		spec().MatchField("status", "detail.sku"), spec().Formats("xls"), spec().Formats(excel.CSV, excel.CSV),
		spec().Limits(0, 1), spec().Limits(1, 0), spec().Unique("missing"), spec().Unique("status", "status"),
		spec().MaxLength(0, "status"), spec().MaxLength(10, "unknown"), spec().MaxLength(10, "total"),
		new(laravelmodel.ImportOptions[exportOrder]).Fields("status").MatchBy("status"),
	} {
		opts.Import = bad
		if _, err := laravelmodel.Compile(def, opts); err == nil {
			t.Fatalf("accepted invalid declaration: %+v", bad)
		}
	}
	opts.Import = spec()
	compiled, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	c := asCap[laravelmodel.Importable](t, compiled)
	opts.Import.Formats("xls").AllowQueue()
	c.ImportFormats()[0] = "xls"
	if !slices.Equal(c.ImportFormats(), []excel.Format{excel.CSV, excel.XLSX}) || c.ImportMaxBytes() != 5<<20 || c.CanQueueImport() {
		t.Fatal("mutable or incorrect defaults")
	}
	if _, err := c.PrepareImport(t.Context()); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("no Access and no explicit policy: %v", err)
	}
}

type previewOnlyGrants struct{ exportGrants }

func (previewOnlyGrants) AllowsMutation() bool { return false }

func TestImportRequiresBothResourcesAndAppliesRelationScope(t *testing.T) {
	t.Parallel()
	ctx := relationDB(t).Context(t.Context())
	for _, category := range []relatedCategory{
		{Name: "Allowed", Available: true},
		{Name: "Hidden", Available: true},
		{Name: "Unavailable"},
		{Name: "Duplicated", Available: true},
		{Name: "Duplicated", Available: true},
	} {
		if err := model.Create(ctx, &category); err != nil {
			t.Fatal(err)
		}
	}
	categories, err := laravelmodel.Compile(resource.Definition[relatedCategory]{
		Key: "categories", Title: "Categories", Fields: []resource.Field{fields.Text("name", "Name")},
	}, laravelmodel.Options[relatedCategory]{
		Authorize: func(context.Context, resource.Operation, *relatedCategory) error { return nil },
		Scope: func(_ context.Context, q *model.Builder[relatedCategory]) *model.Builder[relatedCategory] {
			return q.WhereNe("name", "Hidden")
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	def, opts := relatedResource(func(_ context.Context, q *model.Builder[relatedCategory]) *model.Builder[relatedCategory] {
		return q.WhereEq("available", true)
	})
	opts.Import = new(laravelmodel.ImportOptions[relatedProduct]).Fields("category").
		ResolveBy("category", "categories", "name").MatchBy("category").AllowCreate()
	def.Fields = []resource.Field{fields.Text("category.name", "Category name")}
	rejected := opts
	rejected.Import = new(laravelmodel.ImportOptions[relatedProduct]).Fields("lookup").
		MatchField("lookup", "category.name").MatchBy("lookup").AllowUpdate()
	if _, err := laravelmodel.Compile(def, rejected); err == nil {
		t.Fatal("allowed matching a belongs_to projection without verifying access to its resource")
	}
	products, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	resources := map[string]laravelmodel.Compiled{"products": products}
	if err := laravelmodel.BindImports(resources); err == nil {
		t.Fatal("accepted missing target")
	}
	resources["categories"] = categories
	checkHiddenImportRelation(t, categories, opts)
	if err := laravelmodel.BindImports(resources); err != nil {
		t.Fatal(err)
	}
	grants := exportGrants{
		"resource.products.list": {{}}, "resource.products.import": {{}}, "resource.products.create": {{}},
		"resource.categories.list": {{}},
	}
	imp := asCap[laravelmodel.Importable](t, products)
	if _, err := imp.PrepareImport(accesscheck.Bind(ctx, previewOnlyGrants{grants})); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("role preview admitted: %v", err)
	}
	for _, key := range []string{"resource.products.list", "resource.products.import", "resource.categories.list"} {
		grant := grants[key]
		delete(grants, key)
		if _, err := imp.PrepareImport(accesscheck.Bind(ctx, grants)); !errors.Is(err, resource.ErrForbidden) {
			t.Fatalf("allowed missing %s: %v", key, err)
		}
		grants[key] = grant
	}
	preview, err := imp.PrepareImport(accesscheck.Bind(ctx, grants))
	if err != nil {
		t.Fatal(err)
	}
	const csv = "category\nAllowed\nHidden\nUnavailable\nMissing\nDuplicated\nallowed\n"
	p, err := preview(importing.Request{Format: excel.CSV, Reader: strings.NewReader(csv), Size: int64(len(csv))})
	if err != nil || p.Create != 1 || p.Invalid != 5 || p.Rows[0].Status != "create" {
		t.Fatalf("bad relation resolution: %+v, %v", p, err)
	}
	for _, problem := range p.Errors {
		if problem.Code != "unavailable_relation" || problem.Field != "category" {
			t.Fatalf("disclosed why a relation isn't available: %+v", problem)
		}
	}
}

func checkHiddenImportRelation(t *testing.T, categories laravelmodel.Compiled, opts laravelmodel.Options[relatedProduct]) {
	t.Helper()
	opts.Relations = []laravelmodel.Relation[relatedProduct]{
		laravelmodel.BelongsTo[relatedProduct]("category", "Category", "category",
			func(_ context.Context, q *model.Builder[relatedCategory]) *model.Builder[relatedCategory] { return q },
			func(c relatedCategory) string { return c.Name }, fields.Editable(), fields.HideOnIndex()),
	}
	for _, hidden := range []bool{true, false} {
		def := resource.Definition[relatedProduct]{
			Key: "products", Title: "Products", Concurrency: resource.Concurrency{LastWriteWins: true},
		}
		if !hidden {
			def.Fields = []resource.Field{fields.Text("category.name", "Category name")}
		}
		products, err := laravelmodel.Compile(def, opts)
		if err != nil {
			t.Fatal(err)
		}
		err = laravelmodel.BindImports(map[string]laravelmodel.Compiled{"products": products, "categories": categories})
		if (err != nil) != hidden {
			t.Fatalf("incorrect matching access for hidden=%t: %v", hidden, err)
		}
	}
}

type importName string

func (importName) String() string { return "masked" }

type importCategory struct {
	ID   int64
	Name importName
}

func (importCategory) TableName() string { return "related_categories" }

func TestImportMatchesStoredScalarsAndReportsEmptyValidationErrors(t *testing.T) {
	t.Parallel()
	ctx := relationDB(t).Context(t.Context())
	if err := model.Create(ctx, &relatedCategory{Name: "Existing", Available: true}); err != nil {
		t.Fatal(err)
	}
	compiled, err := laravelmodel.Compile(resource.Definition[importCategory]{
		Key: "categories", Title: "Categories", Concurrency: resource.Concurrency{LastWriteWins: true},
		Fields: []resource.Field{fields.Text("name", "Name", fields.Editable())},
	}, laravelmodel.Options[importCategory]{
		Scope:     func(_ context.Context, q *model.Builder[importCategory]) *model.Builder[importCategory] { return q },
		Authorize: func(context.Context, resource.Operation, *importCategory) error { return nil },
		ValidateCreate: func(_ context.Context, c importCategory) (validation.Errors, error) {
			if c.Name == "Invalid" {
				return nil, &resource.ValidationError{}
			}
			return nil, nil
		},
		Import: new(laravelmodel.ImportOptions[importCategory]).Fields("name").MatchBy("name").
			AllowCreate().AllowUpdate().Authorize(func(context.Context) error { return nil }),
	})
	if err != nil {
		t.Fatal(err)
	}
	preview, err := asCap[laravelmodel.Importable](t, compiled).PrepareImport(ctx)
	if err != nil {
		t.Fatal(err)
	}
	const csv = "name\nExisting\nNew\nInvalid\n"
	p, err := preview(importing.Request{Format: excel.CSV, Reader: strings.NewReader(csv), Size: int64(len(csv))})
	if err != nil || p.Create != 1 || p.Update != 1 || p.Invalid != 1 || len(p.Errors) != 1 ||
		p.Errors[0].Number != 4 || p.Errors[0].Code != "validation_failed" {
		t.Fatalf("unexpected preview: %+v, %v", p, err)
	}
}

type importDetail struct {
	ID, ProductID int64
	SKU           string
}

type keyedProduct struct {
	ID, Revision int64
	SKU          *string
	Detail       *importDetail `model:"has_one,foreign_key=product_id"`
}

func TestApplyImportRequiresADeclaredModelKey(t *testing.T) {
	t.Parallel()
	def := resource.Definition[keyedProduct]{
		Key: "catalog", Title: "Catalog", Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{fields.Text("detail.sku", "SKU")},
	}
	spec := func() *laravelmodel.ImportOptions[keyedProduct] {
		return new(laravelmodel.ImportOptions[keyedProduct]).Fields("sku").MatchField("sku", "detail.sku").
			MatchBy("sku").AllowUpdate().AllowApply()
	}
	opts := laravelmodel.Options[keyedProduct]{
		Scope:     func(_ context.Context, q *model.Builder[keyedProduct]) *model.Builder[keyedProduct] { return q },
		Authorize: func(context.Context, resource.Operation, *keyedProduct) error { return nil },
		History:   laravelmodel.History[keyedProduct](),
	}
	for _, invalid := range []*laravelmodel.ImportOptions[keyedProduct]{
		spec(), spec().CreateMatchField("sku", "id"), spec().CreateMatchField("sku", "revision"),
		spec().CreateMatchField("sku", "unknown"), spec().CreateMatchField("other", "sku"),
		spec().CreateMatchField("sku", "sku").CreateMatchField("sku", "sku"),
	} {
		opts.Import = invalid
		if _, err := laravelmodel.Compile(def, opts); err == nil {
			t.Fatal("accepted an invalid match source")
		}
	}
	opts.Import = spec().CreateMatchField("sku", "sku")
	if _, err := laravelmodel.Compile(def, opts); err != nil {
		t.Fatalf("update-only import: %v", err)
	}
	opts.History = nil
	if _, err := laravelmodel.Compile(def, opts); err == nil {
		t.Fatal("missing history accepted")
	}
	opts.History = laravelmodel.History[keyedProduct]()
	def.Concurrency = resource.Concurrency{LastWriteWins: true}
	if _, err := laravelmodel.Compile(def, opts); err == nil {
		t.Fatal("missing revision accepted")
	}
}
