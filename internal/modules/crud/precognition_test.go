package crud_test

import (
	"context"
	"net/http"
	"path/filepath"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func TestPrecognitionSharesRulesWithoutEnteringTheWriteLifecycle(t *testing.T) {
	const path = "/office/articles"
	var hooks int
	var denied bool
	client := articleClient(t, flint.Model(flint.Resource[article]{
		Key: "articles", Title: "Articles", Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.Text("title", "Title", fields.Column("name"), fields.Editable(), fields.Required(), fields.Precognition(rule.Max(10))),
			fields.Boolean("active", "Active", fields.Editable()),
		},
	}, flint.ModelOptions[article]{
		Scope: func(_ context.Context, q *model.Builder[article]) *model.Builder[article] { return q },
		Authorize: func(_ context.Context, op resource.Operation, _ *article) error {
			if denied && op == resource.Update {
				return resource.ErrForbidden
			}
			return nil
		},
		ValidateCreate: func(context.Context, article) (validation.Errors, error) { hooks++; return nil, nil },
		AfterWrite:     func(context.Context, resource.Operation, article) error { hooks++; return nil },
	}))
	client.Get(path+"/create").AssertOK().AssertProp("resource.fields.0.precognitive", true)
	live := client.WithPrecognition()
	const check = path + "?field=title"
	live.PostJSON(check, map[string]string{"value": ""}).AssertStatus(http.StatusUnprocessableEntity)
	live.PostJSON(check, map[string]string{"value": "this is too long"}).AssertStatus(http.StatusUnprocessableEntity)
	live.PostJSON(check, map[string]string{"value": "Draft"}).AssertSuccessfulPrecognition()
	live.PostJSON(path+"?field=active", map[string]bool{"value": true}).AssertStatus(http.StatusNotFound)
	if hooks != 0 {
		t.Fatalf("live validation ran %d write hooks", hooks)
	}
	payload := func(title string) any { return map[string]any{"values": map[string]string{"title": title}} }
	client.PostJSON(path, payload("this is too long")).AssertStatus(http.StatusUnprocessableEntity)
	client.PostJSON(path, payload("Draft")).AssertOK().AssertJSONPath("recordId", "1")
	live.PatchJSON(path+"/1?field=title", map[string]string{"value": "Changed"}).AssertSuccessfulPrecognition()
	live.PatchJSON(path+"/2?field=title", map[string]string{"value": "Missing"}).AssertStatus(http.StatusNotFound)
	denied = true
	live.PatchJSON(path+"/1?field=title", map[string]string{"value": ""}).AssertStatus(http.StatusForbidden)
	denied = false
	client.Get(path+"/1/edit").AssertOK().AssertProp("record.values.title", "Draft")
	if hooks != 2 {
		t.Fatalf("expected one actual validation and one write, got %d hooks", hooks)
	}
}

func TestPrecognitionUsesResourceWriterAfterPanelAuthorization(t *testing.T) {
	business, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(t.TempDir(), "business.sqlite")}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = business.Close() })
	client := articleClient(t, flint.Model(flint.Resource[article]{
		Key: "articles", Title: "Articles", Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.Text("title", "Title", fields.Column("name"), fields.Editable(),
				fields.Precognition(rule.Exists("articles", "name"))),
		},
	}, flint.ModelOptions[article]{
		Connection: business,
		Scope:      func(_ context.Context, q *model.Builder[article]) *model.Builder[article] { return q },
		Authorize: func(ctx context.Context, _ resource.Operation, _ *article) error {
			if db.From(ctx).Pool() == business.Pool() {
				return resource.ErrForbidden
			}
			return nil
		},
	}))
	ctx := business.Context(client.Context())
	for _, query := range []string{
		"CREATE TABLE articles (id INTEGER PRIMARY KEY, name TEXT, team_id INTEGER, active BOOLEAN, revision INTEGER)",
		"INSERT INTO articles VALUES (1, 'Business', 1, true, 1)",
	} {
		if _, err := db.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	live := client.WithPrecognition()
	title := map[string]string{"value": "Business"}
	live.PostJSON("/office/articles?field=title", title).AssertSuccessfulPrecognition()
	live.PatchJSON("/office/articles/1?field=title", title).AssertSuccessfulPrecognition()
	live.PostJSON("/office/articles?field=title", map[string]string{"value": "Missing"}).
		AssertStatus(http.StatusUnprocessableEntity)
}

func TestPrecognitionNeverFallsThroughToOrdinaryMutation(t *testing.T) {
	writes := 0
	save := func(*web.Request) *web.Response { writes++; return web.JSON(true) }
	validate := func(r *web.Request) *web.Response {
		var input struct{ Title string }
		return web.Fail(r.ValidateInto(&input, rule.Field(&input.Title, rule.Required)))
	}
	client := articlePanelClient(t, nil, flint.Module{ID: "example.live", Routes: []flint.Route{
		{Method: http.MethodPost, Path: "/legacy", Handler: save},
		{Method: http.MethodPost, Path: "/new", Handler: save, Precognition: validate},
	}})
	body := map[string]string{"Title": "Example"}
	client.WithPrecognition().PostJSON("/office/legacy", body).AssertStatus(http.StatusMethodNotAllowed)
	client.WithPrecognition().PostJSON("/office/new", body).AssertSuccessfulPrecognition()
	client.PostJSON("/office/new", body).AssertOK()
	if writes != 1 {
		t.Fatalf("got %d writes, expected one", writes)
	}
}
