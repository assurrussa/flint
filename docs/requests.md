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
and bounds both values.

<!-- source: examples/starter/posts/requests.go | type CreateRequest | func (f *CreateRequest) Rules -->
```go
type CreateRequest struct {
    Title string `json:"title"`
    Body  string `json:"body"`
}

func (f *CreateRequest) Rules() validation.Rules {
    return validation.For(f,
        rule.Field(&f.Title, rule.Required, rule.Max(255)),
        rule.Field(&f.Body, rule.Required, rule.Max(10000)),
    )
}
```

Use Laravel's typed request validation in `posts/handlers.go`. The
`Handlers` struct receives the host's author lookup. The helper
`h.author(r)` invokes it for the current request.

<!-- source: examples/starter/posts/handlers.go | type Handlers | func (h Handlers) Create -->
```go
type Handlers struct {
    Author func(*web.Request) string
}

func (h Handlers) Create(r *web.Request) *web.Response {
    input, err := r.Validate[CreateRequest]()
    if err != nil {
        return web.Fail(err)
    }
    return respond(Create(r.Context(), h.author(r), Content(input)))
}
```

`web.Fail(err)` preserves Laravel's error response. For a JSON submission
the field errors go back to the form with status 422. On success the
handler converts only the editable data to a DTO and invokes the
application's create operation.

<!-- source: examples/starter/posts/usecases.go | type Content | func Create -->
```go
type Content struct {
    Title string
    Body  string
}

func Create(ctx context.Context, author string, text Content) error {
    if author == "" {
        return errMissingAuthor
    }
    return model.Create(ctx, &Post{Author: author, Title: text.Title, Body: text.Body, Revision: 1})
}
```

The model and migration are part of [the host](../examples/starter/posts).
The server supplies the author and starts the revision at one. A forged
author field in the request cannot select the owner.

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
    id, err := r.PathInt("id")
    if err != nil {
        return web.Fail(err)
    }
    target := Target{Author: h.author(r), ID: id, Revision: input.Revision}
    return respond(Update(r.Context(), target, Content(input.CreateRequest)))
}
```

Read `Target` as the complete input to a change in record state. Delete
and restore need only this target. Update also needs `Content`. The
[application transaction](../examples/starter/posts/usecases.go) locks
the author's row, checks the expected revision and trash state, applies the
specific change and advances the revision.

<!-- source: examples/starter/posts/usecases.go | type Target | func Update | func Delete | func Restore -->
```go
type Target struct {
    Author   string
    ID       int64
    Revision int64
}

func Update(ctx context.Context, target Target, text Content) error {
    return change(ctx, target, false, db.Values{"title": text.Title, "body": text.Body})
}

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
