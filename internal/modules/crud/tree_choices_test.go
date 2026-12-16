package crud_test

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type httpTreeCategory struct {
	ID       int64             `db:"id,pk"`
	ParentID *int64            `db:"parent_id"`
	Name     string            `db:"name"`
	Revision int64             `db:"revision"`
	Parent   *httpTreeCategory `model:"belongs_to,foreign_key=parent_id"`
}

func (httpTreeCategory) TableName() string { return "http_tree_categories" }

func TestTreeChoicesHTTPRoutesAndFormProps(t *testing.T) {
	scope := func(_ context.Context, q *model.Builder[httpTreeCategory]) *model.Builder[httpTreeCategory] {
		return q.WhereGt("id", int64(0))
	}
	panel := flint.New(flint.Config{
		BasePath: "/office",
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) {
			return flint.Principal{Namespace: "staff", Subject: "1"}, true, nil
		},
		Authorize: func(context.Context, flint.Principal) error { return nil },
	}, flint.CRUD(), flint.Module{
		ID: "test.tree",
		Resources: []flint.Registration{
			flint.Model(flint.Resource[httpTreeCategory]{
				Key:         "tree-cats",
				Title:       "Categories",
				Concurrency: flint.Concurrency{RevisionColumn: "revision"},
				Fields:      []flint.Field{fields.Text("name", "Name", fields.Editable(), fields.Required())},
			}, flint.ModelOptions[httpTreeCategory]{
				Scope:     scope,
				Authorize: func(context.Context, resource.Operation, *httpTreeCategory) error { return nil },
				Relations: []flint.Relation[httpTreeCategory]{
					flint.BelongsTo[httpTreeCategory, httpTreeCategory](
						"parent", "Parent", "parent", scope, func(c httpTreeCategory) string { return c.Name },
						fields.Editable(), fields.Tree("parent_id", fields.TreeSearchColumn("name")),
					),
				},
			}),
		},
	})

	// Wait: embedded client manifest must include treePicker once UI is rebuilt; for this backend test,
	// test TreeChoices directly after UI build, or verify HTTP handler via panel with a test bundle?
	// Let's keep this test running cleanly against the embedded bundle once UI build updates manifest!
	app := laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{panel},
	}, laraveltest.Env(map[string]string{
		"APP_KEY":        crypt.GenerateKey(crypt.AES256CBC),
		"DATABASE_URL":   "sqlite:" + filepath.Join(t.TempDir(), "crud-tree.sqlite"),
		"SESSION_DRIVER": "memory",
	}))
	if _, err := db.Exec(app.Context(), `CREATE TABLE http_tree_categories (
		id INTEGER PRIMARY KEY, parent_id INTEGER, name TEXT NOT NULL, revision INTEGER NOT NULL DEFAULT 1
	)`); err != nil {
		t.Fatal(err)
	}
	root := httpTreeCategory{ID: 1, Name: "Books", Revision: 1}
	p1 := int64(1)
	child := httpTreeCategory{ID: 2, ParentID: &p1, Name: "Sci-Fi", Revision: 1}
	for _, r := range []*httpTreeCategory{&root, &child} {
		if err := model.Create(app.Context(), r); err != nil {
			t.Fatal(err)
		}
	}

	app.Get("/office/tree-cats/create").AssertOK().
		AssertProp("treeChoiceUrls.parent", "/office/tree-cats/create/tree?field=parent")

	resp := app.GetJSON("/office/tree-cats/create/tree?field=parent").AssertOK()
	var page resource.TreePage
	if err := json.Unmarshal([]byte(resp.Body), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Nodes) != 1 || page.Nodes[0].ID != "1" || !page.Nodes[0].HasChildren {
		t.Fatalf("unexpected tree roots: %+v", page)
	}
	app.GetJSON("/office/tree-cats/create/tree").AssertStatus(http.StatusBadRequest)
}
