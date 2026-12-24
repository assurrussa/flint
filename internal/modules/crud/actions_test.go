package crud_test

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	flintaccess "github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type article struct {
	ID       int64
	TeamID   int64
	Name     string
	Active   bool
	Revision int64
}

func TestRowActionAndModelRules(t *testing.T) {
	const path = "/office/articles"
	const publish = path + "/1/actions/publish"
	var denied, disallowWrite bool
	var changes, writes int
	def := flint.Resource[article]{
		Key: "articles", Title: "Articles", Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.Text("title", "Title", fields.Column("name"), fields.Editable(), fields.HideOnIndex()),
			fields.Boolean("active", "Active", fields.Editable(), fields.HideOnDetail()),
			fields.Integer("team_id", "Team", fields.Editable(), fields.HideOnIndex(), fields.HideOnDetail()),
		},
	}
	opts := modelOptions[article]{
		Scope: func(_ context.Context, q *model.Builder[article]) *model.Builder[article] {
			return q.WhereEq("team_id", 1)
		},
		Authorize: func(_ context.Context, op resource.Operation, _ *article) error {
			if op == resource.Delete || op == resource.Update && disallowWrite {
				return resource.ErrForbidden
			}
			return nil
		},
		Actions: []flint.RecordAction[article]{
			flint.Action[article]("publish", "Publish").Labels(map[string]string{"ru": "Опубликовать"}).
				Authorize(func(_ context.Context, row article) error {
					if denied || row.Active {
						return resource.ErrForbidden
					}
					return nil
				}).
				Writes("active").
				Handle(func(context.Context, article) (map[string]any, error) {
					changes++
					return map[string]any{"active": true}, nil
				}),
		},
		ValidateCreate: func(ctx context.Context, row article) (validation.Errors, error) {
			return validation.Validate(ctx, &row, rule.Field(&row.Name, rule.Min(3)))
		},
		ValidateUpdate: func(ctx context.Context, row article) (validation.Errors, error) {
			if row.Name == "Private" {
				return validation.Errors{{Field: "Revision", Messages: []string{"Private model error."}}}, nil
			}
			if row.Active {
				return validation.Validate(ctx, &row, rule.Field(&row.Name, rule.Min(5)))
			}
			return nil, nil
		},
		AfterWrite: func(context.Context, resource.Operation, article) error {
			writes++
			return nil
		},
	}
	client := articleClient(t, flint.Model(withOptions(def, opts)))
	for _, row := range []article{{Name: "Few", TeamID: 1, Revision: 1}, {Name: "Other", TeamID: 2, Revision: 1}} {
		if err := model.Create(client.Context(), &row); err != nil {
			t.Fatal(err)
		}
	}
	client.Get(path).AssertOK().AssertProp("resource.fields.0.hideOnIndex", true).
		AssertProp("resource.fields.1.hideOnDetail", true).
		AssertProp("rows.0.values.title", "Few").AssertPropMissing("rows.0.values.team_id").
		AssertProp("rows.0.recordActions.0.url", publish).AssertProp("recordActions.0.labels.ru", "Опубликовать").
		AssertProp("rows.0.revision", "1").AssertPropMissing("rows.1")
	client.Get(path+"/1/edit").AssertOK().AssertProp("record.values.team_id", "1")
	request := map[string]string{"revision": "1"}
	denied = true
	client.PostJSON(publish, request).AssertStatus(http.StatusForbidden)
	client.Get(path).AssertOK().AssertPropMissing("rows.0.recordActions")
	denied, disallowWrite = false, true
	client.PostJSON(publish, request).AssertStatus(http.StatusForbidden)
	client.Get(path + "/1/edit").AssertStatus(http.StatusForbidden)
	ctx := flint.WithPrincipal(client.Context(), articleEditor())
	panel := flint.From(ctx)
	detail, err := panel.Records().Read(ctx, "articles", "1")
	if err != nil || detail.ID != "1" || len(detail.Values) != 1 || detail.Values["title"] != "Few" {
		t.Fatalf("read-only detail = %+v, %v", detail, err)
	}
	if _, err := panel.Records().ReadForUpdate(ctx, "articles", "1"); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("read-only edit form = %v", err)
	}
	disallowWrite = false
	client.PostJSON(path+"/2/actions/publish", request).AssertStatus(http.StatusNotFound)
	client.PostJSON(path+"/1/actions/unlisted", request).AssertStatus(http.StatusNotFound)
	client.PostJSON(publish, map[string]string{"revision": "0"}).AssertStatus(http.StatusConflict)
	client.PostJSON(publish, map[string]any{"revision": "1", "values": map[string]bool{"active": false}}).
		AssertStatus(http.StatusUnprocessableEntity)
	if changes != 0 || writes != 0 {
		t.Fatal("a rejected request ran a business action")
	}

	client.PostJSON(path, map[string]any{"values": map[string]any{"title": "AB", "team_id": "1"}}).
		AssertStatus(http.StatusUnprocessableEntity).AssertJSONPath("errors.title", "The name field must be at least 3 characters.")
	client.PostJSON(publish, request).AssertStatus(http.StatusUnprocessableEntity).
		AssertJSONPath("errors.title", "The name field must be at least 5 characters.")
	var invalid *resource.ValidationError
	if _, err := panel.Records().RunAction(
		ctx, "articles", "1", "publish", resource.ActionCommand{Revision: "1"},
	); !errors.As(err, &invalid) ||
		invalid.Fields["title"] != "The name field must be at least 5 characters." {
		t.Fatalf("Go action validation differed from HTTP: %v", err)
	}
	client.PatchJSON(path+"/1", map[string]any{"revision": "1", "values": map[string]string{"title": "Private"}}).
		AssertStatus(http.StatusUnprocessableEntity).AssertJSONPath("errors._form", "Check the submitted values.").
		AssertJSONMissingPath("errors.Revision").AssertDontSee("Private model error.")
	if changes != 2 || writes != 0 {
		t.Fatal("a failed rule reached the writer")
	}
	count, err := model.Query[article]().Count(client.Context())
	if err != nil || count != 2 {
		t.Fatalf("failed validation inserted a record: count=%d, err=%v", count, err)
	}
	client.Get(path).AssertOK().AssertProp("rows.0.revision", "1").AssertProp("rows.0.values.title", "Few").
		AssertProp("rows.0.values.active", false)
	client.PatchJSON(path+"/1", map[string]any{"revision": "1", "values": map[string]string{"title": "Ready"}}).AssertOK()
	client.PostJSON(publish, map[string]string{"revision": "2"}).AssertOK().AssertJSONPath("location", path)
	client.Get(path).AssertOK().AssertProp("rows.0.values.active", true).AssertPropMissing("rows.0.recordActions")
	client.PostJSON(publish, map[string]string{"revision": "3"}).AssertStatus(http.StatusForbidden)
	row, err := model.Query[article]().Find(client.Context(), 1)
	if err != nil || !row.Active || row.Revision != 3 || writes != 2 || changes != 3 {
		t.Fatalf("invalid action lifecycle: %+v %v, changes=%d writes=%d", row, err, changes, writes)
	}
	if _, err := panel.Records().RunAction(
		ctx, "articles", "1", "publish", resource.ActionCommand{Revision: "3"},
	); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("Go action did not recheck its policy: %v", err)
	}
}

func TestUnchangedRowActionIsSilent(t *testing.T) {
	const path = "/office/articles"
	def := flint.Resource[article]{
		Key: "articles", Title: "Articles", Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{fields.Boolean("active", "Active", fields.Editable())},
	}
	client := articleClient(t, flint.Model(withOptions(def, modelOptions[article]{
		Scope: func(_ context.Context, q *model.Builder[article]) *model.Builder[article] {
			return q.WhereEq("team_id", 1)
		},
		Authorize: func(context.Context, resource.Operation, *article) error { return nil },
		Actions: []flint.RecordAction[article]{
			flint.Action[article]("publish", "Publish").
				Authorize(func(context.Context, article) error { return nil }).
				Writes("active").
				Handle(func(context.Context, article) (map[string]any, error) {
					return map[string]any{"active": true}, nil
				}),
		},
		AfterWrite: func(context.Context, resource.Operation, article) error {
			t.Fatal("unchanged row action ran its write hook")
			return nil
		},
	})))
	if err := model.Create(client.Context(), &article{Name: "Ready", TeamID: 1, Active: true, Revision: 7}); err != nil {
		t.Fatal(err)
	}
	client.PostJSON(path+"/1/actions/publish", map[string]string{"revision": "7"}).
		AssertOK().AssertJSONPath("location", path).AssertJSONMissingPath("notification")
	client.Get(path).AssertOK().AssertProp("rows.0.revision", "7")
}

func articleEditor() flint.Principal {
	return flint.Principal{Namespace: "staff", Subject: "editor"}
}

func articleClient(t *testing.T, registration flint.Registration) *laraveltest.Client {
	t.Helper()
	return articlePanelClient(t, nil, flint.CRUD(registration))
}

func articlePanelClient(t *testing.T, access *flintaccess.Config, modules ...flint.Module) *laraveltest.Client {
	t.Helper()
	return articlePanelAs(t, articleEditor, access, modules...)
}

func articlePanelAs(
	t *testing.T, viewer func() flint.Principal, access *flintaccess.Config, modules ...flint.Module,
) *laraveltest.Client {
	t.Helper()
	if testing.Short() {
		t.Skip("full suite")
	}
	all := make([]flint.Module, 0, len(modules)+1)
	if access != nil {
		accessCfg := *access
		accessCfg.Headless = true
		all = append(all, flintaccess.Module(accessCfg))
	}
	all = append(all, modules...)
	panel := flint.New(flint.Config{
		BasePath:         "/office",
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) { return viewer(), true, nil },
		Authorize: func(_ context.Context, actor flint.Principal) error {
			if actor != viewer() {
				return resource.ErrForbidden
			}
			return nil
		},
	}, all...)
	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{panel}, Drivers: []db.Driver{sqlite.Driver},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "articles.sqlite")}))
	if err := schema.Create(client.Context(), "articles", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("team_id")
		table.String("name")
		table.Boolean("active")
		table.BigInteger("revision")
	}); err != nil {
		t.Fatal(err)
	}
	return client
}
