package main_test

import (
	"context"
	"crypto/rand"
	"net/http"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/bootstrap"
	"github.com/assurrussa/flint/examples/starter/posts"
)

func TestPersonalPostsOptOut(t *testing.T) {
	env := databaseEnv(t, "sqlite", "memory").With(map[string]string{
		"APP_BASE_PATH": t.TempDir(), "FLINT_INDEPENDENT_AUTH": "true", "FLINT_DEMO_MESSAGES": "false",
	})
	t.Run("enabled by default", func(t *testing.T) {
		app := laraveltest.New(t, bootstrap.Options(env))
		app.Command("route:list").AssertSuccessful().AssertOutputContains("admin/posts")
		app.Command("migrate --force").AssertSuccessful()
		if err := posts.Create(app.Context(), "writer", posts.Content{Title: "Draft", Body: "Keep this text"}); err != nil {
			t.Fatal(err)
		}
	})
	for _, key := range []string{"FLINT_DEMO_POSTS", "FLINT_ACCESS", "FLINT_INDEPENDENT_AUTH"} {
		t.Run(key, func(t *testing.T) {
			app := laraveltest.New(t, bootstrap.Options(env.With(map[string]string{key: "false"})))
			app.Command("migrate --force").AssertSuccessful()
			app.Command("route:list").AssertSuccessful().AssertOutputMissing("admin/posts")
			app.AssertDatabaseHas("personal_posts", db.Values{"author": "writer", "body": "Keep this text"})
		})
	}
}

type postAccess struct{ snapshot flint.AccessSnapshot }

func (s postAccess) Load(context.Context) (flint.AccessSnapshot, error) {
	return s.snapshot, nil
}

func postsPanel(t *testing.T, dialect string) *laraveltest.Client {
	t.Helper()
	options := databaseOptions(t, dialect)
	// Keep authors separate across repeated runs on the shared starter fixture.
	team := rand.Text()
	principal := func(name string) flint.Principal { return flint.Principal{Namespace: "staff", Subject: team + name} }
	author, other, viewer, denied := principal("author"), principal("other"), principal("viewer"), principal("denied")
	editor, colleague, chooser, creator := principal("editor"), principal("colleague"), principal("chooser"), principal("creator")
	source := postAccess{flint.AccessSnapshot{
		Generation: 1, Members: []flint.Principal{author, other, viewer, denied, editor, colleague, chooser, creator},
		Roles: []flint.AccessRole{
			{ID: "chooser", Name: "Choose tags", Permissions: []string{"posts.tags.view", "posts.tags.attach", "posts.tags.detach"}},
			{ID: "creator", Name: "Create tags", Permissions: []string{"posts.tags.view", "posts.tags.create"}},
			{ID: "reader", Name: "Reader", Permissions: []string{"posts.view"}},
			{ID: "writer", Name: "Writer", Permissions: []string{
				"posts.view", "posts.create", "posts.update", "posts.delete", "posts.restore",
			}},
		},
		Assignments: []flint.AccessAssignment{
			{Principal: editor, RoleID: "writer"},
			{Principal: editor, RoleID: "chooser"},
			{Principal: editor, RoleID: "creator"},
			{Principal: colleague, RoleID: "writer"},
			{Principal: colleague, RoleID: "chooser"},
			{Principal: colleague, RoleID: "creator"},
			{Principal: chooser, RoleID: "writer"},
			{Principal: chooser, RoleID: "chooser"},
			{Principal: creator, RoleID: "writer"},
			{Principal: creator, RoleID: "creator"},
			{Principal: viewer, RoleID: "reader"},
			{Principal: author, RoleID: "writer"},
			{Principal: other, RoleID: "writer"},
		},
	}}
	panel := flint.New(flint.Config{
		BasePath: "/office",
		ResolvePrincipal: func(r *web.Request) (flint.Principal, bool, error) {
			name := r.Header.Get("X-Test-Viewer")
			return principal(name), name != "", nil
		},
	}, flint.Access(flint.AccessConfig{Headless: true, Source: source}), flint.Sidebar(), flint.Breadcrumbs(), bootstrap.Posts())
	replaceStarterPanel(t, &options, panel)
	// RefreshDatabase caches the first module set for this URL in the test binary.
	app := laraveltest.New(t, options)
	app.Command("migrate --force").AssertSuccessful()
	if err := panel.Access().Start(app.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	ctx, cancel := context.WithTimeout(app.Context(), 3*time.Second)
	defer cancel()
	if err := panel.Access().WaitReady(ctx); err != nil {
		t.Fatal(err)
	}
	return app
}

func TestPersonalPostsWithoutCRUD(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres", "mysql"} {
		t.Run(dialect, func(t *testing.T) {
			const list = "/office/posts"
			app := postsPanel(t, dialect)
			author := app.WithHeader("X-Test-Viewer", "author")
			viewer := app.WithHeader("X-Test-Viewer", "viewer")
			other := app.WithHeader("X-Test-Viewer", "other")
			denied := app.WithHeader("X-Test-Viewer", "denied")
			denied.Get("/office").AssertOK().AssertDontSee(list)
			denied.Get(list).AssertForbidden()
			viewer.Get(list).AssertOK().AssertInertia("Flint/Grid").AssertPropCount("grid.links", 1).
				AssertProp("grid.links.0.url", list+"?trash=1")
			viewer.Get(list + "/create").AssertForbidden()
			viewer.PostJSON(list, struct{}{}).AssertForbidden()

			author.Get("/admin/posts").AssertNotFound()
			author.Get(list).AssertOK().AssertInertia("Flint/Grid").AssertProp("navigation.1.url", list).
				AssertPropMissing("navigation.2").AssertPropMissing("resource").AssertPropCount("grid.rows", 0).
				AssertProp("grid.links.0.url", list+"/create")
			author.Get(list+"/create").AssertOK().AssertInertia("Flint/Form").AssertProp("form.url", list).
				AssertProp("form.method", http.MethodPost).AssertProp("form.back.url", list).AssertProp("activeUrl", list)
			author.PostJSON(list, map[string]string{"title": "", "body": "Text"}).
				AssertStatus(http.StatusUnprocessableEntity).AssertInvalid("title")
			author.PostJSON(list, map[string]string{"title": "My draft", "body": "Text"}).AssertNoContent()
			index := author.Get(list).AssertOK().AssertProp("grid.rows.0.values.title", "My draft").
				AssertPropCount("grid.rows.0.actions", 2)
			post := list + "/" + index.Prop[string]("grid.rows.0.id")
			index.AssertProp("grid.rows.0.actions.0.url", post+"/edit").AssertProp("grid.rows.0.actions.1.url", post).
				AssertProp("grid.rows.0.actions.1.method", http.MethodDelete).AssertProp("grid.rows.0.actions.1.body.revision", "1")
			author.Get(post+"/edit").AssertOK().AssertInertia("Flint/Form").AssertProp("form.url", post).
				AssertProp("form.method", http.MethodPatch).AssertProp("form.values.revision", "1").
				AssertProp("form.values.body", "Text").AssertProp("form.back.url", list)
			update := map[string]string{"title": "Updated", "body": "New content", "revision": "1"}
			viewer.Get(post + "/edit").AssertForbidden()
			viewer.PatchJSON(post, update).AssertForbidden()
			viewer.DeleteJSON(post, map[string]string{"revision": "1"}).AssertForbidden()
			other.Get(list).AssertOK().AssertPropCount("grid.rows", 0)
			other.Get(post + "/edit").AssertNotFound()
			other.PatchJSON(post, update).AssertNotFound()
			other.DeleteJSON(post, map[string]string{"revision": "1"}).AssertNotFound()

			author.PatchJSON(post, update).AssertNoContent()
			author.PatchJSON(post, update).AssertStatus(http.StatusConflict)
			author.DeleteJSON(post, map[string]string{"revision": "2"}).AssertNoContent()
			author.Get(list).AssertOK().AssertPropCount("grid.rows", 0)
			author.Get(post + "/edit").AssertNotFound()
			author.Get(list+"?trash=1").AssertOK().AssertProp("grid.rows.0.values.title", "Updated").
				AssertProp("grid.rows.0.actions.0.url", post+"/restore").AssertProp("grid.rows.0.actions.0.body.revision", "3")
			other.Get(list+"?trash=1").AssertOK().AssertPropCount("grid.rows", 0)
			restore := map[string]string{"revision": "3"}
			viewer.PostJSON(post+"/restore", restore).AssertForbidden()
			other.PostJSON(post+"/restore", restore).AssertNotFound()
			author.PostJSON(post+"/restore", restore).AssertNoContent()
			author.Get(post+"/edit").AssertOK().AssertProp("form.values.body", "New content").AssertProp("form.values.revision", "4")
		})
	}
}
