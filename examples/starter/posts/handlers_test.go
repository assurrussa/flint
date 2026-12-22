package posts_test

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/examples/starter/posts"
)

// React, Vue and the bare Laravel router submit the same request bodies.
type requests struct {
	Invalid map[string]string `json:"invalid"`
	Saved   map[string]string `json:"saved"`
	Stale   map[string]string `json:"stale"`
}

func draftRequests(t *testing.T) requests {
	t.Helper()
	var data requests
	raw, err := os.ReadFile("testdata/drafts.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	return data
}

// Exercise the same handlers on a bare Laravel router without installing a panel.
func host(t *testing.T, author *string) *laraveltest.Client {
	t.Helper()
	h := posts.Handlers{Author: func(*web.Request) string { return *author }}
	app := laraveltest.New(t, laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_ENV": "testing", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "APP_URL": "http://127.0.0.1",
			"DATABASE_URL": "sqlite::memory:", "SESSION_DRIVER": "memory",
		}),
		Drivers:    []db.Driver{sqlite.Driver},
		Migrations: []db.Migration{posts.Migration(), posts.SummaryMigration()},
		Routes: laravel.Routes{Web: func(router *routing.Router, _ *config.Config) {
			router.Post("/posts", h.Create)
			router.Patch("/posts/{id}", h.Update)
			router.Delete("/posts/{id}", h.Delete)
			router.Post("/posts/{id}/restore", h.Restore)
		}},
	})
	app.Command("migrate --force").AssertSuccessful()
	return app
}

func TestPostRequestsUseLaravelValidation(t *testing.T) {
	author := "alice"
	app := host(t, &author)
	app.PostJSON("/posts", draftRequests(t).Invalid).AssertStatus(http.StatusUnprocessableEntity).AssertInvalid("body")
	app.PostJSON("/posts", map[string]string{"title": " ", "body": ""}).
		AssertStatus(http.StatusUnprocessableEntity).AssertInvalid("title", "body")
	app.PostJSON("/posts", map[string]string{"title": strings.Repeat("x", 256), "body": strings.Repeat("x", 10001)}).
		AssertInvalid("title", "body")
	app.PatchJSON("/posts/1", struct{}{}).AssertStatus(http.StatusUnprocessableEntity).AssertInvalid("title", "body", "revision")
	app.PatchJSON("/posts/1", map[string]string{"title": "", "revision": "0"}).AssertInvalid("title", "body", "revision")
	app.DeleteJSON("/posts/1", map[string]string{"revision": "oops"}).AssertInvalid("revision")
	app.PostJSON("/posts/1/restore", struct{}{}).AssertInvalid("revision")
	app.AssertDatabaseEmpty("personal_posts")
}

func TestSummaryLengthAndLegacyPatch(t *testing.T) {
	author := "alice"
	app := host(t, &author)
	full := strings.Repeat("☀🌱", posts.SummaryLimit/2)
	input := map[string]string{"title": "Title", "body": "Body", "summary": full + "я"}
	app.PostJSON("/posts", input).AssertInvalid("summary")
	input["summary"] = full
	app.PostJSON("/posts", input).AssertNoContent()
	delete(input, "summary")
	input["revision"] = "1"
	app.PatchJSON("/posts/1", input).AssertNoContent()
	app.AssertDatabaseHas("personal_posts", db.Values{"revision": 2, "summary": full})
	input["revision"], input["summary"] = "2", ""
	app.PatchJSON("/posts/1", input).AssertNoContent()
	app.AssertDatabaseHas("personal_posts", db.Values{"revision": 3, "summary": ""})
}

func TestPostLifecycleWithoutPanel(t *testing.T) {
	author := ""
	app := host(t, &author)
	create := map[string]string{"title": "Hello", "body": "First draft", "author": "eve", "revision": "30"}
	app.PostJSON("/posts", create).AssertForbidden()
	author = "alice"
	app.PostJSON("/posts", create).AssertNoContent()
	app.AssertDatabaseHas("personal_posts", db.Values{"id": 1, "author": "alice", "revision": 1})

	update := map[string]string{"title": "Updated", "body": "Edited", "revision": "1", "author": "eve"}
	author = "bob"
	app.PatchJSON("/posts/1", update).AssertNotFound()
	app.DeleteJSON("/posts/1", map[string]string{"revision": "1"}).AssertNotFound()
	author = "alice"
	app.PatchJSON("/posts/1", update).AssertNoContent()
	app.PatchJSON("/posts/1", update).AssertStatus(http.StatusConflict)
	app.DeleteJSON("/posts/1", map[string]string{"revision": "1"}).AssertStatus(http.StatusConflict)
	app.DeleteJSON("/posts/1", map[string]string{"revision": "2"}).AssertNoContent()
	if _, err := posts.Find(app.Context(), author, 1); !db.IsNotFound(err) {
		t.Fatalf("found trashed post: %v", err)
	}
	update["revision"] = "3"
	app.PatchJSON("/posts/1", update).AssertStatus(http.StatusConflict)

	author = "bob"
	app.PostJSON("/posts/1/restore", map[string]string{"revision": "3"}).AssertNotFound()
	author = "alice"
	app.PostJSON("/posts/1/restore", map[string]string{"revision": "2"}).AssertStatus(http.StatusConflict)
	app.PostJSON("/posts/1/restore", map[string]string{"revision": "3"}).AssertNoContent()
	post, err := posts.Find(app.Context(), author, 1)
	if err != nil || post.Title != "Updated" || post.Body != "Edited" || post.Revision != 4 || post.Author != "alice" {
		t.Fatalf("restored post = %+v, err = %v", post, err)
	}

	drafts := draftRequests(t)
	app.PatchJSON("/posts/1", drafts.Saved).AssertNoContent()
	app.PatchJSON("/posts/1", drafts.Stale).AssertStatus(http.StatusConflict)
	app.AssertDatabaseHas("personal_posts", db.Values{"id": 1, "revision": 5, "body": drafts.Saved["body"]})
}
