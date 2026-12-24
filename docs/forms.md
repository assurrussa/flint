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
[Laravel request](requests.md).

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

See [the complete validation and DTOs](requests.md) or
[use the React or Vue controls directly](components.md).
