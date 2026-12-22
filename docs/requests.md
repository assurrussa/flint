# Requests and validation

A Flint page can submit to any Laravel Go handler you register in the
panel. Keep your request types, DTOs, transactions and use cases in the
application. A form describes what to display. The host decides what is
valid and what may be written.

The [starter's posts package](../examples/starter/posts) has no Flint
dependency. Its handlers receive `*web.Request` and return `*web.Response`.
The [bootstrap module](../examples/starter/bootstrap/posts.go) connects
those handlers to the panel and supplies a trusted author resolver.

## Accept a create request

In `posts/requests.go` define a request struct. Import
`go.laravel.com/validation` and `go.laravel.com/validation/rule`.
The keys match the form fields. The host rejects an empty title or body
and bounds both values. The optional summary has a limit of 300 Unicode code points.
An update that omits the summary preserves it. Send an empty string to clear it.

<!-- source: examples/starter/posts/requests.go | type TagInput | type CreateRequest | func (f *CreateRequest) Rules -->
```go
type TagInput struct {
    Tags        []string `json:"tags"`
    InstantTags []string `json:"instantTags"`
    DraftTags   []string `json:"draftTags"`
}

type CreateRequest struct {
    Title   string  `json:"title"`
    Body    string  `json:"body"`
    Summary *string `json:"summary"`
    TagInput
}

func (f *CreateRequest) Rules() validation.Rules {
    return validation.For(f,
        rule.Field(&f.Title, rule.Required, rule.Max(255)),
        rule.Field(&f.Body, rule.Required, rule.Max(10000)),
        rule.Field(&f.Summary, rule.Max(SummaryLimit)),
    )
}
```

Use Laravel's typed request validation in `posts/handlers.go`. The
`Handlers` struct receives the host's author lookup. The helper
`h.author(r)` invokes it for the current request.

<!-- source: examples/starter/posts/handlers.go | type Handlers | func (h Handlers) Create -->
```go
type Handlers struct {
    Author   func(*web.Request) string
    SaveTags func(context.Context, Post, TagInput, bool) error
}

func (h Handlers) Create(r *web.Request) *web.Response {
    input, err := r.Validate[CreateRequest]()
    if err != nil {
        return web.Fail(err)
    }
    return respond(h.save(r.Context(), Target{Author: h.author(r)}, input, true))
}
```

`web.Fail(err)` preserves Laravel's error response. For a JSON submission
the field errors go back to the form with status 422. On success the
handler converts only the editable data to a DTO and invokes the
application's create operation. When the author submits tag selections,
`h.save` calls the [host's tag writer](../examples/starter/bootstrap/post_tags.go)
in the same transaction. An omitted selection preserves the existing links.

<!-- source: examples/starter/posts/usecases.go | type Content | func (text Content) newPost | func Create -->
```go
type Content struct {
    Title string
    Body  string
    // A client that predates summaries must not erase an author's existing text.
    Summary *string
}

func (text Content) newPost(author string) Post {
    post := Post{Author: author, Title: text.Title, Body: text.Body, Revision: 1}
    if text.Summary != nil {
        post.Summary = *text.Summary
    }
    return post
}

func Create(ctx context.Context, author string, text Content) error {
    if author == "" {
        return errMissingAuthor
    }
    post := text.newPost(author)
    return model.Create(ctx, &post)
}
```

The model and migration are part of [the host](../examples/starter/posts).
The server supplies the author and starts the revision at one. A forged
author field in the request cannot select the owner.

<details lang="ru">
<summary>Где проверять данные перед созданием поста</summary>

В HTTP-обработчике вызовите `r.Validate[CreateRequest]()`. После проверки преобразуйте
данные в DTO и передайте его операции создания. При ошибке `web.Fail(err)` передаст
сообщения формы. Автора определите из текущего запроса.

</details>

## Update an existing post

An edit includes the last revision seen by the author. Laravel Go can
validate the embedded request shapes in one flat payload. The URL carries
the record ID. The host still supplies the actor.

<!-- source: examples/starter/posts/requests.go | type RevisionRequest | func (f *RevisionRequest) Rules | type UpdateRequest -->
```go
type RevisionRequest struct {
    Revision int64 `json:"revision"`
}

func (f *RevisionRequest) Rules() validation.Rules {
    return validation.For(f, rule.Field(&f.Revision, rule.Required, rule.Min(1)))
}

type UpdateRequest struct {
    CreateRequest
    RevisionRequest
}
```

<!-- source: examples/starter/posts/handlers.go | func (h Handlers) Update -->
```go
func (h Handlers) Update(r *web.Request) *web.Response {
    input, err := r.Validate[UpdateRequest]()
    if err != nil {
        return web.Fail(err)
    }
    // Laravel can normalize an empty input to nil. Only an explicitly
    // submitted field clears the summary. Older forms omit it entirely.
    if input.Summary == nil && r.IsJSON() {
        fields, err := r.JSON[map[string]any]()
        if err != nil {
            return web.Fail(err)
        }
        if _, present := fields["summary"]; present {
            input.Summary = new(string)
        }
    }
    id, err := r.PathInt("id")
    if err != nil {
        return web.Fail(err)
    }
    target := Target{Author: h.author(r), ID: id, Revision: input.Revision}
    return respond(h.save(r.Context(), target, input.CreateRequest, false))
}
```

The host combines the trusted author, route ID and revision in a `Target`.
Only an update needs the new `Content`. The
[application transaction](../examples/starter/posts/usecases.go) locks
the author's row, checks the expected revision and trash state, applies the
specific change and advances the revision.

<!-- source: examples/starter/posts/usecases.go | type Target | func (text Content) changes | func Update -->
```go
type Target struct {
    Author   string
    ID       int64
    Revision int64
}

func (text Content) changes() db.Values {
    values := db.Values{titleColumn: text.Title, "body": text.Body}
    if text.Summary != nil {
        values["summary"] = *text.Summary
    }
    return values
}

func Update(ctx context.Context, target Target, text Content) error {
    return change(ctx, target, false, text.changes())
}
```

## Delete or restore a post

To restore a deleted post, open **My posts → Trash** and choose **Restore**.
The [row action](grids.md#offer-row-actions) sends the revision shown in
the trash to `POST /posts/{id}/restore` under the panel prefix. The
[route](standalone-forms.md#mount-a-module) requires `posts.restore`.
Moving a post to the trash uses `DELETE /posts/{id}` and `posts.delete`.

The handlers share a Laravel request for the revision. Neither operation
accepts a replacement title, body or author.

<!-- source: examples/starter/posts/handlers.go | func (h Handlers) Delete | func (h Handlers) Restore | func (h Handlers) target -->
```go
func (h Handlers) Delete(r *web.Request) *web.Response {
    target, err := h.target(r)
    if err != nil {
        return web.Fail(err)
    }
    return respond(Delete(r.Context(), target))
}

func (h Handlers) Restore(r *web.Request) *web.Response {
    target, err := h.target(r)
    if err != nil {
        return web.Fail(err)
    }
    return respond(Restore(r.Context(), target))
}

func (h Handlers) target(r *web.Request) (Target, error) {
    input, err := r.Validate[RevisionRequest]()
    if err != nil {
        return Target{}, err
    }
    id, err := r.PathInt("id")
    return Target{Author: h.author(r), ID: id, Revision: input.Revision}, err
}
```

The application has two use cases. A soft delete sets `deleted_at` on an
active record. Restore clears it only for a record in the trash. If another
tab has already restored the post, the old revision fails with HTTP 409.

<!-- source: examples/starter/posts/usecases.go | func Delete | func Restore -->
```go
func Delete(ctx context.Context, target Target) error {
    return change(ctx, target, false, db.Values{"deleted_at": date.Now(ctx).UTC()})
}

func Restore(ctx context.Context, target Target) error {
    return change(ctx, target, true, db.Values{"deleted_at": nil})
}
```

## Return a response

This application shares a small response function between its handlers.
A completed write returns 204. A missing actor or conflicting version has
its own response. Other failures go through Laravel.

<!-- source: examples/starter/posts/handlers.go | func respond -->
```go
func respond(err error) *web.Response {
    switch {
    case err == nil:
        return web.NoContent()
    case errors.Is(err, errMissingAuthor):
        return web.Abort(http.StatusForbidden)
    case errors.Is(err, ErrTagAccess):
        return web.Abort(http.StatusForbidden)
    case errors.Is(err, ErrTagChoice):
        return web.JSON(map[string]string{"message": "Check the selected tags and try again."}).
            WithStatus(http.StatusUnprocessableEntity)
    case errors.Is(err, errConflict):
        return web.Abort(http.StatusConflict)
    default:
        return web.Fail(err)
    }
}
```

Map validation errors to the field keys used by the page. Preserve the
draft after an error and fetch the current record before retrying a
conflict. Test an invalid title, a forged owner, another user's record and
two concurrent edits with the same revision. Check the persisted values
as well as the HTTP status.

## Choose when to validate

Use ordinary server validation on every submission. For early feedback,
[Precognition](precognition.md) can run Laravel rules without a write.
`form.Form.Prepare` checks display values and supported controls when
rendering a page. It never validates an incoming command.

Continue with [standalone forms](standalone-forms.md) or review the
[authorization checks](authorization.md#scope-the-actual-data).
