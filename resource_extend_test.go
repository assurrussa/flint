package flint_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/validation"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type extendItem struct {
	ID       int64  `db:"id,pk,auto"`
	Name     string `db:"name"`
	Category string `db:"category"`
	Status   string `db:"status"`
	Tag      string `db:"tag"`
	Revision int64  `db:"revision"`
}

func (extendItem) TableName() string { return "extend_items" }

type wrongExtendItem struct {
	ID int64 `db:"id,pk,auto"`
}

func (wrongExtendItem) TableName() string { return "extend_items" }

const extendItemsDDL = `CREATE TABLE extend_items (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	category TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'draft',
	tag TEXT NOT NULL DEFAULT '',
	revision INTEGER NOT NULL DEFAULT 1
)`

func extendRawValues(t *testing.T, values map[string]any) map[string]json.RawMessage {
	t.Helper()
	out := make(map[string]json.RawMessage, len(values))
	for k, v := range values {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("marshal %s: %v", k, err)
		}
		out[k] = raw
	}
	return out
}

func newExtendTestApp(t *testing.T, panel *flint.Panel) *laraveltest.Client {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_ENV":        "testing",
			"APP_KEY":        crypt.GenerateKey(crypt.AES256CBC),
			"DATABASE_URL":   "sqlite:" + filepath.Join(t.TempDir(), "extend.sqlite"),
			"SESSION_DRIVER": "memory",
		}),
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{panel},
	})
	if _, err := db.Exec(client.Context(), extendItemsDDL); err != nil {
		t.Fatalf("create extend_items table: %v", err)
	}
	return client
}

func baseExtendRegistration(
	afterLog *[]string,
	baseAuth func(context.Context, resource.Operation, *extendItem) error,
) flint.Registration {
	if baseAuth == nil {
		baseAuth = func(context.Context, resource.Operation, *extendItem) error { return nil }
	}
	return flint.Model(flint.Resource[extendItem]{
		Key:         "items",
		Title:       "Items",
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.Integer("id", "ID", fields.Sortable()),
			fields.Text("name", "Name", fields.Editable(), fields.Required()),
			fields.Text("category", "Category", fields.Editable()),
			fields.Text("status", "Status", fields.Editable()),
		},
		Presentation: resource.Presentation{
			Tabs: []resource.FormTab{
				{
					Key:    "main",
					Title:  "Main",
					Fields: []string{"name"},
					Sections: []resource.FormSection{
						{Key: "meta", Title: "Meta", Fields: []string{"category"}},
					},
				},
			},
		},
	}, flint.ModelOptions[extendItem]{
		Scope: func(_ context.Context, q *model.Builder[extendItem]) *model.Builder[extendItem] {
			// Deliberate OR predicate to verify NarrowScope wraps both sides in AND groups.
			return q.WhereEq("category", "books").OrWhereEq("category", "music")
		},
		Authorize: baseAuth,
		ValidateCreate: func(_ context.Context, item extendItem) (validation.Errors, error) {
			if item.Name == "bad" {
				return validation.Errors{{Field: "name", Messages: []string{"base name rejected"}}}, nil
			}
			return nil, nil
		},
		AfterWrite: func(_ context.Context, op resource.Operation, item extendItem) error {
			if afterLog != nil {
				*afterLog = append(*afterLog, "base:"+string(op)+":"+item.Name)
			}
			return nil
		},
	})
}

func TestExtendResourceAddsCapabilitiesAndChainsHooks(t *testing.T) {
	var afterLog []string
	base := baseExtendRegistration(&afterLog, nil)

	patchMod := flint.Module{
		ID: "ext.items",
		ResourcePatches: []flint.ResourcePatch{
			flint.ExtendResource("items", func(ext *flint.ResourceExtension[extendItem]) {
				ext.Fields = []flint.Field{
					fields.Text("tag", "Tag", fields.Editable()),
				}
				ext.Filters = []crud.Option[extendItem]{
					crud.WithFilters(crud.Exact[extendItem]("tag")),
				}
				ext.Actions = []flint.RecordAction[extendItem]{
					flint.Action[extendItem]("publish", "Publish").
						Authorize(func(_ context.Context, row extendItem) error {
							if row.Status == "published" {
								return resource.ErrForbidden
							}
							return nil
						}).
						Writes("status").
						Handle(func(context.Context, extendItem) (map[string]any, error) {
							return map[string]any{"status": "published"}, nil
						}),
				}
				ext.AddTabs = []resource.FormTab{
					{Key: "extra", Title: "Extra", Fields: []string{"status"}},
				}
				ext.AddSections = map[string][]resource.FormSection{
					"main": {{Key: "tagging", Title: "Tagging", Fields: []string{"tag"}}},
				}
				ext.ValidateCreate = func(_ context.Context, item extendItem) (validation.Errors, error) {
					if item.Tag == "forbidden-tag" {
						return validation.Errors{{Field: "tag", Messages: []string{"extension tag rejected"}}}, nil
					}
					return nil, nil
				}
				ext.AfterWrite = func(_ context.Context, op resource.Operation, item extendItem) error {
					afterLog = append(afterLog, "ext:"+string(op)+":"+item.Name)
					return nil
				}
			}),
		},
	}

	panel := flint.New(panelConfig(), flint.CRUD(base), patchMod)
	client := newExtendTestApp(t, panel)

	ctx := flint.WithPrincipal(client.Context(), flint.Principal{Namespace: "test", Subject: "operator"})

	// Merged ValidateCreate errors from both base and extension.
	_, err := panel.Records().Create(ctx, "items", resource.Mutation{
		Values: extendRawValues(t, map[string]any{
			"name": "bad", "category": "books", "status": "draft", "tag": "forbidden-tag",
		}),
	})
	var verr *resource.ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("CreateRecord error = %v, want *resource.ValidationError", err)
	}
	if verr.Fields["name"] == "" || verr.Fields["tag"] == "" {
		t.Fatalf("merged validation fields = %#v, want both name and tag errors", verr.Fields)
	}

	// Valid creation runs base AfterWrite then extension AfterWrite.
	created, err := panel.Records().Create(ctx, "items", resource.Mutation{
		Values: extendRawValues(t, map[string]any{
			"name": "Novel", "category": "books", "status": "draft", "tag": "featured",
		}),
	})
	if err != nil {
		t.Fatalf("CreateRecord valid failed: %v", err)
	}
	if created.Values["tag"] != "featured" {
		t.Fatalf("created tag = %#v, want featured", created.Values["tag"])
	}
	wantLog := []string{"base:create:Novel", "ext:create:Novel"}
	if !slices.Equal(afterLog, wantLog) {
		t.Fatalf("afterLog = %#v, want %#v", afterLog, wantLog)
	}

	// List page exposes extended field, filter, and layout tabs/sections.
	client.Get("/admin/items").AssertOK().AssertInertia("Flint/Resources/Index").
		AssertSee(`"key":"tag"`).AssertSee(`"key":"extra"`).AssertSee(`"key":"tagging"`)
	client.Get("/admin/items?filter.tag=featured").AssertOK().AssertSee("Novel")
	client.Get("/admin/items?filter.tag=other").AssertOK().AssertDontSee("Novel")

	// Extended Action is visible on the created record.
	rows, err := panel.Records().List(ctx, "items", resource.Query{})
	if err != nil || len(rows.Records) != 1 {
		t.Fatalf("ListRecords = %v (err=%v), want 1 record", len(rows.Records), err)
	}
	if len(rows.Records[0].RecordActions) != 1 || rows.Records[0].RecordActions[0].Key != "publish" {
		t.Fatalf("row actions = %#v, want publish", rows.Records[0].RecordActions)
	}

	// Verify base registration was not mutated when reused without patchMod.
	plainPanel := flint.New(panelConfig(), flint.CRUD(base))
	plainClient := newExtendTestApp(t, plainPanel)
	plainClient.Get("/admin/items").AssertOK().AssertDontSee(`"key":"tag"`)
}

func TestExtendResourceFailClosedNarrowScopeAndAuthorizeAdd(t *testing.T) {
	var denyBase, denyExt bool
	base := baseExtendRegistration(nil, func(_ context.Context, op resource.Operation, _ *extendItem) error {
		if denyBase && op == resource.Update {
			return resource.ErrForbidden
		}
		return nil
	})

	patchMod := flint.Module{
		ID: "ext.security",
		ResourcePatches: []flint.ResourcePatch{
			flint.ExtendResource("items", func(ext *flint.ResourceExtension[extendItem]) {
				ext.NarrowScope = func(_ context.Context, q *model.Builder[extendItem]) *model.Builder[extendItem] {
					// Even with an OR inside NarrowScope, rows outside base Scope ("games") must stay hidden!
					return q.WhereEq("status", "published").OrWhereEq("category", "games")
				}
				ext.AuthorizeAdd = func(_ context.Context, op resource.Operation, _ *extendItem) error {
					if denyExt && op == resource.Delete {
						return resource.ErrForbidden
					}
					return nil
				}
			}),
		},
	}

	panel := flint.New(panelConfig(), flint.CRUD(base), patchMod)
	client := newExtendTestApp(t, panel)

	seed := []extendItem{
		{Name: "Book Published", Category: "books", Status: "published"},
		{Name: "Book Draft", Category: "books", Status: "draft"},
		{Name: "Music Published", Category: "music", Status: "published"},
		{Name: "Music Draft", Category: "music", Status: "draft"},
		{Name: "Games Published", Category: "games", Status: "published"},
		{Name: "Games Draft", Category: "games", Status: "draft"},
	}
	for _, row := range seed {
		if _, err := db.Exec(
			client.Context(),
			`INSERT INTO extend_items (name, category, status, revision) VALUES (?, ?, ?, 1)`,
			row.Name, row.Category, row.Status,
		); err != nil {
			t.Fatalf("seed insert failed: %v", err)
		}
	}

	ctx := flint.WithPrincipal(client.Context(), flint.Principal{Namespace: "test", Subject: "operator"})
	list, err := panel.Records().List(ctx, "items", resource.Query{})
	if err != nil {
		t.Fatalf("ListRecords failed: %v", err)
	}
	names := make([]string, 0, len(list.Records))
	for _, rec := range list.Records {
		name, ok := rec.Values["name"].(string)
		if !ok {
			t.Fatalf("record name = %#v, want string", rec.Values["name"])
		}
		names = append(names, name)
	}
	slices.Sort(names)
	want := []string{"Book Published", "Music Published"}
	if !slices.Equal(names, want) {
		t.Fatalf("visible rows = %#v, want %#v (NarrowScope must never widen base OR scope)", names, want)
	}

	// Base denies Update even though extension allows -> must fail closed.
	denyBase = true
	_, err = panel.Records().Update(ctx, "items", list.Records[0].ID, resource.UpdateCommand{
		Revision: "1", Values: map[string]any{"name": "Changed"},
	})
	if !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("UpdateRecord when base denies = %v, want ErrForbidden", err)
	}
	denyBase = false

	// Extension denies Delete even though base allows -> must fail closed.
	denyExt = true
	err = panel.Records().Delete(ctx, "items", list.Records[0].ID, "1")
	if !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("DeleteRecord when extension denies = %v, want ErrForbidden", err)
	}
}

func TestExtendResourceRequiresBaseAccess(t *testing.T) {
	allow := func(context.Context, resource.Operation, *extendItem) error { return nil }
	all := func(_ context.Context, q *model.Builder[extendItem]) *model.Builder[extendItem] { return q }
	ext := flint.Module{
		ID: "ext.access",
		ResourcePatches: []flint.ResourcePatch{
			flint.ExtendResource("items", func(e *flint.ResourceExtension[extendItem]) {
				e.NarrowScope = all
				e.AuthorizeAdd = allow
			}),
		},
	}
	for name, opts := range map[string]flint.ModelOptions[extendItem]{
		"missing scope":  {Scope: crud.ModelScope[extendItem](nil), Authorize: allow},
		"missing policy": {Scope: all},
	} {
		t.Run(name, func(t *testing.T) {
			base := flint.Model(flint.Resource[extendItem]{
				Key: "items", Title: "Items", Fields: []flint.Field{fields.Text("name", "Name")},
			}, opts)
			assertStartupError(t, flint.New(panelConfig(), flint.CRUD(base), ext), "requires a scope and authorization policy")
		})
	}
}

func TestExtendResourceNilScopeResult(t *testing.T) {
	all := func(_ context.Context, q *model.Builder[extendItem]) *model.Builder[extendItem] { return q }
	none := func(context.Context, *model.Builder[extendItem]) *model.Builder[extendItem] { return nil }
	for _, tc := range []struct {
		name         string
		base, narrow func(context.Context, *model.Builder[extendItem]) *model.Builder[extendItem]
	}{
		{"plain scope", none, nil},
		{"base scope", none, all},
		{"narrow scope", all, none},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := flint.Model(flint.Resource[extendItem]{
				Key: "items", Title: "Items", Concurrency: flint.Concurrency{RevisionColumn: "revision"},
				Fields: []flint.Field{fields.Text("name", "Name", fields.Editable())},
			}, flint.ModelOptions[extendItem]{
				Scope: tc.base, Authorize: func(context.Context, resource.Operation, *extendItem) error { return nil },
			})
			panel := flint.New(panelConfig(), flint.CRUD(base), flint.Module{
				ID: "ext.access",
				ResourcePatches: []flint.ResourcePatch{
					flint.ExtendResource("items", func(e *flint.ResourceExtension[extendItem]) { e.NarrowScope = tc.narrow }),
				},
			})
			client := newExtendTestApp(t, panel)
			ctx := flint.WithPrincipal(client.Context(), flint.Principal{Namespace: "test", Subject: "operator"})
			if _, err := db.Exec(ctx, "INSERT INTO extend_items (id, name) VALUES (1, 'private')"); err != nil {
				t.Fatal(err)
			}
			list, err := panel.Records().List(ctx, "items", resource.Query{})
			if err != nil || list.Total != 0 || len(list.Records) != 0 {
				t.Fatalf("ListRecords = %+v, %v", list, err)
			}
			_, err = panel.Records().Update(ctx, "items", "1", resource.UpdateCommand{
				Revision: "1", Values: map[string]any{"name": "Changed"},
			})
			if !errors.Is(err, resource.ErrNotFound) {
				t.Fatalf("UpdateRecord = %v, want ErrNotFound", err)
			}
		})
	}
}

func TestExtendResourceOrderingAndStartupValidation(t *testing.T) {
	var order []string
	base := baseExtendRegistration(nil, nil)

	// Module "z.first" has no Requires; "a.second" requires "z.first" -> z.first MUST apply before a.second.
	first := flint.Module{
		ID: "z.first",
		ResourcePatches: []flint.ResourcePatch{
			flint.ExtendResource("items", func(ext *flint.ResourceExtension[extendItem]) {
				ext.AfterWrite = func(context.Context, resource.Operation, extendItem) error {
					order = append(order, "z.first")
					return nil
				}
			}),
		},
	}
	second := flint.Module{
		ID:       "a.second",
		Requires: []string{"z.first"},
		ResourcePatches: []flint.ResourcePatch{
			flint.ExtendResource("items", func(ext *flint.ResourceExtension[extendItem]) {
				ext.AfterWrite = func(context.Context, resource.Operation, extendItem) error {
					order = append(order, "a.second")
					return nil
				}
			}),
		},
	}
	optionalAbsent := flint.Module{
		ID: "ext.optional",
		ResourcePatches: []flint.ResourcePatch{
			flint.ExtendResource("nonexistent", func(*flint.ResourceExtension[extendItem]) {}).Optional(),
		},
	}

	panel := flint.New(panelConfig(), flint.CRUD(base), second, first, optionalAbsent)
	client := newExtendTestApp(t, panel)
	ctx := flint.WithPrincipal(client.Context(), flint.Principal{Namespace: "test", Subject: "operator"})
	if _, err := panel.Records().Create(ctx, "items", resource.Mutation{
		Values: extendRawValues(t, map[string]any{
			"name": "Ordered", "category": "books", "status": "draft",
		}),
	}); err != nil {
		t.Fatalf("CreateRecord failed: %v", err)
	}
	if !slices.Equal(order, []string{"z.first", "a.second"}) {
		t.Fatalf("patch order = %#v, want [z.first a.second]", order)
	}

	// Unknown target without Optional fails startup.
	assertStartupError(t, flint.New(panelConfig(), flint.CRUD(base), flint.Module{
		ID: "ext.unknown",
		ResourcePatches: []flint.ResourcePatch{
			flint.ExtendResource("missing", func(*flint.ResourceExtension[extendItem]) {}),
		},
	}), `unknown resource "missing"`)

	// Type mismatch fails startup EVEN WITH Optional().
	assertStartupError(t, flint.New(panelConfig(), flint.CRUD(base), flint.Module{
		ID: "ext.mismatch",
		ResourcePatches: []flint.ResourcePatch{
			flint.ExtendResource("items", func(*flint.ResourceExtension[wrongExtendItem]) {}).Optional(),
		},
	}), "does not match")

	// Duplicate field key fails startup.
	assertStartupError(t, flint.New(panelConfig(), flint.CRUD(base), flint.Module{
		ID: "ext.dup",
		ResourcePatches: []flint.ResourcePatch{
			flint.ExtendResource("items", func(ext *flint.ResourceExtension[extendItem]) {
				ext.Fields = []flint.Field{fields.Text("name", "Duplicate")}
			}),
		},
	}), "name")

	// Unknown tab in AddSections fails startup.
	assertStartupError(t, flint.New(panelConfig(), flint.CRUD(base), flint.Module{
		ID: "ext.badtab",
		ResourcePatches: []flint.ResourcePatch{
			flint.ExtendResource("items", func(ext *flint.ResourceExtension[extendItem]) {
				ext.AddSections = map[string][]resource.FormSection{
					"missing-tab": {{Title: "Oops", Fields: []string{"status"}}},
				}
			}),
		},
	}), `unknown tab "missing-tab"`)

	// Unknown section/tab in AppendFields fails startup.
	assertStartupError(t, flint.New(panelConfig(), flint.CRUD(base), flint.Module{
		ID: "ext.badsec",
		ResourcePatches: []flint.ResourcePatch{
			flint.ExtendResource("items", func(ext *flint.ResourceExtension[extendItem]) {
				ext.AppendFields = map[string][]string{"missing-sec": {"status"}}
			}),
		},
	}), `unknown tab or section "missing-sec"`)
}
