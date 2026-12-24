package laravelmodel_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	excel "github.com/assurrussa/laravel-go-excel"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

// A host can narrow a collection grant when checking a specific scope.
type importGrants struct {
	exportGrants
	lookupErr error
	createErr error
}

func (g importGrants) Check(ctx context.Context, key string, scopes ...rbac.ScopeRef) error {
	if key == "resource.categories.list" && len(scopes) == 1 && scopes[0].ID == "restricted" {
		return g.lookupErr
	}
	if key == "resource.products.create" && g.createErr != nil {
		return g.createErr
	}
	return g.exportGrants.Check(ctx, key, scopes...)
}

func TestImportRelationRowDenialAndAccessFailure(t *testing.T) {
	t.Parallel()
	ctx := relationDB(t).Context(t.Context())
	for _, name := range []string{"available", "restricted"} {
		if err := model.Create(ctx, &relatedCategory{Name: name, Available: true}); err != nil {
			t.Fatal(err)
		}
	}
	products := asCap[laravelmodel.Importable](t, importScopedProducts(t))
	grants := importGrants{exportGrants: exportGrants{
		"resource.products.list": {{}}, "resource.products.import": {{}}, "resource.products.create": {{}},
		"resource.categories.list": {{}},
	}}
	preview := func() (importing.Preview, error) {
		check, err := products.PrepareImport(accesscheck.Bind(ctx, grants))
		if err != nil {
			t.Fatal(err)
		}
		const csv = "category\navailable\nrestricted\nmissing\n"
		return check(importing.Request{Format: excel.CSV, Reader: strings.NewReader(csv), Size: int64(len(csv))})
	}
	for _, denial := range []error{resource.ErrForbidden, resource.ErrNotFound} {
		grants.lookupErr = denial
		got, err := preview()
		if err != nil || got.Create != 1 || got.Invalid != 2 || len(got.Errors) != 2 {
			t.Fatalf("a denied lookup must not reject the upload: %+v, %v", got, err)
		}
		for i, problem := range got.Errors {
			if problem.Number != i+3 || problem.Field != "category" || problem.Code != "unavailable_relation" ||
				problem.Message != got.Errors[0].Message {
				t.Fatalf("missing and restricted lookups must be indistinguishable: %+v", got.Errors)
			}
		}
	}
	grants.lookupErr = errors.Join(rbac.ErrUnavailable, resource.ErrForbidden)
	if got, err := preview(); !errors.Is(err, rbac.ErrUnavailable) || got.Total != 0 {
		t.Fatalf("lookup failure returned a preview: %+v, %v", got, err)
	}
	grants.lookupErr = resource.ErrForbidden
	grants.createErr = errors.Join(rbac.ErrUnavailable, resource.ErrNotFound)
	if got, err := preview(); !errors.Is(err, rbac.ErrUnavailable) || got.Total != 0 {
		t.Fatalf("candidate access failure returned a preview: %+v, %v", got, err)
	}
}

func importScopedProducts(t *testing.T) laravelmodel.Compiled {
	t.Helper()
	categories, err := laravelmodel.Compile(resource.Definition[relatedCategory]{
		Key: "categories", Title: "Categories", Fields: []resource.Field{fields.Text("name", "Name")},
	}, laravelmodel.Options[relatedCategory]{
		Authorize: func(context.Context, resource.Operation, *relatedCategory) error { return nil },
		Scope:     func(_ context.Context, q *model.Builder[relatedCategory]) *model.Builder[relatedCategory] { return q },
		AccessScopes: func(_ context.Context, c relatedCategory) ([]rbac.ScopeRef, error) {
			return []rbac.ScopeRef{{Kind: "category", ID: c.Name}}, nil
		},
		AccessScopeQuery: func(context.Context, []rbac.ScopeRef) (*db.Query, error) {
			return nil, errors.New("unexpected scoped SQL for a global collection grant")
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
	products, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	resources := map[string]laravelmodel.Compiled{"products": products, "categories": categories}
	if err := laravelmodel.BindImports(resources); err != nil {
		t.Fatal(err)
	}
	return products
}
