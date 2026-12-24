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

Register the form under the list page in the [posts module](grids.md#add-a-create-form).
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
Check the creation form and its submission separately. See [My posts](forms.md)
for independent permissions.

## Choose controls

The `form` package is independent of the panel. Describe fields in display
order. A field key starts with an ASCII letter and continues with letters,
digits, underscores or hyphens. Field keys must be unique.

| Constructor | Value | Default |
| --- | --- | --- |
| `form.Text("title", "Title")` | String | Empty string |
| `form.Textarea("body", "Body")` | String | Empty string |
| `form.Email("email", "Contact email")` | String | Empty string |
| `form.Number("fee", "Fee")` | Decimal string such as `"12.50"` | Empty string |
| `form.Date("day", "Review date")` | `YYYY-MM-DD` | Empty string |
| `form.Time("at", "Review time")` | `HH:MM` or `HH:MM:SS` | Empty string |
| `form.DateTime("publish_at", "Publish at")` | `YYYY-MM-DDTHH:MM` | Empty string |
| `form.Color("accent", "Accent color")` | `#rrggbb` | Empty string |
| `form.Checkbox("featured", "Featured")` | Boolean | `false` |
| `form.Select("status", "Status", choices...)` | String | Empty string |
| `form.MultiSelect("roles", "Roles", choices...)` | `[]string` | Empty slice |
| `form.Tags("tags", "Tags")` | `[]string` | Empty slice |
| `form.KeyValue("meta", "Metadata")` | `map[string]string` | Empty map |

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
[Laravel request](authorization.md).

## Schedule a review

You can attach a form to any command. In the [office example](../testdata/docs/office/reviews.go)
an editor schedules a review. There is no backing resource or generated
controller. Import the same packages as in the first example.

<!-- source: testdata/docs/office/reviews.go | func reviewForm -->
```go
func reviewForm(r *web.Request) *web.Response {
    return flint.RenderForm(r, http.MethodPost, "/reviews", form.Form{
        Fields: []form.Field{
            form.Text("team", "Team").Default("Harbour desk").ReadOnly(),
            form.Email("email", "Contact email").Hint("Used for review only."),
            form.Number("fee", "Fee").Default("12.50"),
            form.Date("day", "Review date"),
            form.Time("at", "Review time").Hint("Office time"),
        },
        Submit:  "Schedule review",
        Success: "Review scheduled.",
    })
}
```

`Default` supplies an initial string or checkbox boolean. An explicit
entry in `Values` wins, even when it is `""` or `false`. `Hint` describes
the control to keyboard and screen reader users alongside any error.
`ReadOnly` keeps the value in the submitted JSON. Anyone can change that
JSON, so the request below ignores `team`. Resolve the team from the
signed-in user when scheduling the review.

The native controls let the browser display a local date picker or numeric
keyboard. Flint sends strings without converting amounts to JavaScript
numbers or shifting dates to UTC. Validate precision, ranges and time
zones in your application. For IDs, phone numbers and exact spellings
such as leading zeros, use `Text`.

See how a publishing form displays an address error alongside a hint on
[React desktop](standalone-controls-react.png) and
[Vue mobile](standalone-controls-vue.png).

The host imports `go.laravel.com/validation` and
`go.laravel.com/validation/rule` to define the request.

<!-- source: testdata/docs/office/reviews.go | type ReviewRequest | func (f *ReviewRequest) Rules -->
```go
type ReviewRequest struct {
    Email string `json:"email"`
    Fee   string `json:"fee"`
    Day   string `json:"day"`
    At    string `json:"at"`
}

func (f *ReviewRequest) Rules() validation.Rules {
    return validation.For(f,
        rule.Field(&f.Email, rule.Required, rule.Email),
        rule.Field(&f.Fee, rule.Required, rule.DecimalBetween(0, 2)),
        rule.Field(&f.Day, rule.Required, rule.DateFormat("2006-01-02")),
        rule.Field(&f.At, rule.Required, rule.DateFormat("15:04", "15:04:05")),
    )
}
```

Register the two routes together if they share the same policy. The
application provides the `schedule` function and can build a separate
DTO there. Import `context` for the function signature.

<!-- source: testdata/docs/office/reviews.go | func Reviews -->
```go
func Reviews(schedule func(context.Context, ReviewRequest) error, allowed func(*web.Request) error) flint.Module {
    save := func(r *web.Request) *web.Response {
        input, err := r.Validate[ReviewRequest]()
        if err != nil {
            return web.Fail(err)
        }
        if err := schedule(r.Context(), input); err != nil {
            return web.Fail(err)
        }
        return web.NoContent()
    }
    return flint.Module{
        ID: "office.reviews",
        Routes: flint.Prefix("/reviews",
            flint.GetForm("/", reviewForm).Menu("reviews", "Schedule a review"),
            flint.Post("/", save),
        ).Policy(allowed),
    }
}
```

The [host test](../testdata/docs/office/reviews_test.go) exercises both
routes, denied requests, a forged team and the exact values received by
the command in both client configurations.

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
    return []form.Field{
        form.Text(postTitleKey, "Title").MaxLength(255, form.SoftLimit),
        form.Textarea("body", "Body").MaxLength(10000, form.SoftLimit),
        form.Textarea(postSummaryKey, "Post summary").MaxLength(posts.SummaryLimit, form.SoftLimit).
            Placeholder("Write a short introduction").Counter(),
    }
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
    return respond(h.save(r.Context(), Target{Author: h.author(r)}, input, true))
}
```

A successful JSON response or 204/205 returns to the authorized parent
when available. The optional `Success` message is temporary. The form
rejects a redirect. A Laravel 422 response supplies field errors and keeps
the draft. Errors for hidden or read-only keys appear in the summary. On 409,
reload the current record before attempting a new edit.

If the write succeeded but a host guard or network error interrupted the
return visit, the form [confirms the save](standalone-saved-form-react.png)
and offers **Continue**. This
retries only the GET. The original submission stays disabled.

See [the complete validation and DTOs](authorization.md) or
[use the React or Vue controls directly](ui-components.md).


## My posts with Laravel handlers

Build a list where authors can create, edit, trash and restore their own
posts. For the smallest individual examples, start with [a grid](grids.md)
or [a form](forms.md). This walkthrough connects the complete workflow.

Open **My posts** at `/admin/posts` in the [independent starter](../examples/starter/README.md#edit-your-own-posts).
The starter connects a list and two forms to four Laravel Go handlers.
Both embedded clients include these screens. You can use them without a
Resource, a CRUD module or a frontend build.

Start with [the routes and screens](../examples/starter/bootstrap/posts.go).
The [posts package](../examples/starter/posts) owns the model, migration,
requests, handlers and use cases. Its [HTTP tests](../examples/starter/posts/handlers_test.go)
mount the same handlers on a plain Laravel router.

![My posts with edit and trash actions on Vue](starter-host-posts-vue.png)

### Run the example

From the Flint checkout, start with the [starter setup](../examples/starter/README.md#run-the-example).
Use an independent account with the relevant [post permissions](authorization.md#let-administrators-assign-roles).
On a fresh install the first owner can try every operation.

| Source | Responsibility |
| --- | --- |
| [bootstrap/posts.go](../examples/starter/bootstrap/posts.go) | Module routes, authorized links, grid projection and form descriptions |
| [posts/post.go](../examples/starter/posts/post.go) | Model, migration and scoped lookup |
| [posts/requests.go](../examples/starter/posts/requests.go) | Input types and Laravel validation rules |
| [posts/handlers.go](../examples/starter/posts/handlers.go) | Parse a request and return the HTTP response |
| [posts/usecases.go](../examples/starter/posts/usecases.go) | Apply a specific change in the application transaction |

### Mount a module

Keep the panel's admission policy. This example also uses [Access](access.md)
for the five named permissions. With the handler `h` and the three GET
functions from the starter, declare the routes together.

```go
routes := flint.Prefix("/posts",
    flint.GetGrid("/", postIndex).Can("posts.view").Menu("posts", "My posts").Icon("document").
        KeepQuery("page", "perPage", "sort", "filter.search", "filter.edited"),
    flint.GetForm("/create", newPost).Name("posts.new").Can("posts.create").Child("posts", "posts.new", "New post"),
    flint.GetForm("/{id}/edit", editPost).Name("posts.edit").Can("posts.update").Child("posts", "posts.edit", "Edit post"),
    flint.Post("/", h.Create).Name("posts.create").Can("posts.create"),
    flint.Patch("/{id}", h.Update).Name("posts.update").Can("posts.update"),
    flint.Delete("/{id}", h.Delete).Name("posts.delete").Can("posts.delete"),
    flint.Post("/{id}/restore", h.Restore).Name("posts.restore").Can("posts.restore"),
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
- `GetGrid` and `GetForm` combine `Get` with `Renders` so Flint can check the
  selected component at startup. An older custom
  client needs a [rebuild](installation.md#choose-how-to-extend-the-panel)
  before enabling a module that uses `Flint/Grid` or `Flint/Form`.

Use [named targets](routing.md#generate-urls) for links, commands and forms
that share these paths. For example, `flint.To(r, "posts.edit", id).Action("edit", "Edit")`
carries the allowed list selection to the editor. Plain relative paths work too.

All the helpers return ordinary routes. Use `flint.Route` literals alongside
them when convenient. Register site routes and external APIs with Laravel.

The app obtains the author from a verified principal. See how the
[requests and DTOs](authorization.md) keep that identity separate from client input.

### Show a form

[See the mobile edit form on React](starter-host-edit-mobile-react.png).

Import `github.com/assurrussa/flint/form`. A GET handler describes the
controls and the endpoint that receives the request.

```go
func newPost(r *web.Request) *web.Response {
    return flint.RenderForm(r, http.MethodPost, "/posts", form.Form{
        Fields: []form.Field{
            form.Text("title", "Title"),
            form.Textarea("body", "Body"),
        },
        Submit: "Create post",
        Success: "Post created.",
    })
}
```

`RenderForm` and `RenderGrid` use the current authorized `Menu` or `Child`
title, even if the host omits the sidebar and breadcrumb modules. Set
`Title` for a page without a destination or to override the heading.
The default form button says **Save**.

Give each `form.Select` option a distinct `form.Choice.Value` and a visible
`Label`. A stored value that is no longer an option remains visible until
the author replaces it. `form.Checkbox` uses a boolean.
`form.MultiSelect` takes a slice of string keys. The other controls use
strings. `Form.Prepare` checks the field description
and fills missing values on a copy. The host validates every submission.

For native email, number, date and time inputs, see
[Schedule a review](forms.md#schedule-a-review). Set a value next to a
field with `.Default("12.50")` or supply it in `Values`. Use `.Hint(...)`
for help text. A `.ReadOnly()` field remains in the JSON, so always
recompute trusted values in the handler.

For edits, load the authorized record in the GET handler. Use `http.MethodPatch`
or `http.MethodPut` and set `Values` to a flat map. All values are visible to the
browser, including additional keys like the decimal string `revision`. Keep
secrets out of the map. Derive ownership from the authenticated request.

### Choose and create tags

Use `form.MultiSelect("tags", "Tags", choices...)` for a plain list.
Add `.LocalChoices()` to search the supplied labels, or
`.SearchChoicesAt(path)` to query a same-origin GET endpoint with `q`.
Return `{"choices":[{"value":"7","label":"Winter"}]}` and include all
current selections in the initial choices. Clearing a populated field
sends `[]`. An empty untouched field can be omitted.

The [My posts form](../examples/starter/bootstrap/post_tags.go) also
demonstrates [all three creation modes](relations.md#create-a-tag-from-a-selector).
The host grants `posts.tags.view`, `posts.tags.create`, `posts.tags.attach`
and `posts.tags.detach` separately. Creating a tag never grants access to a
post. [The example store](../examples/starter/bootstrap/post_tag_store.go)
uses a shared catalog and expires private temporary entries after 24 hours.

For a standalone SDK form with multiple selections, import `SelectionForm`,
`SelectionField` and `SelectionValues` from the same `/form` entry point.
Existing `Form` consumers retain their scalar value and field types.
`SelectionForm` uses a native multiple select by default. Receive
arrays with `onSelection` in React or `@selection` in Vue. The embedded
form supplies `ChoicePicker` through `renderSelection` or the `selection` slot.

### Handle the request

A create submits `{"title":"Hello","body":"First draft"}`. The
[create handler](../examples/starter/posts/handlers.go) uses the ordinary
Laravel request and passes just the editable content to the use case.

```go
func (h Handlers) Create(r *web.Request) *web.Response {
    input, err := r.Validate[CreateRequest]()
    if err != nil {
        return web.Fail(err)
    }
    return respond(h.save(r.Context(), Target{Author: h.author(r)}, input, true))
}
```

The [requests](../examples/starter/posts/requests.go) define the Laravel
rules once. The update request embeds the content and revision requests.
[Delete and restore](authorization.md#delete-or-restore-a-post) only need the revision. The [use cases](../examples/starter/posts/usecases.go)
check the author, revision and trash state inside the transaction.

| Handler response | Embedded form |
| --- | --- |
| `web.NoContent()` (204), 205 or a successful JSON response | Returns to the authorized back link and shows the optional success message |
| Laravel validation failure (422 with `errors` keyed by field) | Preserves the draft, displays the messages and focuses the first invalid control |
| Conflict (409) | Keeps the draft visible and blocks a stale retry |
| Lost response or server error | Keeps the draft and asks the author to check the record before retrying |

Errors for a revision or another key without a visible field appear in
the form summary. Laravel's first error can also be its top-level message.
The form shows it once when the same text already appears beside the field.

The embedded screens send panel JSON requests and reject redirects. Use a
custom page or the controlled components below for other transports.

### Show the list

[The index](../examples/starter/bootstrap/posts.go) scopes a Laravel model
query to the author, uses `datagrid/laravel.ReadPage` for pagination, and
passes display data to `flint.RenderGrid`. You can also project rows from
a service. Supply columns and a stable ID for each row. The grid sends only
the declared column keys from `GridRow.Values` to the client. All included
values, nested data and action bodies are public to the reader. Keep them
scoped to that reader. Set `EmptyLabel` to override the default message.

`Links` and row actions with no method navigate to panel-relative paths.
A row action with a write method submits its `Body` as JSON, optionally
asks for confirmation, then reloads the current list on success. The server
must check the request independently of which buttons it showed.
`Previous` and `Next` accept panel-relative paths including query strings.
The starter passes `grid.Navigation = result.Navigation` for the entire
page window. See [search, filters and sorting](grids.md#search-filter-and-sort-rows)
for the controls and the query the host applies.
The row keys `view`, `edit`, `delete` and `restore` use the standard panel
icons. Their labels supply the tooltip and accessible name. The header links
`new`, `create` and `trash` include icons with text. See the
[trash and restore screen on React](starter-host-trash-react.png).

Give a custom action a [panel icon](../ui/src/shared/icons.ts) to place it
beside the standard controls. Other custom actions go into the shared row
menu with their full text. Use `Overflow: true` to move an icon there too.

```go
actions := []flint.GridAction{
    {Key: "review", Label: "Review", Icon: "check", Path: "/posts/42/review"},
    {Key: "history", Label: "Edit history", Path: "/posts/42/history"},
}
```

### Verify the post lifecycle

1. Open **My posts** and choose **New post**. Enter a title without a body.
   Submit. The empty field receives focus and the title stays in the draft.
2. Enter a body and create the post. The first saved revision is 1.
3. Open the editor twice. Save a new title in the first tab. Saving the
   second draft against revision 1 must return 409. Reload before retrying.
4. Move the current record to **Trash**. Its ordinary edit URL should stop
   returning a record. Restore the latest revision from the trash.
5. Try to look up or restore the same ID as a second author. The scoped
   lookup must disclose no record. Set `FLINT_DEMO_POSTS=false` in the starter,
   restart and verify the routes disappear while `personal_posts` remains.

Run `go test ./posts` from `examples/starter` to exercise the write handlers
without Flint. The [browser tests](../examples/starter/web/tests/posts.spec.js)
cover form errors, icons, draft handling, translations and trash in both
embedded clients.

### Translate the host screens

Register [one message catalog](../examples/starter/bootstrap/posts_locale.go)
through the panel's locale module.

```go
flint.Locale(flint.LocaleOptions{
    Messages: map[string]map[string]string{"ru": postRussian},
})
```

The sidebar, navigation search, breadcrumbs, dashboard headings and
shortcuts use the same catalog as the standalone screens' headings, column
and field labels, actions and server messages. A destination's
explicit `Titles` take precedence for the current language. Only application
translations can rename a host heading. For example, a widget named
**History** keeps that name even if the panel has a built-in **History**
action in another language. Switching languages keeps the draft. Record
values and option labels stay as supplied by the host.

### Control a Wizard

Import `Wizard` and the `WizardAction` type from
`@assurrussa/flint-react-components/form` or
`@assurrussa/flint-vue-components/form`. The
[React example](../testdata/docs/ui/WizardExample.tsx) and
[Vue example](../testdata/docs/ui/WizardExample.vue) render a venue
form with an optional phone step and a review. The examples count
confirmations locally. They make no application requests.

Pass `steps` with stable keys and titles, the active `step` key and an
`onAction` handler (`:on-action` in Vue). Render the current fields as
children or in the default slot. Set `hidden` on an inactive step and
`optional` to show **Skip**. Keep the current key visible when conditions
change. Set `saveDraft` only if your application can store and restore
answers. Supply `labels` to translate the progress label and controls.

The handler owns `back`, `next`, `skip`, `saveDraft` and `finish`. Keep
input when moving back, clear skipped choices and validate on the server
before advancing. Return the promise for an asynchronous action so the
controls block duplicate clicks. Set `busy` for work outside that handler.
Only advance after success. After a lost response, check the outcome
before allowing another submission. For model-backed forms see
[resource steps and draft storage](resource-forms.md#create-records-in-steps).

### Use the controls on their own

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

`FormField.kind` stays `text`, `textarea`, `select` or `checkbox`. A text
field can request a native input through the optional `inputType`. For
example, `{ key: 'day', label: 'Review date', kind: 'text', inputType: 'date' }`
receives a calendar date as a string. See [the same fields compiled
against both SDKs](../testdata/docs/ui/controls.ts).

`change` receives the field key and a string or boolean. `save` reads the
current values from the caller. These controls work independently of
Inertia and the panel. See also [standalone DataGrid](datagrid-advanced.md) and
[model-backed resource forms](resource-forms.md).
