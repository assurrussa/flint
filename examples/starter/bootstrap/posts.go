package bootstrap

import (
	"errors"
	"net/http"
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
	postStateActive = "active"
	postStateTrash  = "trash"
	postsPath       = "/posts"
	postTitleKey    = "title"
	postSummaryKey  = "summary"
	postsTitle      = "My posts"
	newPostTitle    = "New post"
	postTrashTitle  = "Trash"
	editedPost      = "true"
	originalPost    = "false"
	newPage         = "posts.new"
	editPage        = "posts.edit"
	viewPosts       = "posts.view"
	createPost      = "posts.create"
	updatePost      = "posts.update"
	deletePost      = "posts.delete"
	restorePost     = "posts.restore"
)

// Posts connects ordinary application handlers to the embedded clients.
// This module works in a panel with Access and no CRUD registrations.
func Posts() flint.Module {
	h := posts.Handlers{Author: postAuthor, SaveTags: savePostTags}
	return flint.Module{
		ID:          "starter.posts",
		Migrations:  append([]db.Migration{posts.Migration(), posts.SummaryMigration()}, postTagMigrations()...),
		Permissions: []string{attachPostTags, detachPostTags},
		Routes: flint.Prefix(postsPath,
			flint.GetGrid("/", postIndex).Can(viewPosts).Menu("posts", postsTitle).Icon(documentIcon).
				KeepQuery("page", "perPage", "sort", "filter.search", "filter.edited"),
			flint.GetForm("/create", newPost).Name(newPage).Can(createPost).Child("posts", newPage, newPostTitle),
			flint.GetForm("/{id}/edit", editPost).Name(editPage).Can(updatePost).Child("posts", editPage, "Edit post"),
			flint.Get("/tags", searchPostTags).Name(viewPostTags).Can(viewPostTags),
			flint.Post("/tags", createPostTag).Name(createPostTags).Can(createPostTags),
			flint.Post("/{id}/tags", createPostTag).Name(editPostTags).Can(createPostTags),
			flint.Post("/", h.Create).Name(createPost).Can(createPost),
			flint.Patch("/{id}", h.Update).Name(updatePost).Can(updatePost),
			flint.Delete("/{id}", h.Delete).Name(deletePost).Can(deletePost),
			flint.Post("/{id}/restore", h.Restore).Name(restorePost).Can(restorePost),
		),
	}
}

func postAuthor(r *web.Request) string {
	p, ok := flint.PrincipalFrom(r)
	if !ok {
		return ""
	}
	return posts.AuthorKey(p.Namespace, p.Subject)
}

func postFields() []form.Field {
	return []form.Field{
		form.Text(postTitleKey, "Title").MaxLength(255, form.SoftLimit),
		form.Textarea("body", "Body").MaxLength(10000, form.SoftLimit),
		form.Textarea(postSummaryKey, "Post summary").MaxLength(posts.SummaryLimit, form.SoftLimit).
			Placeholder("Write a short introduction").Counter(),
	}
}

func newPost(r *web.Request) *web.Response {
	return renderPostForm(r, flint.To(r, createPost), 0, form.Form{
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
	return renderPostForm(r, flint.To(r, updatePost, id), id, form.Form{
		Fields: postFields(), Submit: "Save changes", Success: "Post saved.",
		Values: map[string]any{
			postTitleKey: post.Title, "body": post.Body, postSummaryKey: post.Summary,
			starterRevisionColumn: strconv.FormatInt(post.Revision, 10),
		},
	})
}

func postIndex(r *web.Request) *web.Response {
	grid := flint.Grid{
		Columns:    []flint.GridColumn{{Key: postTitleKey, Label: "Title", Sortable: true}},
		EmptyLabel: "No posts yet.",
		Searchable: true,
		PageSizes:  []int{20, 50, 100},
		Filters: []form.Field{form.Select("edited", "Edited",
			form.Choice{Value: editedPost, Label: "Yes"},
			form.Choice{Value: originalPost, Label: "No"},
		)},
	}
	trash := r.URL.Query().Get(postStateTrash) == "1"
	list := postsPath
	if trash {
		list += "?trash=1"
	}
	if err := grid.ReadQuery(r, list); err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	result, err := gridmodel.ReadPage(r.Context(), postQuery(postAuthor(r), trash, grid.Query), grid.Query)
	if errors.Is(err, gridmodel.ErrInvalidQuery) {
		return web.Abort(http.StatusBadRequest)
	}
	if err != nil {
		return web.Fail(err)
	}
	grid.Navigation = result.Navigation
	if trash {
		grid.Title, grid.EmptyLabel = postTrashTitle, "Trash is empty."
		grid.Links = []flint.GridAction{{Key: postStateActive, Label: postsTitle, Icon: "back", Path: postsPath}}
	} else {
		if flint.Can(r, createPost) {
			grid.Links = append(grid.Links, flint.To(r, newPage).Action("new", newPostTitle))
		}
		grid.Links = append(grid.Links, flint.GridAction{Key: postStateTrash, Label: postTrashTitle, Path: postsPath + "?trash=1"})
	}
	for _, post := range result.Rows {
		grid.Rows = append(grid.Rows, postRow(r, post))
	}
	return flint.RenderGrid(r, grid)
}

func postQuery(author string, trash bool, q datagrid.Query) *model.Builder[posts.Post] {
	query := model.Query[posts.Post]().WhereEq("author", author)
	if trash {
		query = query.WhereNotNull("deleted_at")
	} else {
		query = query.WhereNull("deleted_at")
	}
	if q.Search != "" {
		query = query.WhereLike(postTitleKey, "%"+q.Search+"%", false)
	}
	switch q.Filters["edited"] {
	case editedPost:
		query = query.WhereGt(starterRevisionColumn, 1)
	case originalPost:
		query = query.WhereEq(starterRevisionColumn, 1)
	}
	if q.Sort == postTitleKey {
		if q.Desc {
			query = query.OrderByDesc(postTitleKey)
		} else {
			query = query.OrderBy(postTitleKey)
		}
	}
	return query.OrderByDesc("id")
}

func postRow(r *web.Request, post posts.Post) flint.GridRow {
	id := strconv.FormatInt(post.ID, 10)
	version := map[string]string{starterRevisionColumn: strconv.FormatInt(post.Revision, 10)}
	row := flint.GridRow{ID: id, Values: map[string]any{postTitleKey: post.Title}}
	if post.DeletedAt != nil {
		if flint.Can(r, restorePost) {
			restore := flint.To(r, restorePost, id).Action("restore", "Restore")
			restore.Body, restore.Success = version, "Post restored."
			row.Actions = []flint.GridAction{restore}
		}
		return row
	}
	if flint.Can(r, updatePost) {
		row.Actions = append(row.Actions, flint.To(r, editPage, id).Action("edit", "Edit"))
	}
	if flint.Can(r, deletePost) {
		remove := flint.To(r, deletePost, id).Action("delete", "Move to trash")
		remove.Body, remove.Confirm, remove.Success = version, "Move this post to trash?", "Post moved to trash."
		row.Actions = append(row.Actions, remove)
	}
	return row
}
