package main

import (
	"path/filepath"
	"testing"

	"app/models"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	flintreact "github.com/assurrussa/flint-assets/react"
)

func TestPublishPost(t *testing.T) {
	panel := flint.New(flint.Config{ClientFS: flintreact.FS(), Authorize: authorizeStaff}, flint.CRUD(posts(publishPost())))
	app := laraveltest.New(t, laravel.Options{
		Drivers: []db.Driver{sqlite.Driver}, Packages: []laravel.Package{panel},
	}, laraveltest.Env(map[string]string{
		"DATABASE_URL":   "sqlite:" + filepath.Join(t.TempDir(), "posts.sqlite"),
		"SESSION_DRIVER": "memory",
	}))
	for _, query := range []string{
		"CREATE TABLE users (id INTEGER PRIMARY KEY, email_verified_at DATETIME, is_staff BOOLEAN, can_publish BOOLEAN)",
		"INSERT INTO users VALUES (1, CURRENT_TIMESTAMP, true, true), (2, CURRENT_TIMESTAMP, true, false)",
		"CREATE TABLE posts (id INTEGER PRIMARY KEY, title TEXT, published BOOLEAN, revision INTEGER, deleted_at DATETIME)",
		"INSERT INTO posts VALUES (1, 'Draft', false, 2, NULL)",
	} {
		if _, err := db.Exec(app.Context(), query); err != nil {
			t.Fatal(err)
		}
	}

	const publish = "/admin/posts/1/actions/publish"
	request := map[string]any{"revision": "2", "confirmed": true}
	staff := app.ActingAs(&models.User{ID: 2})
	staff.PostJSON(publish, request).AssertForbidden()
	editor := app.ActingAs(&models.User{ID: 1})
	editor.PatchJSON("/admin/posts/1", map[string]any{
		"revision": "2", "values": map[string]any{"published": true},
	}).AssertStatus(422)
	editor.PostJSON(publish, map[string]any{"revision": "1", "confirmed": true}).AssertStatus(409)
	editor.PostJSON(publish, request).AssertOK()
	request["revision"] = "3"
	editor.PostJSON(publish, request).AssertForbidden()
	saved, err := model.Query[models.Post]().On(db.From(app.Context()).Writer()).WhereEq("id", 1).WhereEq("revision", 3).
		WhereEq("published", true).WhereEq("title", "Draft").Exists(app.Context())
	if err != nil || !saved {
		t.Fatalf("expected one publication, got %v, %v", saved, err)
	}
}
