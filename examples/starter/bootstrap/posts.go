package bootstrap

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/datagrid"
	gridmodel "github.com/assurrussa/flint/datagrid/laravel"
	"github.com/assurrussa/flint/examples/starter/posts"
	"github.com/assurrussa/flint/form"
)

const (
	postsPath   = "/posts"
	postTitle   = "title"
	viewPosts   = "posts.view"
	createPost  = "posts.create"
	updatePost  = "posts.update"
	deletePost  = "posts.delete"
	restorePost = "posts.restore"
)

// Posts connects ordinary application handlers to the embedded clients.
// This module works in a panel with Access and no CRUD registrations.
func Posts() flint.Module {
	h := posts.Handlers{Author: postAuthor}
	return flint.Module{
		ID:         "starter.posts",
		Migrations: []db.Migration{posts.Migration()},
		Routes: flint.Prefix(postsPath,
			flint.Get("/", postIndex).Can(viewPosts).Renders(flint.GridPage).Menu("posts", "My posts"),
			flint.Get("/create", newPost).Can(createPost).Renders(flint.FormPage).Child("posts", "posts.new", "New post"),
			flint.Get("/{id}/edit", editPost).Can(updatePost).Renders(flint.FormPage).Child("posts", "posts.edit", "Edit post"),
			flint.Post("/", h.Create).Can(createPost),
			flint.Patch("/{id}", h.Update).Can(updatePost),
			flint.Delete("/{id}", h.Delete).Can(deletePost),
			flint.Post("/{id}/restore", h.Restore).Can(restorePost),
		),
	}
}

func postAuthor(r *web.Request) string {
	p, ok := flint.PrincipalFrom(r)
	if !ok {
		return ""
	}
	sum := sha256.Sum256([]byte(p.Namespace + "\x00" + p.Subject))
	return hex.EncodeToString(sum[:])
}

func postFields() []form.Field {
	return []form.Field{form.Text(postTitle, "Title"), form.Textarea("body", "Body")}
}

func newPost(r *web.Request) *web.Response {
	return flint.RenderForm(r, http.MethodPost, postsPath, form.Form{
		Title: "New post", Fields: postFields(), Submit: "Create post", Success: "Post created.",
	})
}

func editPost(r *web.Request) *web.Response {
	id, err := r.PathInt("id")
	if err != nil {
		return web.Fail(err)
	}
	post, err := posts.Find(r.Context(), postAuthor(r), id)
	if err != nil {
		return web.Fail(err)
	}
	return flint.RenderForm(r, http.MethodPatch, postsPath+"/"+strconv.FormatInt(id, 10), form.Form{
		Title: "Edit post", Fields: postFields(), Submit: "Save changes", Success: "Post saved.",
		Values: map[string]any{
			postTitle: post.Title, "body": post.Body, starterRevisionColumn: strconv.FormatInt(post.Revision, 10),
		},
	})
}

func postIndex(r *web.Request) *web.Response {
	trash := r.URL.Query().Get("trash") == "1"
	query := model.Query[posts.Post]().WhereEq("author", postAuthor(r)).OrderByDesc("id")
	list := &url.URL{Path: postsPath}
	if trash {
		query = query.WhereNotNull("deleted_at")
		list.RawQuery = "trash=1"
	} else {
		query = query.WhereNull("deleted_at")
	}
	page := r.Page(20)
	result, err := gridmodel.ReadPage(r.Context(), query, datagrid.Query{Page: page.Number, PageSize: page.Size, PageURL: list})
	if errors.Is(err, gridmodel.ErrInvalidQuery) {
		return web.Abort(http.StatusBadRequest)
	}
	if err != nil {
		return web.Fail(err)
	}
	grid := flint.Grid{
		Title: "My posts", EmptyLabel: "No posts yet.",
		Columns:  []flint.GridColumn{{Key: postTitle, Label: "Title"}},
		Previous: result.Navigation.PreviousURL, Next: result.Navigation.NextURL,
	}
	can := func(key string) bool { return flint.CheckPermission(r.Context(), key) == nil }
	if trash {
		grid.Title, grid.EmptyLabel = "Trash", "Trash is empty."
		grid.Links = []flint.GridAction{{Key: "active", Label: "My posts", Path: postsPath}}
	} else {
		if can(createPost) {
			grid.Links = append(grid.Links, flint.GridAction{Key: "new", Label: "New post", Path: postsPath + "/create"})
		}
		grid.Links = append(grid.Links, flint.GridAction{Key: "trash", Label: "Trash", Path: postsPath + "?trash=1"})
	}
	for _, post := range result.Rows {
		grid.Rows = append(grid.Rows, postRow(post, can))
	}
	return flint.RenderGrid(r, grid)
}

func postRow(post posts.Post, can func(string) bool) flint.GridRow {
	id := strconv.FormatInt(post.ID, 10)
	path := postsPath + "/" + id
	version := map[string]string{starterRevisionColumn: strconv.FormatInt(post.Revision, 10)}
	row := flint.GridRow{ID: id, Values: map[string]any{postTitle: post.Title}}
	if post.DeletedAt != nil {
		if can(restorePost) {
			row.Actions = []flint.GridAction{{
				Key: "restore", Label: "Restore", Path: path + "/restore", Method: http.MethodPost,
				Body: version, Success: "Post restored.",
			}}
		}
		return row
	}
	if can(updatePost) {
		row.Actions = append(row.Actions, flint.GridAction{Key: "edit", Label: "Edit", Path: path + "/edit"})
	}
	if can(deletePost) {
		row.Actions = append(row.Actions, flint.GridAction{
			Key: "delete", Label: "Move to trash", Path: path, Method: http.MethodDelete,
			Body: version, Confirm: "Move this post to trash?", Success: "Post moved to trash.",
		})
	}
	return row
}
