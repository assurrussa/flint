package laravelmodel_test

import (
	"context"
	"errors"
	"net/url"
	"reflect"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func TestReadProjectionRejectsUnsupportedFieldsAndQueries(t *testing.T) {
	def, opts := exportDefinition()
	def.Fields = append(def.Fields, fields.Integer("counter", "Revision", fields.Column("revision")))
	s, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, spec := range []laravelmodel.ReadSpec{
		{Key: "orders"},
		{Key: "other", List: []string{"id"}},
		{Key: "orders", List: []string{}},
		{Key: "orders", List: []string{"id"}, Detail: []string{}},
		{Key: "orders", List: []string{"total", "total"}},
		{Key: "orders", List: []string{"unknown"}},
		{Key: "orders", List: []string{"secret"}},
		{Key: "orders", Detail: []string{"org"}},
		{Key: "orders", List: []string{"counter"}},
		{Key: "orders", List: []string{"id"}, PageSize: 2},
		{Key: "orders", List: []string{"id"}, Filters: []string{"status"}},
		{Key: "orders", List: []string{"id"}, Filters: []string{"search"}},
		{Key: "orders", Detail: []string{"status"}, Filters: []string{"status"}},
		{Key: "orders", List: []string{"status"}, Filters: []string{"status", "status"}},
		{Key: "orders", List: []string{"total"}, Filters: []string{"total"}},
		{Key: "orders", List: []string{"total"}, Sorts: []string{"total", "total"}},
		{Key: "orders", List: []string{"id"}, Sorts: []string{"id"}},
		{Key: "orders", List: []string{"status"}, Detail: []string{"total"}, Sorts: []string{"total"}},
	} {
		if _, err := laravelmodel.CompileRead(s, spec); err == nil {
			t.Errorf("accepted invalid read %+v", spec)
		}
	}
	checkReadQueryLimits(t, s)
	for _, paging := range []datagrid.Pagination{{Strategy: datagrid.Cursor}, {DefaultSize: 50}} {
		def.Pagination = paging
		s, err = laravelmodel.Compile(def, opts)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := laravelmodel.CompileRead(s, laravelmodel.ReadSpec{Key: "orders", List: []string{"id"}}); err == nil {
			t.Fatal("accepted unsupported paging", paging)
		}
	}
}

func checkReadQueryLimits(t *testing.T, source laravelmodel.Compiled) {
	t.Helper()
	ctx := t.Context()
	plan, err := laravelmodel.CompileRead(source, laravelmodel.ReadSpec{Key: "orders", List: []string{"id", "total"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plan.Read(ctx, "1"); !errors.Is(err, resource.ErrForbidden) {
		t.Errorf("allowed detail without a projection: %v", err)
	}
	for _, query := range []resource.Query{
		{Page: -1},
		{Page: 101},
		{PageSize: 25},
		{View: "foo"},
		{PageURL: &url.URL{}},
		{Cursor: "foo"},
		{Sort: resource.Sort{Key: "total", Direction: resource.Descending}},
		{Filters: map[string]string{"status": "complete"}},
		{Filters: map[string]string{"deleted": "true"}},
		{Filters: map[string]string{"search": ""}},
	} {
		if _, err := plan.List(ctx, query); !errors.Is(err, resource.ErrInvalidQuery) {
			t.Errorf("accepted invalid query %+v: %v", query, err)
		}
	}
	plan, err = laravelmodel.CompileRead(source, laravelmodel.ReadSpec{Key: "orders", Detail: []string{"id"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plan.List(ctx, resource.Query{}); !errors.Is(err, resource.ErrForbidden) {
		t.Errorf("allowed list without a projection: %v", err)
	}
}

func TestReadProjectionDoesNotExposeStorageOrCustomValues(t *testing.T) {
	source, err := initialProductForm(
		fields.File("name", "Photo", resource.Upload{MaxBytes: 1024, MediaTypes: []string{"image/jpeg"}}),
		fields.Text("alias", "Private key", fields.Column("name")),
		fields.HTML("note", "Description"),
		fields.RichText("label", "Body"),
		fields.Text("title", "Custom text"),
		fields.Boolean("flag", "Custom bool"),
		fields.MultiSelect("sizes", "Sizes", []resource.Choice{{Value: "S", Label: "Small"}}),
		fields.Text("size", "Size", fields.HideOnDetail()),
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"name", "alias", "note", "label", "title", "flag", "sizes", "size"} {
		if _, err := laravelmodel.CompileRead(source, laravelmodel.ReadSpec{Key: "products", Detail: []string{key}}); err == nil {
			t.Errorf("exposed protected field %q", key)
		}
	}
}

func TestReadProjectionRejectsHiddenFilterAlias(t *testing.T) {
	source, err := initialProductForm(
		fields.Boolean("active", "Active", fields.HideOnIndex(), fields.ToggleFilter("size", "Active", nil)),
		fields.Text("size", "Size"),
	)
	if err != nil {
		t.Fatal(err)
	}
	_, err = laravelmodel.CompileRead(source, laravelmodel.ReadSpec{
		Key: "products", List: []string{"size"}, Filters: []string{"size"},
	})
	if err == nil {
		t.Fatal("allowed a hidden field to be filtered by another field's public key")
	}
}

func TestReadProjectionKeepsDisplayLabelsSeparateFromFilterValues(t *testing.T) {
	ctx := relationDB(t).Context(t.Context())
	if _, err := db.Exec(ctx, `CREATE TABLE detail_items (
		id TEXT PRIMARY KEY COLLATE NOCASE, name TEXT, alias TEXT, active BOOLEAN, title TEXT,
		status TEXT, body TEXT, note TEXT, secret TEXT, photo TEXT
	)`); err != nil {
		t.Fatal(err)
	}
	row := detailItem{ID: "ABC", Status: "on", Active: new(false), Secret: "protected"}
	if err := model.Create(ctx, &row); err != nil {
		t.Fatal(err)
	}
	s, err := laravelmodel.Compile(resource.Definition[detailItem]{
		Key: "items", Title: "Items",
		Fields: []resource.Field{
			fields.Text("id", "ID"), fields.Boolean("active", "Active"), fields.Text("alias", "Alias"),
			fields.Text("secret", "Secret", fields.DisplayUsing(func(detailItem) string {
				t.Error("ran display callback for unselected field")
				return "protected"
			})),
			fields.Select("status", "Status", []resource.Choice{{Value: "on", Label: "Active"}}),
		},
	}, laravelmodel.Options[detailItem]{
		Scope:     func(_ context.Context, q *model.Builder[detailItem]) *model.Builder[detailItem] { return q },
		Authorize: func(context.Context, resource.Operation, *detailItem) error { return nil },
		Filters: []crud.Option[detailItem]{crud.WithFilters(
			crud.Scope("status", "Status", func(q *model.Builder[detailItem], value string) *model.Builder[detailItem] {
				return q.WhereEq("status", value)
			}),
		)},
	})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := laravelmodel.CompileRead(s, laravelmodel.ReadSpec{
		Key: "items", List: []string{"id"}, Detail: []string{"status", "active", "alias"}, Filters: []string{"status"},
	})
	if err != nil {
		t.Fatal(err)
	}
	plan.Catalog().Filters[0].Choices[0].Value = "mutated"
	if plan.Catalog().Filters[0].Choices[0].Value != "on" {
		t.Fatal("choice metadata can change the compiled plan")
	}
	q := resource.Query{Filters: map[string]string{"status": "Active"}}
	if _, err := plan.List(ctx, q); !errors.Is(err, resource.ErrInvalidQuery) {
		t.Fatalf("accepted display label as a filter: %v", err)
	}
	q.Filters["status"] = "on"
	page, err := plan.List(ctx, q)
	if err != nil || !reflect.DeepEqual(page.Items, []map[string]any{{"id": "ABC"}}) {
		t.Fatalf("bad filtered list: %+v, %v", page, err)
	}
	detail, err := plan.Read(ctx, "ABC")
	if err != nil || !reflect.DeepEqual(detail, map[string]any{"status": "Active", "active": false, "alias": nil}) {
		t.Fatalf("unexpected detail: %+v, %v", detail, err)
	}
	if _, err := plan.Read(ctx, "abc"); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("accepted inexact id: %v", err)
	}
}

func checkScopedReadProjection(t *testing.T, ctx context.Context) {
	t.Helper()
	grants := exportGrants{"resource.orders.list": {{Kind: "org", ID: "a"}}}
	ctx = accesscheck.Bind(ctx, grants)
	for _, strategy := range []string{datagrid.Counted, datagrid.Simple} {
		t.Run(strategy, func(t *testing.T) {
			plan := orderReadPlan(t, strategy, false)
			q := resource.Query{
				Filters: map[string]string{"status": "complete"},
				Sort:    resource.Sort{Key: "total", Direction: resource.Descending},
			}
			for i, id := range []string{"2", "6", "1"} {
				q.Page = i + 1
				result, err := plan.List(ctx, q)
				if err != nil || result.PageSize != 1 || result.Page != q.Page || result.HasNext != (i < 2) ||
					len(result.Items) != 1 || result.Items[0]["id"] != id || len(result.Items[0]) != 2 {
					t.Fatalf("unexpected visible rows: %+v, %v", result, err)
				}
			}
			detail, err := plan.Read(ctx, "1")
			if err != nil || !reflect.DeepEqual(detail, map[string]any{"status": "complete", "total": "150"}) {
				t.Fatalf("unexpected detail: %+v, %v", detail, err)
			}
			for _, id := range []string{"3", "4", "5", "999"} {
				if _, err := plan.Read(ctx, id); !errors.Is(err, resource.ErrNotFound) {
					t.Fatalf("read hidden, trashed or absent row %q: %v", id, err)
				}
			}
		})
	}
	plan := orderReadPlan(t, datagrid.Simple, true)
	if page, err := plan.List(ctx, resource.Query{}); !errors.Is(err, resource.ErrNotFound) || len(page.Items) != 0 {
		t.Fatalf("list ignored inconsistent row scope: %+v, %v", page, err)
	}
	delete(grants, "resource.orders.list")
	if err := plan.Authorize(ctx); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("catalog allowed a denied resource: %v", err)
	}
	q := resource.Query{Filters: map[string]string{"secret": "guess"}}
	if _, err := plan.List(ctx, q); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("query validation leaked a hidden resource's capabilities: %v", err)
	}
}

func orderReadPlan(t *testing.T, strategy string, mismatch bool) laravelmodel.ReadPlan {
	t.Helper()
	def, _ := exportDefinition()
	def.Pagination.Strategy = strategy
	opts := orgExportOptions("org/a")
	opts.Authorize = func(_ context.Context, op resource.Operation, row *exportOrder) error {
		if op != resource.List || row != nil {
			t.Fatalf("unexpected policy %q, row %+v", op, row)
		}
		return nil
	}
	if mismatch {
		opts.AccessScopes = func(context.Context, exportOrder) ([]rbac.ScopeRef, error) {
			return []rbac.ScopeRef{{Kind: "org", ID: "b"}}, nil
		}
	}
	source, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	spec := laravelmodel.ReadSpec{
		Key: "orders", List: []string{"id", "total"}, Detail: []string{"status", "total"},
		Filters: []string{"status"}, Sorts: []string{"total"},
	}
	plan, err := laravelmodel.CompileRead(source, spec)
	if err != nil {
		t.Fatal(err)
	}
	spec.Sorts[0] = "replaced"
	if c := plan.Catalog(); c.List[1].Currency != "RUB" || !c.List[1].MinorUnits || c.Sorts[0] != "total" {
		t.Fatalf("invalid metadata: %+v", c)
	}
	return plan
}
