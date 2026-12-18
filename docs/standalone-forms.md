# Use a grid and a form with your own Laravel handlers

Open **My posts** at `/admin/posts` in the [independent starter](../examples/starter/README.md#edit-your-own-posts).
The starter connects a list and two forms to four Laravel Go handlers.
Both embedded clients include these screens. You can use them without a
Resource, a CRUD module or a frontend build.

Start with [the routes and screens](../examples/starter/bootstrap/posts.go).
The [posts package](../examples/starter/posts) owns the model, migration,
requests, handlers and use cases. Its [HTTP tests](../examples/starter/posts/handlers_test.go)
mount the same handlers on a plain Laravel router.

![My posts with edit and trash actions on Vue](starter-host-posts-vue.png)

## Mount a module

Keep the panel's admission policy. This example also uses [Access](access.md)
for the five named permissions. With the handler `h` and the three GET
functions from the starter, declare the routes together.

```go
routes := flint.Prefix("/posts",
    flint.Get("/", postIndex).Can("posts.view").Renders(flint.GridPage).Menu("posts", "My posts").Icon("document"),
    flint.Get("/create", newPost).Can("posts.create").Renders(flint.FormPage).Child("posts", "posts.new", "New post"),
    flint.Get("/{id}/edit", editPost).Can("posts.update").Renders(flint.FormPage).Child("posts", "posts.edit", "Edit post"),
    flint.Post("/", h.Create).Can("posts.create"),
    flint.Patch("/{id}", h.Update).Can("posts.update"),
    flint.Delete("/{id}", h.Delete).Can("posts.delete"),
    flint.Post("/{id}/restore", h.Restore).Can("posts.restore"),
)
```

Assign the slice to `flint.Module{ID: "posts", Routes: routes}` and put the
module in `flint.New` alongside your other modules. The starter registers
its own migration there too. Run Laravel migrations before opening the list.

- `Prefix` groups paths. A child `/` maps to the prefix itself. Flint applies
  the configured panel base once, so a move to `/office` gives `/office/posts`.
- `Can` applies to that route and its menu entry. Give each write its own
  permission. A parent controls navigation only. Apps using their own policy
  can use `.Policy(check)`. Use `flint.Can(r, "posts.update")` to decide
  whether to show a button. The handler still checks record ownership.
- `Menu` creates a visible destination. `Child` adds a hidden destination
  with breadcrumbs, an active section and a return link to an authorized
  parent. Use `WithNavigation` for localized titles and other options.
- `Renders` tells Flint which component to check at startup. An older custom
  client needs a [rebuild](installation.md#choose-how-to-extend-the-panel)
  before enabling a module that uses `Flint/Grid` or `Flint/Form`.

All the helpers return ordinary routes. Use `flint.Route` literals alongside
them when convenient. Register site routes and external APIs with Laravel.

## Show a form

[See the mobile edit form on React](starter-host-edit-mobile-react.png).

Import `github.com/assurrussa/flint/form`. A GET handler describes the
controls and the endpoint that receives the request.

```go
func newPost(r *web.Request) *web.Response {
    return flint.RenderForm(r, http.MethodPost, "/posts", form.Form{
        Title: "New post",
        Fields: []form.Field{
            form.Text("title", "Title"),
            form.Textarea("body", "Body"),
        },
        Submit: "Create post",
        Success: "Post created.",
    })
}
```

`form.Select` takes `form.Choice` values. `form.Checkbox` uses a boolean.
The other controls use strings. `Form.Prepare` checks the field description
and fills missing values on a copy. The host validates every submission.

For edits, load the authorized record in the GET handler. Use `http.MethodPatch`
or `http.MethodPut` and set `Values` to a flat map. All values are visible to the
browser, including additional keys like the decimal string `revision`. Keep
secrets out of the map. Derive ownership from the authenticated request.

## Handle the request

A create submits `{"title":"Hello","body":"First draft"}`. The
[create handler](../examples/starter/posts/handlers.go) uses the ordinary
Laravel request and passes just the editable content to the use case.

```go
func (h Handlers) Create(r *web.Request) *web.Response {
    input, err := r.Validate[CreateRequest]()
    if err != nil {
        return web.Fail(err)
    }
    return respond(Create(r.Context(), h.author(r), Content(input)))
}
```

The [requests](../examples/starter/posts/requests.go) define the Laravel
rules once. The update request embeds the content and revision requests.
Delete and restore only need the revision. The [use cases](../examples/starter/posts/usecases.go)
check the author, revision and trash state inside the transaction.

| Handler response | Embedded form |
| --- | --- |
| `web.NoContent()` (204), 205 or a successful JSON response | Returns to the authorized back link and shows the optional success message |
| Laravel validation failure (422 with `errors` keyed by field) | Preserves the draft, displays the messages and focuses the first invalid control |
| Conflict (409) | Keeps the draft visible and blocks a stale retry |

The embedded screens send panel JSON requests and reject redirects. Use a
custom page or the controlled components below for other transports.

## Show the list

[The index](../examples/starter/bootstrap/posts.go) scopes a Laravel model
query to the author, uses `datagrid/laravel.ReadPage` for pagination, and
passes display data to `flint.RenderGrid`. You can also project rows from
a service. Supply a title, columns, an empty label and a stable ID for
each row. Only include values the reader can see.

`Links` and row actions with no method navigate to panel-relative paths.
A row action with a write method submits its `Body` as JSON, optionally
asks for confirmation, then reloads the current list on success. The server
must check the request independently of which buttons it showed.
`Previous` and `Next` accept panel-relative paths including query strings.
The row keys `view`, `edit`, `delete` and `restore` use the standard panel
icons. Their labels supply the tooltip and accessible name. Other actions
show their text. The header links `new`, `create` and `trash` include icons.

## Use the controls on their own

Import `Form` from `@assurrussa/flint-react/form` or
`@assurrussa/flint-vue/form`. Pass the field descriptions, current values,
optional field errors and disabled state. The caller updates values and
handles submission, including the submit button and any navigation.

```tsx
import { Form } from '@assurrussa/flint-react/form'

<Form fields={fields} values={values} errors={errors}
  onChange={change} onSubmit={save}>
  <button type="submit">Save</button>
</Form>
```

```vue
<script setup lang="ts">
import { Form } from '@assurrussa/flint-vue/form'
// Supply fields, values, errors, change and save from your component.
</script>

<template>
  <Form :fields="fields" :values="values" :errors="errors"
    @change="change" @submit="save">
    <button type="submit">Save</button>
  </Form>
</template>
```

`change` receives the field key and a string or boolean. `save` reads the
current values from the caller. These controls work independently of
Inertia and the panel. See also [standalone DataGrid](datagrid.md) and
[model-backed resource forms](resource-forms.md).
