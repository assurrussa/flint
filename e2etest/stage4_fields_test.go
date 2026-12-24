package e2etest_test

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

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/form"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type stage4LineItem struct {
	Name string `json:"name"`
	Qty  string `json:"qty"`
}

type stage4Article struct {
	ID       int64                      `db:"id,pk"`
	Status   string                     `db:"status"`
	Accent   string                     `db:"accent"`
	Body     string                     `db:"body"`
	Snippet  string                     `db:"snippet"`
	Meta     db.JSON[map[string]string] `db:"meta"`
	Tags     db.JSON[[]string]          `db:"tags"`
	Items    db.JSON[[]stage4LineItem]  `db:"items"`
	ExtraMsg string                     `db:"extra_msg"`
}

func (stage4Article) TableName() string { return "stage4_articles" }

func openStage4DB(t *testing.T) *db.DB {
	t.Helper()
	conn, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(t.TempDir(), "stage4.sqlite")}, sqlite.Driver)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	_, err = conn.Exec(t.Context(), `CREATE TABLE stage4_articles (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		status TEXT NOT NULL DEFAULT '',
		accent TEXT NOT NULL DEFAULT '',
		body TEXT NOT NULL DEFAULT '',
		snippet TEXT NOT NULL DEFAULT '',
		meta TEXT NOT NULL DEFAULT '{}',
		tags TEXT NOT NULL DEFAULT '[]',
		items TEXT NOT NULL DEFAULT '[]',
		extra_msg TEXT NOT NULL DEFAULT ''
	)`)
	if err != nil {
		t.Fatalf("create table: %v", err)
	}
	return conn
}

func rawMutation(t *testing.T, values map[string]any) resource.Mutation {
	t.Helper()
	encoded := make(map[string]json.RawMessage, len(values))
	for k, v := range values {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("marshal %s: %v", k, err)
		}
		encoded[k] = b
	}
	return resource.Mutation{Values: encoded}
}

func TestStage4FieldsWhenAndWhereIn(t *testing.T) {
	t.Parallel()

	conn := openStage4DB(t)
	ctx := conn.Context(t.Context())
	statuses := []resource.Choice{
		{Value: "draft", Label: "Draft"},
		{Value: "review", Label: "Review"},
		{Value: "published", Label: "Published"},
	}

	compiled, err := laravelmodel.Compile(resource.Definition[stage4Article]{
		Key:         "articles",
		Title:       "Articles",
		Concurrency: flint.LastWriteWins(),
		Fields: []resource.Field{
			fields.Integer("id", "ID"),
			fields.Select("status", "Status", statuses, fields.Editable(), fields.Required(), fields.FilterMultiSelect()),
			fields.Color("accent", "Accent", fields.Editable()),
			fields.Markdown("body", "Body", fields.Editable()),
			fields.Code("snippet", "Snippet", fields.Editable(), fields.CodeLanguage("go"), fields.CodeRows(6)),
			fields.KeyValue("meta", "Metadata", fields.Editable(), fields.MaxPairs(3), fields.KeyValueLimits(16, 64)),
			fields.Tags(
				"tags", "Tags", fields.Editable(), fields.MaxItems(4), fields.MaxTagLength(20),
				fields.TagSuggestions("go", "laravel"),
			),
			fields.JSONRepeater[stage4LineItem]("items", "Items", []resource.Field{
				fields.Text("name", "Name", fields.Required(), fields.MaxLength(32, fields.StrictLimit)),
				fields.Text("qty", "Qty"),
			}, fields.Editable(), fields.MaxItems(3), fields.RepeaterReorderable()),
			fields.Text("extra_msg", "Extra note", fields.Editable()),
		},
		Presentation: resource.Presentation{
			Rules: map[string]resource.FieldRules{
				"extra_msg": {
					VisibleWhen:  resource.In("status", "review", "published"),
					RequiredWhen: resource.All(resource.NotEqual("status", "draft"), resource.NotEmpty("accent")),
				},
			},
		},
	}, laravelmodel.Options[stage4Article]{
		Connection: conn,
		Scope:      crud.AllRows[stage4Article],
		Authorize:  func(context.Context, resource.Operation, *stage4Article) error { return nil },
		Filters: []crud.Option[stage4Article]{
			crud.WithFilters(crud.In(
				"status_in", "Status in", statuses,
				func(q *model.Builder[stage4Article], vals []string) *model.Builder[stage4Article] {
					return q.WhereIn("status", vals)
				},
			)),
		},
	})
	if err != nil {
		t.Fatalf("compile resource: %v", err)
	}

	// Invalid hex color must fail validation.
	if _, err := compiled.Create(ctx, rawMutation(t, map[string]any{"status": "draft", "accent": "not-a-color"})); err == nil {
		t.Fatal("expected invalid hex color to be rejected")
	}

	// RequiredWhen using NotEqual + NotEmpty must reject missing extra_msg when status=review and accent is set.
	if _, err := compiled.Create(ctx, rawMutation(t, map[string]any{"status": "review", "accent": "#1D56B5"})); err == nil {
		t.Fatal("expected RequiredWhen(NotEqual + NotEmpty) to reject empty extra_msg")
	}

	// Valid creation with all 6 new field kinds.
	created, err := compiled.Create(ctx, rawMutation(t, map[string]any{
		"status":    "review",
		"accent":    "#1D56B5",
		"body":      "# Hello\n\n**Flint**",
		"snippet":   "package main\nfunc main() {}",
		"meta":      map[string]string{"env": "prod", "region": "eu"},
		"tags":      []string{"go", "go", "admin"},
		"items":     []map[string]any{{"name": "Widget", "qty": "2"}},
		"extra_msg": "Ready for review",
	}))
	if err != nil {
		t.Fatalf("create valid record: %v", err)
	}
	if created.Values["accent"] != "#1d56b5" {
		t.Fatalf("accent = %#v, want normalized #1d56b5", created.Values["accent"])
	}

	// Create a second draft record to test multi-value WhereIn filter.
	if _, err := compiled.Create(ctx, rawMutation(t, map[string]any{"status": "draft", "accent": "#000000"})); err != nil {
		t.Fatalf("create draft: %v", err)
	}

	// Filter via fields.FilterMultiSelect() (status=draft,review).
	list, err := compiled.List(ctx, resource.Query{
		Page:    1,
		Filters: map[string]string{"status": "draft,review"},
	})
	if err != nil {
		t.Fatalf("list multi-select status: %v", err)
	}
	if len(list.Records) != 2 {
		t.Fatalf("got %d rows for status=draft,review, want 2", len(list.Records))
	}

	// Filter via crud.In scope (status_in=review).
	filtered, err := compiled.List(ctx, resource.Query{
		Page:    1,
		Filters: map[string]string{"status_in": "review"},
	})
	if err != nil {
		t.Fatalf("list crud.In: %v", err)
	}
	if len(filtered.Records) != 1 {
		t.Fatalf("got %d rows for status_in=review, want 1", len(filtered.Records))
	}

	// Invalid choice in crud.In must fail with ErrInvalidQuery.
	if _, err := compiled.List(ctx, resource.Query{
		Page:    1,
		Filters: map[string]string{"status_in": "unknown"},
	}); err == nil {
		t.Fatal("expected unknown crud.In choice to fail")
	}

	// Verify KeyValue max pairs validation.
	if _, err := compiled.Create(ctx, rawMutation(t, map[string]any{
		"status": "draft",
		"meta":   map[string]string{"a": "1", "b": "2", "c": "3", "d": "4"},
	})); err == nil {
		t.Fatal("expected MaxPairs violation to fail")
	}

	// Verify JSONRepeater required subfield validation.
	if _, err := compiled.Create(ctx, rawMutation(t, map[string]any{
		"status": "draft",
		"items":  []map[string]any{{"name": "", "qty": "1"}},
	})); err == nil {
		t.Fatal("expected missing required JSONRepeater subfield to fail")
	}

	// Verify JSONRepeater rejects null rows and strips undeclared keys (mass-assignment protection).
	if _, err := compiled.Create(ctx, resource.Mutation{
		Values: map[string]json.RawMessage{
			"status": json.RawMessage(`"draft"`),
			"items":  json.RawMessage(`[null]`),
		},
	}); err == nil {
		t.Fatal("expected null JSONRepeater row to fail")
	}
	sanitized, err := compiled.Create(ctx, rawMutation(t, map[string]any{
		"status": "draft",
		"items":  []map[string]any{{"name": "Bolt", "qty": "4", "injected": "nope"}},
	}))
	if err != nil {
		t.Fatalf("create sanitized repeater: %v", err)
	}
	rawItems, err := json.Marshal(sanitized.Values["items"])
	if err != nil {
		t.Fatalf("marshal sanitized items: %v", err)
	}
	if string(rawItems) == "" || string(rawItems) != `[{"name":"Bolt","qty":"4"}]` {
		t.Fatalf("unexpected sanitized repeater payload: %s", string(rawItems))
	}

	// Verify KeyValue rejects duplicate trimmed keys.
	if _, err := compiled.Create(ctx, resource.Mutation{
		Values: map[string]json.RawMessage{
			"status": json.RawMessage(`"draft"`),
			"meta":   json.RawMessage(`{"env":"prod"," env ":"staging"}`),
		},
	}); err == nil {
		t.Fatal("expected duplicate trimmed KeyValue keys to fail")
	}
}

func TestStage4SnapshotConcurrencyAndIconValidation(t *testing.T) {
	t.Parallel()

	conn := openStage4DB(t)
	app := laraveltest.New(t, appearanceAppOptions(t, flint.New(panelConfig()), "s4_snap_"))
	ctx := conn.Context(app.Context())
	compiled, err := laravelmodel.Compile(resource.Definition[stage4Article]{
		Key:         "articles",
		Title:       "Articles",
		Concurrency: flint.SnapshotConcurrency(),
		Fields: []resource.Field{
			fields.Integer("id", "ID"),
			fields.Text("status", "Status", fields.Editable(), fields.Required()),
			fields.KeyValue("meta", "Metadata", fields.Editable()),
			fields.JSONRepeater[stage4LineItem]("items", "Items", []resource.Field{
				fields.Text("name", "Name", fields.Required()),
				fields.Text("qty", "Qty"),
			}, fields.Editable()),
		},
	}, laravelmodel.Options[stage4Article]{
		Connection: conn,
		Scope:      crud.AllRows[stage4Article],
		Authorize:  func(context.Context, resource.Operation, *stage4Article) error { return nil },
	})
	if err != nil {
		t.Fatalf("compile snapshot resource: %v", err)
	}

	created, err := compiled.Create(ctx, rawMutation(t, map[string]any{
		"status": "draft",
		"meta":   map[string]string{"env": "dev"},
		"items":  []map[string]any{{"name": "A", "qty": "1"}},
	}))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	firstForm, err := compiled.Form(ctx, created.ID, resource.Update)
	if err != nil {
		t.Fatalf("form: %v", err)
	}
	// First update mutates KeyValue metadata.
	if _, err := compiled.UpdateWithOutcome(ctx, created.ID, resource.Mutation{
		Snapshot: firstForm.Snapshot,
		Values:   map[string]json.RawMessage{"meta": json.RawMessage(`{"env":"prod"}`)},
	}); err != nil {
		t.Fatalf("first snapshot update: %v", err)
	}
	// Reusing the stale snapshot must produce ConflictError.
	var conflict *resource.ConflictError
	_, err = compiled.UpdateWithOutcome(ctx, created.ID, resource.Mutation{
		Snapshot: firstForm.Snapshot,
		Values:   map[string]json.RawMessage{"status": json.RawMessage(`"published"`)},
	})
	if !errors.As(err, &conflict) {
		t.Fatalf("expected ConflictError after KeyValue change, got %v", err)
	}

	// Config.Icons must reject invalid SVG paths and viewBox strings at startup.
	badCfg := panelConfig()
	badCfg.Icons = map[string]flint.IconSpec{
		"evil": {ViewBox: "0 0 24 24", Paths: []string{`<script>alert(1)</script>`}},
	}
	badPanel := flint.New(badCfg)
	if _, err := laravel.New(laravel.Options{Packages: []laravel.Package{badPanel}}); err == nil {
		t.Fatal("expected invalid Config.Icons SVG path to fail validation")
	}
}

func TestStage4StandaloneFormNewKinds(t *testing.T) {
	t.Parallel()

	prepared, err := form.Form{
		Title:  "Settings",
		Submit: "Save",
		Fields: []form.Field{
			form.Date("launch_date", "Launch date"),
			form.DateTime("scheduled_at", "Scheduled at"),
			form.Color("brand_color", "Brand color").Default("#1d56b5"),
			form.KeyValue("headers", "Headers").Default(map[string]string{"X-Env": "prod"}),
			form.Tags("labels", "Labels").Default([]string{"v1"}),
		},
	}.Prepare()
	if err != nil {
		t.Fatalf("form.Prepare: %v", err)
	}
	if prepared.Values["brand_color"] != "#1d56b5" {
		t.Fatalf("brand_color = %#v, want #1d56b5", prepared.Values["brand_color"])
	}
	_ = flint.Model[stage4Article]
}
