# Standalone grids

Use `flint.RenderGrid` to display a standalone DataGrid from a Go handler
without registering CRUD. You choose the data source and the actions
available to each viewer. The embedded React and Vue clients display the
same columns and controls.

| Goal | Start with |
| --- | --- |
| Display rows returned by a service in the panel | `flint.RenderGrid` |
| Page a Laravel model query | [`datagrid/laravel.ReadPage`](#page-a-laravel-query) |
| Render a table in your own frontend | [DataGrid SDK component](components.md) |
| Generate standard model operations | [Resource registration](installation.md#add-products-to-the-same-panel) |

## Render the first row

Import `github.com/assurrussa/flint` and `go.laravel.com/web`.
Here the sample data consists of a single draft. Replace the row with
the output of your own authorized query.

<!-- source: testdata/docs/office/posts.go | func index -->
```go
func index(r *web.Request) *web.Response {
    return flint.RenderGrid(r, flint.Grid{
        Columns: []flint.GridColumn{{Key: "title", Label: "Title"}},
        Links:   []flint.GridAction{{Key: "new", Label: "New post", Path: "/posts/create"}},
        Rows: []flint.GridRow{
            {ID: "42", Values: map[string]any{"title": "A weekend by the coast"}},
        },
    })
}
```

Register the page with `Renders(flint.GridPage)`. This module gives everyone
with the publishing policy both list and create access. Supply an ordinary
Laravel Go `create` handler and a `canPublish` function from your app.

<!-- source: testdata/docs/office/posts.go | func Posts -->
```go
func Posts(create web.Handler, canPublish func(*web.Request) error) flint.Module {
    return flint.Module{
        ID: "office.posts",
        Routes: flint.Prefix("/posts",
            flint.Get("/", index).Renders(flint.GridPage).Menu("posts", "Posts").Icon("document"),
            flint.Get("/create", newPost).Renders(flint.FormPage).Child("posts", "posts.new", "New post"),
            flint.Post("/", create),
        ).Policy(canPublish),
        Widgets:         postWidgets(canPublish),
        SearchProviders: []flint.SearchProvider{postSearch(canPublish)},
    }
}
```

The [complete module](../testdata/docs/office/posts.go) also includes
[the form](forms.md) and [dashboard and search](dashboard.md). Register it
in `flint.Shell(office.Posts(create, canPublish))`. Open `/admin/posts` and
follow **New post**. The example uses a static row to demonstrate rendering.
For writes that change the rows see [My posts](standalone-forms.md).

## Choose columns and rows

`Grid.Title` defaults to the current destination. Every column needs a
unique key and a label. Each row needs a unique nonempty string ID and
a values map. Use a decimal string for database IDs to avoid rounding in
the browser. Empty lists display `EmptyLabel` or a localized default.

Only declared column keys are projected from `Values`. A nested value
under a visible key is still public. Select display values explicitly and
apply the reader's scope before pagination.

## Page a Laravel query

The [starter index](../examples/starter/bootstrap/posts.go) scopes posts
by authenticated author and trash state. It requests a page from
`github.com/assurrussa/flint/datagrid/laravel`, imported as `gridmodel`,
and builds the next and previous links from the result. Keep the query
parameters when changing pages. Set the path relative to the panel mount.

<!-- source: examples/starter/bootstrap/posts.go | func postIndex -->
```go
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
```

The starter defines `postsPath` as `"/posts"`, `postTitleKey` as `"title"`
and the permission keys in the same file. `postAuthor` derives a storage
key from the signed-in principal. Pass your own [scoped query](native-scopes.md)
if your application also partitions records by tenant.

## Offer row actions

Use the `edit`, `delete` and `restore` action keys for the standard row
icons. Keep each label for screen readers and the overflow menu. The
[posts example](standalone-forms.md) uses the saved revision
for both delete and restore. Only the server may decide which actions
to include. The receiving handler must check the target again.

<!-- source: examples/starter/bootstrap/posts.go | func postRow -->
```go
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
```

| Setting | Behavior |
| --- | --- |
| `Links` | Navigation beside the page title. Supply a local path without a method. |
| `Actions` with no method | Navigate to a panel page. Built-in keys such as `edit` select an icon. |
| `Actions` with a write method | Send the string map in `Body` as JSON via POST, PUT, PATCH or DELETE. Refresh on success. |
| `Confirm` and `Success` | Ask before sending a write and display a message after success. |
| `Icon` and `Overflow` | Choose a known icon or move a row action to the menu. Keep a descriptive label for accessibility. |
| `Previous` and `Next` | Panel-relative paths including the current filter query. An empty string removes the corresponding link. |

Use `/posts/42/edit` even if `BasePath` is `/office`. Supply URLs without
a scheme, host, fragment or path traversal. Flint applies the prefix.
In read-only views write actions are omitted.

If the server confirms a row action but the next read fails or is
cancelled, [**Refresh list**](standalone-saved-grid-vue.png) reads the
latest rows and permissions.
Write buttons stay disabled until a fresh page arrives.

Read [DataGrid](datagrid.md) for custom sources, layout, sorting, filters
and the model-backed list. See [standalone forms](forms.md) for the editor.
