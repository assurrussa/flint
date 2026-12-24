# Authorization

Start with one question. Which signed-in people may open the panel? For
a Laravel site with an existing staff directory, a function on
`flint.Config` can answer it. Add the [Access module](access.md) when
administrators need to manage roles and grants in the panel.

## Admit employees from the host

Laravel authenticates the session. Flint resolves a `Principal`, a stable
namespace and subject. The host then checks admission. Keep the namespace
with the subject, since `laravel/42` and `flint-admin/42` are separate identities.

The [first-login application](../testdata/first-login/host/main.go) stores
verified users in `users` and has two application columns, `is_staff` and
`can_manage_access`. It uses the writer to verify eligibility. Adapt the
query to your own IDs and directory. Add `IsStaff bool` and `CanManageAccess bool` to `models.User` with the corresponding columns. Mark both fields `json:"-"` to exclude them from serialized users. This file imports `context`, `strconv`,
`app/models`, `go.laravel.com/model`, `go.laravel.com/db`, `github.com/assurrussa/flint` and its `resource` package.

<!-- source: testdata/first-login/host/main.go | func authorizeStaff | func eligible -->
```go
func authorizeStaff(ctx context.Context, p flint.Principal) error {
    ok, err := eligible(ctx, p, false)
    if err != nil {
        return err
    }
    if !ok {
        return resource.ErrForbidden
    }
    return nil
}

func eligible(ctx context.Context, p flint.Principal, manager bool) (bool, error) {
    id, err := strconv.ParseInt(p.Subject, 10, 64)
    if p.Namespace != "laravel" || err != nil || id <= 0 || strconv.FormatInt(id, 10) != p.Subject {
        return false, nil
    }
    users := model.Query[models.User]().On(db.From(ctx).Writer()).WhereEq("id", id).
        WhereNotNull("email_verified_at").WhereEq("is_staff", true)
    if manager {
        users = users.WhereEq("can_manage_access", true)
    }
    return users.Exists(ctx)
}
```

Pass the function as `Config.Authorize`. A guest goes to the host login.
A customer receives 403 and a staff member can open the dashboard.
Propagate a directory error so the application can report an outage.

## Authorize a section

A sales report might be visible to managers alone. Attach
`.Policy(viewSales)` to a [route group](routing.md#check-the-entire-group).
The callback receives a `*web.Request`. Read the authenticated principal
with `flint.PrincipalFrom(r)`. Flint evaluates the policy for direct access
and for links to the page. A single employee lookup can serve several checks
in one request with [Laravel OnceFor](access.md#share-one-employee-lookup-per-http-request).

## Let administrators assign roles

Suppose a manager needs to give an employee read-only access to posts.
Keep the site's login. Add `access.Module` to the modules alongside the
[posts module](../examples/starter/bootstrap/posts.go). In this example
`cfg` already points to the site's login and `posts` is the host's module.

```go
access := access.Module(access.Config{
    Policies:              &access.Policies{Admission: admitStaff},
    VerifyBootstrapTarget: verifyManager,
})
panel := flint.New(cfg, flint.Shell(posts, access)...)
```

[Move the staff gate](access.md#move-an-existing-site-to-access) from
`cfg.Authorize` to `admitStaff`. Use `verifyManager` to check the first
manager against your directory. Migrate and grant that account
`access.manage` with `flint:admin:access:bootstrap`. With independent
login the first Flint owner can already manage the catalog after migration.

A permission names a capability. A role groups permissions. An assignment
connects a principal to that role globally or within a scope. The posts
module gives each operation its own key.

| Operation | Permission | Suggested author | Suggested reader |
| --- | --- | --- | --- |
| Open the list | `posts.view` | Yes | Yes |
| Open the creation form and submit it | `posts.create` | Yes | No |
| Edit an active post | `posts.update` | Yes | No |
| Move a post to the trash | `posts.delete` | Yes | No |
| Restore it | `posts.restore` | Yes | No |

1. Register the routes with `.Can(...)`. After installing `access.Module`,
   open **Access → Roles** as a manager. Create a reader role with
   `posts.view` as its only permission.
2. Find the employee under **Members**. In **Assignments**, grant the
   reader role globally. Route-level `Can` checks a global grant.
3. Sign in as the reader. Open the list and try a direct request to the
   creation form. Expect the list to load and the creation form to return 403.
4. Assign the author role and retry. Revoke it and repeat the direct check.

For tenant-specific actions use the [scoped APIs](access.md#bind-permissions-to-operations)
and trusted tenant identifiers. Check [role preview](access.md#optional-role-preview)
for inspecting safe read-only pages without impersonating a user.

## Scope the actual data

Visibility and permission answer different questions. An author can have
`posts.update` and still be unable to edit another author's post. The
example limits the list by author and looks up the target under the same
author again during the write. The application chooses the tenant and user
from trusted server state.

| Boundary | Enforce it here |
| --- | --- |
| Entering the panel | `Config.Authorize` or Access admission |
| Discovering and opening a page | Route `Policy` or `Can` |
| Offering an action | Server check such as `flint.Can(r, "posts.update")` |
| Applying an edit | Host handler and scoped use case, or resource scope and operation policy |
| Preventing a stale write | Compare the expected revision with the locked record |

Check unauthorized IDs, a revoked grant, a stale edit and a second tenant.
Hiding the action in React or Vue alone cannot protect the endpoint.
See [requests and validation](authorization.md) for the write path.


## Requests and validation

A Flint page can submit to any Laravel Go handler you register in the
panel. Keep your request types, DTOs, transactions and use cases in the
application. A form describes what to display. The host decides what is
valid and what may be written.

The [starter's posts package](../examples/starter/posts) has no Flint
dependency. Its handlers receive `*web.Request` and return `*web.Response`.
The [bootstrap module](../examples/starter/bootstrap/posts.go) connects
those handlers to the panel and supplies a trusted author resolver.

### Accept a create request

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

### Update an existing post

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

### Delete or restore a post

To restore a deleted post, open **My posts → Trash** and choose **Restore**.
The [row action](grids.md#offer-row-actions) sends the revision shown in
the trash to `POST /posts/{id}/restore` under the panel prefix. The
[route](forms.md#mount-a-module) requires `posts.restore`.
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

### Return a response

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

### Choose when to validate

Use ordinary server validation on every submission. For early feedback,
[Precognition](reactive-and-precognition.md) can run Laravel rules without a write.
`form.Form.Prepare` checks display values and supported controls when
rendering a page. It never validates an incoming command.

Continue with [standalone forms](forms.md) or review the
[authorization checks](authorization.md#scope-the-actual-data).
