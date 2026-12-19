# Standalone forms

Use `flint.RenderForm` to collect values for an existing application
command. The embedded page handles input, submission, validation messages,
unsaved changes and the return link. You supply a GET handler and an
authorized route for the write. No CRUD registration is required.

## Show a form from Go

Import `net/http`, `go.laravel.com/web`, `github.com/assurrussa/flint`
and `github.com/assurrussa/flint/form` in the host's page file.

<!-- source: testdata/docs/office/posts.go | func newPost -->
```go
func newPost(r *web.Request) *web.Response {
    return flint.RenderForm(r, http.MethodPost, "/posts", form.Form{
        Fields: []form.Field{
            form.Text("title", "Title"),
            form.Textarea("body", "Body"),
        },
        Submit:  "Create post",
        Success: "Post created.",
    })
}
```

Register the form under the list page in the [posts module](grids.md#render-the-first-row).
`Child` gives it a title and an authorized return link. A direct GET
displays the form. Only POST invokes the application command.

```go
routes := flint.Prefix("/posts",
    flint.GetGrid("/", index).Menu("posts", "Posts"),
    flint.GetForm("/create", newPost).Child("posts", "posts.new", "New post"),
    flint.Post("/", create),
).Policy(canPublish)
```

If the list has a broader audience, assign each route its own policy.
Check the creation form and its submission separately. See [My posts](standalone-forms.md)
for independent permissions.

## Choose controls

The `form` package is independent of the panel. Describe fields in display
order. A field key starts with an ASCII letter and continues with letters,
digits, underscores or hyphens. Field keys must be unique.

| Constructor | Value | Default |
| --- | --- | --- |
| `form.Text("title", "Title")` | String | Empty string |
| `form.Textarea("body", "Body")` | String | Empty string |
| `form.Checkbox("featured", "Featured")` | Boolean | `false` |
| `form.Select("status", "Status", choices...)` | String | Empty string |

For a select, provide at least one choice. Use a unique value and a visible
label for each option. The client keeps a retired stored value visible
until the user replaces it. Validate allowed choices on the server.

```go
status := form.Select("status", "Status",
    form.Choice{Value: "draft", Label: "Draft"},
    form.Choice{Value: "review", Label: "In review"},
)
```

`Form.Prepare` checks the description and fills missing values on a copy.
`RenderForm` calls it for you. A standalone component can use the prepared
description without the panel. Rules for submitted data belong to the
[Laravel request](requests.md).

## Edit a saved record

Load the record with the viewer's scope. A PATCH or PUT form needs a
panel-relative target, an ordered field list and a **flat** map of
initial values. The [starter editor](../examples/starter/bootstrap/posts.go)
keeps `revision` in the map as a decimal string. Its text fields share the
same declaration as the create form. The [named route](routing.md#generate-urls)
`flint.Patch("/{id}", h.Update).Name(updatePost)` supplies both the method
and the path inside the `/posts` group.

<!-- source: examples/starter/bootstrap/posts.go | func postFields | func editPost -->
```go
func postFields() []form.Field {
    return []form.Field{form.Text(postTitleKey, "Title"), form.Textarea("body", "Body")}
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
    return flint.To(r, updatePost, id).RenderForm(form.Form{
        Fields: postFields(), Submit: "Save changes", Success: "Post saved.",
        Values: map[string]any{
            postTitleKey: post.Title, "body": post.Body, starterRevisionColumn: strconv.FormatInt(post.Revision, 10),
        },
    })
}
```

In this example, `posts.Find` checks active records for the current
author. `starterRevisionColumn` is `"revision"`. Extra values are visible
to the browser and are sent back. Treat them as untrusted input. Keep
credentials and server-side identity information out of this map.

## Handle the submission

The form accepts POST, PUT and PATCH. Use a [grid action](grids.md#offer-row-actions)
for a delete. A write to `/posts` under `/office` sends JSON to
`/office/posts`. Receive the ordinary `*web.Request` and call your use case.

<!-- source: examples/starter/posts/handlers.go | func (h Handlers) Create -->
```go
func (h Handlers) Create(r *web.Request) *web.Response {
    input, err := r.Validate[CreateRequest]()
    if err != nil {
        return web.Fail(err)
    }
    return respond(Create(r.Context(), h.author(r), Content(input)))
}
```

A successful JSON response or 204/205 returns to the authorized parent
when available. The optional `Success` message is temporary. The form
rejects a redirect. A Laravel 422 response supplies field errors and keeps
the draft. An error for an invisible key appears in the summary. On 409,
reload the current record before attempting a new edit.

If the write succeeded but a host guard or network error interrupted the
return visit, the form [confirms the save](standalone-saved-form-react.png)
and offers **Continue**. This
retries only the GET. The original submission stays disabled.

See [the complete validation and DTOs](requests.md) or
[use the React or Vue controls directly](components.md).
