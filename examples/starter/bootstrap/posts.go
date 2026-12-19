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
	postsPath      = "/posts"
	postTitleKey   = "title"
	postsTitle     = "My posts"
	newPostTitle   = "New post"
	postTrashTitle = "Trash"
	viewPosts      = "posts.view"
	createPost     = "posts.create"
	updatePost     = "posts.update"
	deletePost     = "posts.delete"
	restorePost    = "posts.restore"
)

// Posts connects ordinary application handlers to the embedded clients.
// This module works in a panel with Access and no CRUD registrations.
func Posts() flint.Module {
	h := posts.Handlers{Author: postAuthor}
	return flint.Module{
		ID:         "starter.posts",
		Migrations: []db.Migration{posts.Migration()},
		Routes: flint.Prefix(postsPath,
			flint.Get("/", postIndex).Can(viewPosts).Renders(flint.GridPage).Menu("posts", postsTitle).Icon(documentIcon),
			flint.Get("/create", newPost).Can(createPost).Renders(flint.FormPage).Child("posts", "posts.new", newPostTitle),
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
	return []form.Field{form.Text(postTitleKey, "Title"), form.Textarea("body", "Body")}
}

func newPost(r *web.Request) *web.Response {
	return flint.RenderForm(r, http.MethodPost, postsPath, form.Form{
		Fields: postFields(), Submit: "Create post", Success: "Post created.",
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
		Fields: postFields(), Submit: "Save changes", Success: "Post saved.",
		Values: map[string]any{
			postTitleKey: post.Title, "body": post.Body, starterRevisionColumn: strconv.FormatInt(post.Revision, 10),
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
		EmptyLabel: "No posts yet.",
		Columns:    []flint.GridColumn{{Key: postTitleKey, Label: "Title"}},
		Previous:   result.Navigation.PreviousURL, Next: result.Navigation.NextURL,
	}
	if trash {
		grid.Title, grid.EmptyLabel = postTrashTitle, "Trash is empty."
		grid.Links = []flint.GridAction{{Key: "active", Label: postsTitle, Icon: "back", Path: postsPath}}
	} else {
		if flint.Can(r, createPost) {
			grid.Links = append(grid.Links, flint.GridAction{Key: "new", Label: newPostTitle, Path: postsPath + "/create"})
		}
		grid.Links = append(grid.Links, flint.GridAction{Key: "trash", Label: postTrashTitle, Path: postsPath + "?trash=1"})
	}
	for _, post := range result.Rows {
		grid.Rows = append(grid.Rows, postRow(r, post))
	}
	return flint.RenderGrid(r, grid)
}

func postRow(r *web.Request, post posts.Post) flint.GridRow {
	id := strconv.FormatInt(post.ID, 10)
	path := postsPath + "/" + id
	version := map[string]string{starterRevisionColumn: strconv.FormatInt(post.Revision, 10)}
	row := flint.GridRow{ID: id, Values: map[string]any{postTitleKey: post.Title}}
	if post.DeletedAt != nil {
		if flint.Can(r, restorePost) {
			row.Actions = []flint.GridAction{{
				Key: "restore", Label: "Restore", Path: path + "/restore", Method: http.MethodPost,
				Body: version, Success: "Post restored.",
			}}
		}
		return row
	}
	if flint.Can(r, updatePost) {
		row.Actions = append(row.Actions, flint.GridAction{Key: "edit", Label: "Edit", Path: path + "/edit"})
	}
	if flint.Can(r, deletePost) {
		row.Actions = append(row.Actions, flint.GridAction{
			Key: "delete", Label: "Move to trash", Path: path, Method: http.MethodDelete,
			Body: version, Confirm: "Move this post to trash?", Success: "Post moved to trash.",
		})
	}
	return row
}
