//go:build !flintfast

package laravelmodel_test

import (
	"context"
	"encoding/json"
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

type embeddedBase struct {
	ID       int64
	Revision int64
}

type embeddedItem struct {
	embeddedBase
	Title string
}

type pointerEmbeddedItem struct {
	*embeddedBase
	Title string
}

type codedCatalogItem struct {
	ID       int64
	Code     string `db:"code"`
	Name     string
	Revision int64
}

func TestEmbeddedPrimaryKeyAndRevision(t *testing.T) {
	t.Parallel()

	dsn := "sqlite:" + filepath.Join(t.TempDir(), "embedded.sqlite")
	client := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}}, laraveltest.Env(map[string]string{
		"DATABASE_URL": dsn,
	}))
	ctx := client.Context()

	if err := schema.Create(ctx, "embedded_items", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("revision")
		table.String("title")
	}); err != nil {
		t.Fatal(err)
	}

	compiled, err := laravelmodel.Compile(resource.Definition[embeddedItem]{
		Key:         "embedded",
		Title:       "Embedded items",
		Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{
			fields.Integer("id", "ID", fields.Sortable()),
			fields.Text("title", "Title", fields.Editable(), fields.Required()),
		},
	}, laravelmodel.Options[embeddedItem]{
		Scope:     func(_ context.Context, q *model.Builder[embeddedItem]) *model.Builder[embeddedItem] { return q },
		Authorize: func(context.Context, resource.Operation, *embeddedItem) error { return nil },
	})
	if err != nil {
		t.Fatalf("Compile embedded model failed: %v", err)
	}

	created, err := compiled.Create(ctx, resource.Mutation{
		Values: map[string]json.RawMessage{"title": json.RawMessage(`"First"`)},
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if created.ID == "" || created.Revision != "1" {
		t.Fatalf("unexpected created record: %+v", created)
	}

	updated, err := compiled.Update(ctx, created.ID, resource.Mutation{
		Revision: created.Revision,
		Values:   map[string]json.RawMessage{"title": json.RawMessage(`"Updated"`)},
	})
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	if updated.Values["title"] != "Updated" || updated.Revision != "2" {
		t.Fatalf("unexpected updated record: %+v", updated)
	}

	detail, err := compiled.ReadRecord(ctx, created.ID)
	if err != nil || detail.Values["title"] != "Updated" {
		t.Fatalf("ReadRecord = %+v, %v", detail, err)
	}

	page, err := compiled.List(ctx, resource.Query{})
	if err != nil || len(page.Records) != 1 || page.Records[0].ID != created.ID {
		t.Fatalf("List = %+v, %v", page, err)
	}

	if err := compiled.Delete(ctx, created.ID, updated.Revision); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}

	// Pointer-embedded primary key must be rejected at Compile.
	if _, err := laravelmodel.Compile(resource.Definition[pointerEmbeddedItem]{
		Key:   "ptr-embedded",
		Title: "Pointer embedded",
		Fields: []resource.Field{
			fields.Text("title", "Title"),
		},
	}, laravelmodel.Options[pointerEmbeddedItem]{
		Scope: func(_ context.Context, q *model.Builder[pointerEmbeddedItem]) *model.Builder[pointerEmbeddedItem] {
			return q
		},
		Authorize: func(context.Context, resource.Operation, *pointerEmbeddedItem) error { return nil },
	}); err == nil {
		t.Fatal("expected Compile error for pointer-embedded ID")
	}
}

func TestCustomPrimaryKeyColumn(t *testing.T) {
	t.Parallel()

	dsn := "sqlite:" + filepath.Join(t.TempDir(), "custom-pk.sqlite")
	client := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}}, laraveltest.Env(map[string]string{
		"DATABASE_URL": dsn,
	}))
	ctx := client.Context()

	if err := schema.Create(ctx, "coded_catalog_items", func(table *schema.Blueprint) {
		table.ID()
		table.String("code").Unique()
		table.String("name")
		table.BigInteger("revision")
	}); err != nil {
		t.Fatal(err)
	}

	compiled, err := laravelmodel.Compile(resource.Definition[codedCatalogItem]{
		Key:              "coded",
		Title:            "Coded items",
		PrimaryKeyColumn: "code",
		Concurrency:      resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{
			fields.Text("code", "Code", fields.Sortable()),
			fields.Text("name", "Name", fields.Editable(), fields.Required()),
		},
	}, laravelmodel.Options[codedCatalogItem]{
		Scope:     func(_ context.Context, q *model.Builder[codedCatalogItem]) *model.Builder[codedCatalogItem] { return q },
		Authorize: func(context.Context, resource.Operation, *codedCatalogItem) error { return nil },
		Create: func(ctx context.Context, row *codedCatalogItem) error {
			row.Code = "SKU-42"
			return model.Create(ctx, row)
		},
	})
	if err != nil {
		t.Fatalf("Compile custom PK failed: %v", err)
	}

	created, err := compiled.Create(ctx, resource.Mutation{
		Values: map[string]json.RawMessage{"name": json.RawMessage(`"Widget"`)},
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if created.ID != "SKU-42" {
		t.Fatalf("created.ID = %q, want SKU-42", created.ID)
	}

	form, err := compiled.Form(ctx, "SKU-42", resource.Update)
	if err != nil || form.ID != "SKU-42" || form.Values["name"] != "Widget" {
		t.Fatalf("Form(SKU-42) = %+v, %v", form, err)
	}

	updated, err := compiled.Update(ctx, "SKU-42", resource.Mutation{
		Revision: form.Revision,
		Values:   map[string]json.RawMessage{"name": json.RawMessage(`"Widget Pro"`)},
	})
	if err != nil || updated.ID != "SKU-42" || updated.Values["name"] != "Widget Pro" {
		t.Fatalf("Update(SKU-42) = %+v, %v", updated, err)
	}

	if _, err := compiled.Form(ctx, "MISSING", resource.Update); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("Form(MISSING) err = %v, want ErrNotFound", err)
	}

	if err := compiled.Delete(ctx, "SKU-42", updated.Revision); err != nil {
		t.Fatalf("Delete(SKU-42) failed: %v", err)
	}
}
