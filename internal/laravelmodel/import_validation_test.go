package laravelmodel_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	excel "github.com/assurrussa/laravel-go-excel"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"

	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type importProduct struct {
	ID    int64
	Name  string
	Code  string
	Price int64
}

func (importProduct) TableName() string { return "import_products" }

func importValidationFixture(t *testing.T) (context.Context, laravelmodel.Compiled) {
	t.Helper()
	ctx := relationDB(t).Context(t.Context())
	if _, err := db.Exec(ctx, `CREATE TABLE import_products (
  id INTEGER PRIMARY KEY, name TEXT COLLATE NOCASE UNIQUE, code TEXT, price INTEGER UNIQUE
 )`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO import_products (id, name, code, price)
 VALUES (1, 'Book', 'AB', 7), (2, 'Lamp', 'BC', 8)`); err != nil {
		t.Fatal(err)
	}
	compiled, err := laravelmodel.Compile(resource.Definition[importProduct]{
		Key: "products", Title: "Products", Concurrency: resource.Concurrency{LastWriteWins: true},
		Fields: []resource.Field{
			fields.Text("name", "Name", fields.Editable()),
			fields.Text("code", "Code", fields.Editable()),
			fields.Integer("price", "Price", fields.Editable()),
		},
		Presentation: resource.Presentation{Rules: map[string]resource.FieldRules{
			"price": {EditableWhen: resource.Equal("code", "BC")},
		}},
	}, laravelmodel.Options[importProduct]{
		Scope:     func(_ context.Context, q *model.Builder[importProduct]) *model.Builder[importProduct] { return q },
		Authorize: func(context.Context, resource.Operation, *importProduct) error { return nil },
		ValidateUpdate: func(_ context.Context, p importProduct) (validation.Errors, error) {
			var invalid validation.Errors
			if p.Name == "Lamp" {
				invalid.Add("name", "Rename the lamp before editing.")
			}
			return invalid, nil
		},
		Import: new(laravelmodel.ImportOptions[importProduct]).Fields("name", "code", "price").
			MatchBy("code").Unique("name", "price").AllowCreate().AllowUpdate().
			Authorize(func(context.Context) error { return nil }),
	})
	if err != nil {
		t.Fatal(err)
	}
	return ctx, compiled
}

func TestImportUpdateMatchesCRUD(t *testing.T) {
	t.Parallel()
	ctx, compiled := importValidationFixture(t)
	preview, err := asCap[laravelmodel.Importable](t, compiled).PrepareImport(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		id, name, code string
		price          int64
		changed        bool
		problem        string
	}{
		{"1", "Changed", "AB", 7, true, ""}, // unchanged, conditionally locked price
		{"1", "Changed", "AB", 9, false, "price"},
		{"2", "Lamp", "BC", 8, false, ""}, // no effective changes, so the model validator does not run
		{"2", "Lamp", "BC", 9, false, "name"},
	} {
		csv := fmt.Sprintf("name,code,price\n%s,%s,%d\n", tc.name, tc.code, tc.price)
		p, err := preview(importing.Request{Format: excel.CSV, Reader: strings.NewReader(csv), Size: int64(len(csv))})
		if err != nil {
			t.Fatal(err)
		}
		actual, err := compiled.UpdateRecord(ctx, tc.id, resource.UpdateCommand{
			Values: map[string]any{"name": tc.name, "code": tc.code, "price": tc.price},
		})
		if tc.problem != "" {
			var invalid *resource.ValidationError
			if !errors.As(err, &invalid) || invalid.Fields[tc.problem] == "" ||
				p.Invalid != 1 || len(p.Errors) != 1 || p.Errors[0].Field != tc.problem {
				t.Fatalf("%q: expected validation error on %s, preview %+v, update error %v", csv, tc.problem, p, err)
			}
		} else if err != nil || actual.Changed != tc.changed || p.Update != 1 || p.ErrorCount != 0 {
			t.Fatalf("%q: preview %+v, update %+v, error %v", csv, p, actual, err)
		}
	}
}

func TestImportUniqueReportsAllFields(t *testing.T) {
	t.Parallel()
	ctx, compiled := importValidationFixture(t)
	preview, err := asCap[laravelmodel.Importable](t, compiled).PrepareImport(ctx)
	if err != nil {
		t.Fatal(err)
	}
	const csv = "name,code,price\nBook,BC,7\n"
	p, err := preview(importing.Request{Format: excel.CSV, Reader: strings.NewReader(csv), Size: int64(len(csv))})
	if err != nil || p.Conflicts != 1 || len(p.Errors) != 2 {
		t.Fatalf("expected both uniqueness conflicts on the same row: %+v, %v", p, err)
	}
	for i, key := range []string{"name", "price"} {
		if problem := p.Errors[i]; problem.Number != 2 || problem.Code != "unique_conflict" || problem.Field != key {
			t.Fatalf("unexpected %s conflict: %+v", key, problem)
		}
	}
}

func TestImportUniqueUsesColumnCollation(t *testing.T) {
	t.Parallel()
	ctx, compiled := importValidationFixture(t)
	preview, err := asCap[laravelmodel.Importable](t, compiled).PrepareImport(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Prices are unchanged. The two names are new and differ only in case.
	const csv = "name,code,price\nTorch,AB,7\nTORCH,BC,8\n"
	p, err := preview(importing.Request{Format: excel.CSV, Reader: strings.NewReader(csv), Size: int64(len(csv))})
	if err != nil || p.Conflicts != 2 || len(p.Errors) != 2 {
		t.Fatalf("NOCASE uniqueness was ignored: %+v, %v", p, err)
	}
	for i, problem := range p.Errors {
		if problem.Number != i+2 || problem.Field != "name" || problem.Code != "duplicate_value" {
			t.Fatalf("unexpected duplicate: %+v", problem)
		}
	}
}
