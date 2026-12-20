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
Start with one authorized GET and one column. Put the following functions
in your application's `office` package.

<!-- source: testdata/docs/office/posts.go | func Report | func postGrid -->
```go
func Report(canRead func(*web.Request) error) flint.Module {
    return flint.Module{
        ID: "office.posts",
        Routes: flint.Routes{
            flint.GetGrid("/posts", func(r *web.Request) *web.Response {
                return flint.RenderGrid(r, postGrid())
            }).Menu("posts", "Posts").Policy(canRead),
        },
    }
}

func postGrid() flint.Grid {
    return flint.Grid{
        Columns: []flint.GridColumn{{Key: "title", Label: "Title"}},
        Rows: []flint.GridRow{
            {ID: "42", Values: map[string]any{"title": "A weekend by the coast"}},
        },
    }
}
```

Append `office.Report(canRead)` to your existing modules before calling
`flint.New`. Supply `canRead(*web.Request) error` from your application.
Return `resource.ErrForbidden` to deny the request.

```go
modules = append(modules, office.Report(canRead))
panel := flint.New(cfg, modules...)
```

Open `/admin/posts` or the same path under your panel prefix. You should
see **A weekend by the coast** in the **Title** column. Replace the sample
row with the results of your authorized query. No create route, write
handler or frontend build is needed here.

## Add a create form

For a writable page, change the registration from `office.Report(canRead)`
to `office.Posts(create, canPublish)`. Both use the same path. Keep just
one active. Reuse `postGrid` and add the link to the
[creation form](forms.md#show-a-form-from-go).

<!-- source: testdata/docs/office/posts.go | func index -->
```go
func index(r *web.Request) *web.Response {
    grid := postGrid()
    grid.Links = []flint.GridAction{{Key: "new", Label: "New post", Path: "/posts/create"}}
    return flint.RenderGrid(r, grid)
}
```

The full [posts module](../testdata/docs/office/posts.go) below gives
the same team permission to list and create. It includes a
[dashboard widget and search provider](dashboard.md).
Leave out the last two fields until you need those features.

<!-- source: testdata/docs/office/posts.go | func Posts -->
```go
func Posts(create web.Handler, canPublish func(*web.Request) error) flint.Module {
    return flint.Module{
        ID: "office.posts",
        Routes: flint.Prefix("/posts",
            flint.GetGrid("/", index).Menu("posts", "Posts").Icon("document"),
            flint.GetForm("/create", newPost).Child("posts", "posts.new", "New post"),
            flint.Post("/", create),
        ).Policy(canPublish),
        Widgets:         postWidgets(canPublish),
        SearchProviders: []flint.SearchProvider{postSearch(canPublish)},
    }
}
```

The new `create` handler is a Laravel Go `web.Handler`. Check authorization
on the write before saving. If readers and editors differ, use separate
route policies and omit the link for readers. For a working example with
storage, see [My posts](standalone-forms.md).

<details lang="ru">
<summary>Как вывести таблицу без CRUD</summary>

Объявите маршрут через `flint.GetGrid`. В обработчике выберите доступные записи, задайте
столбцы и строки и верните `flint.RenderGrid(r, grid)`. Пагинацию и фильтры можно
подключать по мере необходимости.

</details>

## Choose columns and rows

`Grid.Title` defaults to the current destination. Every column needs a
unique key and a label. Each row needs a unique nonempty string ID and
a values map. Use a decimal string for database IDs to avoid rounding in
the browser. Empty lists display `EmptyLabel` or a localized default.
Set `Description` for a short note under the title, such as who owns
the operations in an audit log.

Both clients show a dash for missing values and translate booleans to
Yes or No. For a time, pass an RFC 3339 value or a Go `time.Time`. Set
`Format: "datetime"` on the column for a local date and time, or use
`Format: "timestamp"` to include seconds. Leave the format empty for a
string you already formatted in the application.

Only declared column keys are projected from `Values`. A nested value
under a visible key is still public. Select display values explicitly and
apply the reader's scope before pagination.

### Choose fields for narrow screens

In the current branch, set `SummaryFields` on a standalone grid to show
the most useful values first. For a report with twelve columns, keep
three visible and put the other nine under **Show details**.

```go
grid.SummaryFields = []string{"number", "customer", "total"}
```

Use distinct keys from `grid.Columns` in display order. An omitted or empty
selection shows all declared columns, as before. Sorting and actions work
in either layout. **Table** switches back to the full table. Exclude sensitive
fields from `Columns` and the query. A collapsed field is still readable.
For a model resource use `resource.GridPresentation.SummaryFields`.

## Search, filter and sort rows

Start with a plain grid and add the controls your query supports. The
grid and a [resource index](datagrid.md) share the same toolbar and URL
conventions. A URL like `/office/posts?filter.search=harbour&sort=-title`
means “look for harbour and order by title descending”.

[See a filtered list on React](standalone-grid-filters-react.png) or
[open the mobile filters on Vue](standalone-grid-filters-vue.png).

| Control | Declaration | Value read by the handler |
| --- | --- | --- |
| Search | `Searchable: true` | `grid.Query.Search` from `filter.search` |
| Text or choice filter | `Filters: []form.Field{form.Text("team", "Team")}` | `grid.Query.Filters["team"]` from `filter.team` |
| Sort | `Sortable: true` on a column | `grid.Query.Sort` and `grid.Query.Desc` from `sort` |
| Rows per page | `PageSizes: []int{20, 50, 100}` | `grid.Query.PageSize` from `perPage`, defaulting to 20 |

Call `grid.ReadQuery(r, "/posts")` on a grid created for this request.
It reads the standard parameters, checks that the controls exist and
rejects invalid choices, positions and page sizes. Handle the error in
your HTTP handler. Include fixed application parameters in the second
argument, for example `"/posts?trash=1"`. Unrelated request parameters
stay out of the generated links.

You can instead set `grid.Query` to an approved `datagrid.Query` from
your own request type. Keep `PageURL` panel-relative. In either case the
application decides how to apply the selection. Map public keys to known
columns and add a unique tie-breaker before paginating. Use
[`KeepQuery`](routing.md#generate-urls) to preserve these keys on the way
to the editor and back.

## Page a Laravel query

The [starter index](../examples/starter/bootstrap/posts.go) scopes posts
by authenticated author and trash state. It requests a page from
`github.com/assurrussa/flint/datagrid/laravel`, imported as `gridmodel`,
and passes the resulting `Navigation` directly to the grid.

<!-- source: examples/starter/bootstrap/posts.go | func postIndex -->
```go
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
    trash := r.URL.Query().Get("trash") == "1"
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
        grid.Links = []flint.GridAction{{Key: "active", Label: postsTitle, Icon: "back", Path: postsPath}}
    } else {
        if flint.Can(r, createPost) {
            grid.Links = append(grid.Links, flint.To(r, newPage).Action("new", newPostTitle))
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

<!-- source: examples/starter/bootstrap/posts.go | func postQuery -->
```go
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
```

For a simple previous/next pair, set `Previous` and `Next` directly. For
numbered pages, set `Navigation` to the paginator result. The client follows
one same-list recovery link when a successful action empties the page.
If that read fails, the saved operation stays locked until a fresh read.
An empty page opened directly offers a link back to the results.
Set `Query.Strategy` to `datagrid.Simple` or `datagrid.Cursor` before
`ReadQuery` when the application uses those strategies. See
[pagination strategies](datagrid.md) for cursor ordering requirements.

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

<details lang="ru">
<summary>Как показать иконки редактирования и корзины в строке</summary>

В `flint.GridAction` укажите ключ `edit` или `delete` и понятную подпись `Label`. Для
другого действия укажите `Icon`, а второстепенные действия перенесите в меню с помощью
`Overflow: true`. Сервер выбирает кнопки для каждой строки и заново проверяет право при
запросе.

</details>
