package laravelmodel_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type detailItem struct {
	ID     string
	Name   string
	Alias  *string
	Active *bool
	Title  initialText
	Status string
	Body   string
	Note   string
	Secret string
	Photo  string
}

func TestRecordDetailUsesDisplayValuesWithoutWritePolicies(t *testing.T) {
	t.Parallel()
	ctx := relationDB(t).Context(t.Context())
	if _, err := db.Exec(ctx, `CREATE TABLE detail_items (
		id TEXT PRIMARY KEY COLLATE NOCASE, name TEXT, alias TEXT, active BOOLEAN, title TEXT,
		status TEXT, body TEXT, note TEXT, secret TEXT, photo TEXT
	)`); err != nil {
		t.Fatal(err)
	}
	item := detailItem{
		ID: "ABC-1", Name: "Lamp", Status: "on", Note: "index only", Secret: "private", Photo: "photos/key.jpg",
		Active: new(false), Title: "unformatted",
		Body: `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Overview"}]}]}`,
	}
	if err := model.Create(ctx, &item); err != nil {
		t.Fatal(err)
	}
	hiddenCalls := 0
	source, err := laravelmodel.Compile(resource.Definition[detailItem]{
		Key: "items", Title: "Items", Concurrency: resource.Concurrency{LastWriteWins: true},
		Fields: []resource.Field{
			fields.Text("name", "Name", fields.HideOnIndex(), fields.DisplayUsing(func(row detailItem) string {
				return "Product: " + row.Name
			})),
			fields.Text("alias", "Alias"),
			fields.Boolean("active", "Active"),
			fields.Text("title", "Title"),
			fields.Select("status", "Status", []resource.Choice{{Value: "on", Label: "Active"}}),
			fields.RichText("body", "Body"),
			fields.Text("note", "Note", fields.HideOnDetail(), fields.DisplayUsing(func(row detailItem) string {
				hiddenCalls++
				return row.Note
			})),
			{Key: "secret", Kind: resource.Text, Update: true},
			fields.File("photo", "Photo", resource.Upload{MaxBytes: 1024, MediaTypes: []string{"image/jpeg"}}),
		},
	}, laravelmodel.Options[detailItem]{
		Scope: func(_ context.Context, q *model.Builder[detailItem]) *model.Builder[detailItem] { return q },
		Authorize: func(_ context.Context, op resource.Operation, row *detailItem) error {
			if op != resource.List || row != nil {
				t.Fatalf("unexpected policy call: %s, %+v", op, row)
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	detail, err := source.ReadRecord(ctx, item.ID)
	want := map[string]any{
		"name": "Product: Lamp", "status": "Active", "body": "Overview", "alias": nil, "active": false, "title": "formatted",
	}
	if err != nil || detail.ID != item.ID || !reflect.DeepEqual(detail.Values, want) {
		t.Fatalf("detail = %+v, %v", detail, err)
	}
	if hiddenCalls != 0 {
		t.Errorf("called the index-only formatter %d times", hiddenCalls)
	}
	for id, wantErr := range map[string]error{
		"abc-1": resource.ErrNotFound, "missing": resource.ErrNotFound, "": resource.ErrInvalidQuery,
	} {
		if _, err := source.ReadRecord(ctx, id); !errors.Is(err, wantErr) {
			t.Errorf("read %q: got %v, want %v", id, err, wantErr)
		}
		if _, err := source.FocusedRecord(ctx, id); !errors.Is(err, wantErr) {
			t.Errorf("web preview %q: got %v, want %v", id, err, wantErr)
		}
	}
}

func TestRecordDetailInvalidPostgresUUIDPreservesTransaction(t *testing.T) {
	t.Parallel()
	ctx, id := postgresTeamFixture(t)
	source, err := laravelmodel.Compile(resource.Definition[initialTeam]{
		Key: "teams", Title: "Teams", Fields: []resource.Field{fields.Boolean("active", "Active")},
	}, laravelmodel.Options[initialTeam]{
		Scope:     func(_ context.Context, q *model.Builder[initialTeam]) *model.Builder[initialTeam] { return q },
		Authorize: func(context.Context, resource.Operation, *initialTeam) error { return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	check := func(ctx context.Context) error {
		if _, err := source.ReadRecord(ctx, "not-a-uuid"); !errors.Is(err, resource.ErrInvalidQuery) {
			t.Errorf("invalid detail ID: %v", err)
		}
		if _, err := source.FocusedRecord(ctx, "not-a-uuid"); !errors.Is(err, resource.ErrInvalidQuery) {
			t.Errorf("invalid web preview ID: %v", err)
		}
		row, err := source.ReadRecord(ctx, id)
		active, _ := row.Values["active"].(bool)
		if err == nil && (row.ID != id || !active) {
			t.Errorf("valid detail after invalid UUID: %+v", row)
		}
		return err
	}
	if err := check(ctx); err != nil {
		t.Fatal(err)
	}
	if err := db.Transaction(ctx, check); err != nil {
		t.Fatal(err)
	}
}
