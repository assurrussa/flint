# Build a posts panel

Create a draft, edit its title, move it to the trash, restore it and publish it.
The same Go code serves the embedded React and Vue clients. This example uses
one editorial team. Only drafts can be published or moved to the trash.

| Where are you starting? | First step |
| --- | --- |
| The site already has staff accounts | [Keep the site login](#keep-the-site-login) |
| The project needs a separate administrator login | [Install the panel](#install-the-panel) |

Both paths use the same table, model, forms and publish action.

## Keep the site login

[Mount Flint with your staff policy](installation.md#existing-site-with-a-staff-policy).
Keep the site's routes, guard and existing modules. This example calls your
staff check `authorizeStaff` and reads a separate `users.can_publish` flag.
Use your application's equivalent permission if you already have one. For
the sample PostgreSQL site, a migration can add the flag with
`ALTER TABLE users ADD can_publish boolean NOT NULL DEFAULT false`.
Add `CanPublish bool` with a `json:"-"` tag to `models.User` in the same migration step.
Grant it to an editor in your staff directory. Leave it off for a second
employee so you can check the denial.

Continue with [the posts table](#add-the-posts-table). If your module
path differs from `app`, adjust the imports and the generator's model path.

## Install the panel

Start with Go 1.27.5, Git and SQLite (or PostgreSQL). In a new directory
run the following commands. If you already followed [Installation](installation.md#new-project-without-a-site-login),
keep your application, key and account and [add the table](#add-the-posts-table).

```sh
git clone --branch v0.5.0 --depth 1 https://github.com/laravel/go.git newsroom
cd newsroom
cp .env.example .env
```

Point `.env` to your SQLite file (`DATABASE_URL=sqlite:./database/shop.sqlite`,
with `sqlite.Driver` added in `bootstrap/app.go` as shown in
[Installation](installation.md#new-project-without-a-site-login)) or an empty
PostgreSQL database, set `APP_URL=http://127.0.0.1:8000` and
`SESSION_DRIVER=database`, generate the application key once and install Flint
and its prebuilt client assets (`v1.0.0-rc.4` targets this pre-release
candidate on Laravel Go `v0.5.0`, distinct from the earlier published
`v1.0.0-rc.1` release):

```sh
go mod tidy
go run . key:generate
go get github.com/assurrussa/flint@v1.0.0-rc.4
go get github.com/assurrussa/flint-assets@v1.0.0-rc.4
```

Replace `main.go` with this entry point.

<!-- source: testdata/first-login/main.go | package main -->
```go
package main

import (
    "log"
    "os"

    "app/bootstrap"

    "github.com/assurrussa/flint"
    "github.com/assurrussa/flint/adminauth"
    flintreact "github.com/assurrussa/flint-assets/react"
    flintvue "github.com/assurrussa/flint-assets/vue"
)

func main() {
    client := flint.Client(os.Getenv("FLINT_CLIENT"))
    assets := flintreact.FS()
    if client == flint.Vue {
        assets = flintvue.FS()
    }
    panel := flint.New(flint.Config{
        Client:   client,
        ClientFS: assets,
        BasePath: os.Getenv("FLINT_BASE_PATH"),
    }, adminauth.Module(), flint.Dashboard())
    if err := panel.Run(bootstrap.Options()); err != nil {
        log.Fatal(err)
    }
}
```

```sh
mkdir -p database
go mod tidy
go run . migrate
go run . flint:admin:create owner@example.test
SERVER_HOST=127.0.0.1 go run . serve
```

Enter a new password twice at the prompt. Sign in at
[the local panel](http://127.0.0.1:8000/admin). Once you see **Dashboard**,
stop the server with Ctrl+C. The next steps keep the same account.

## Add the posts table

Ask Laravel to register the migration.

```sh
go run . make:migration create_posts_table
```

Replace the generated file ending in `_create_posts_table.go` under
`database/migrations` with the following code. Leave the entry Laravel added
to `migrations.All` in place.

<!-- source: testdata/first-login/tutorial/database/migrations/create_posts_table.go -->
```go
package migrations

import (
    "context"

    "go.laravel.com/schema"
)

func createPostsTable(ctx context.Context) error {
    return schema.Create(ctx, "posts", func(table *schema.Blueprint) {
        table.ID()
        table.String("title")
        table.Boolean("published").Default(false)
        table.BigInteger("revision").Default(1)
        table.SoftDeletes()
    })
}
```

Create `models/post.go`. The model belongs to the application. Laravel maps
`DeletedAt` to `deleted_at` and uses the table name `posts`.

<!-- source: testdata/first-login/tutorial/models/post.go -->
```go
package models

import "time"

type Post struct {
    ID        int64
    Title     string
    Published bool
    Revision  int64
    DeletedAt *time.Time
}
```

## Inspect the model

From the application root, ask Flint which columns it can display.

```sh
go run . flint:make:resource Post --model app/models.Post --revision-column revision --suggest
```

The command prints field declarations without writing files. Choose
`title` and `published`. Leave `deleted_at` to the trash and restore actions.

<details>
<summary>Generate a starting point for a larger model</summary>

```sh
go run . flint:make:resource Post --model app/models.Post --revision-column revision --fields=title,published
```

Inspect `internal/panel/resources/post.go`. It denies access until you
supply a policy. Run `go test ./internal/panel/resources` to check that
an unassigned staff member cannot list or create posts.
The [generator guide](resources.md)
shows how to adapt that file. For this walkthrough leave it unregistered.
The complete registration below includes editing, deletion and publication.

</details>

## Choose the editor policy

Create **one** `editor.go` beside `main.go`. Keep your existing policy for
admission to the panel. The resource checks each operation separately.

### Site staff

Use this file for a site with Laravel authentication and integer user IDs.
An admitted staff member still needs the publishing grant.

<!-- source: testdata/first-login/tutorial/site/editor.go -->
```go
package main

import (
    "context"
    "strconv"

    "app/models"

    "go.laravel.com/db"
    "go.laravel.com/model"

    "github.com/assurrussa/flint"
    "github.com/assurrussa/flint/resource"
)

func authorizeEditor(ctx context.Context) error {
    p, ok := flint.PrincipalFrom(ctx)
    if !ok || p.Namespace != "laravel" {
        return resource.ErrForbidden
    }
    if err := authorizeStaff(ctx, p); err != nil {
        return err
    }
    id, err := strconv.ParseInt(p.Subject, 10, 64)
    if err != nil || id < 1 || strconv.FormatInt(id, 10) != p.Subject {
        return resource.ErrForbidden
    }
    allowed, err := model.Query[models.User]().On(db.From(ctx).Writer()).
        WhereEq("id", id).WhereEq("can_publish", true).Exists(ctx)
    if err != nil {
        return err
    }
    if !allowed {
        return resource.ErrForbidden
    }
    return nil
}
```

### Separate administrators

In this small installation every independent administrator is an editor.
Restrict the policy if your team has other roles.

<!-- source: testdata/first-login/tutorial/editor.go -->
```go
package main

import (
    "context"

    "github.com/assurrussa/flint"
    "github.com/assurrussa/flint/resource"
)

func authorizeEditor(ctx context.Context) error {
    p, ok := flint.PrincipalFrom(ctx)
    if !ok || p.Namespace != "flint-admin" {
        return resource.ErrForbidden
    }
    return nil
}
```

## Give editors a list and a form

Create `posts.go` next to `main.go`. Choose the fields that can be read,
then mark only the title as editable. A save checks the revision that the
editor originally opened. If another editor has saved first, the server
rejects the stale change.

<!-- source: testdata/first-login/tutorial/posts.go -->
```go
package main

import (
    "context"

    "app/models"

    "github.com/assurrussa/flint"
    "github.com/assurrussa/flint/crud"
    "github.com/assurrussa/flint/resource"
    "github.com/assurrussa/flint/resource/fields"
)

func posts(actions ...flint.RecordAction[models.Post]) flint.Registration {
    return flint.Model(flint.Resource[models.Post]{
        Key: "posts", Title: "Posts",
        Fields: []flint.Field{
            fields.Text("title", "Title", fields.Editable(), fields.Required(), fields.Sortable()),
            fields.Boolean("published", "Published", fields.Filterable()),
        },
        Presentation: resource.Presentation{
            Grid: &resource.GridPresentation{SummaryFields: []string{"title", "published"}},
        },
        Concurrency: flint.Concurrency{RevisionColumn: "revision"},
        SoftDelete:  true,
        Scope:       crud.AllRows[models.Post],
        Authorize:   managePosts,
        Actions:     actions,
    })
}

func managePosts(ctx context.Context, op resource.Operation, post *models.Post) error {
    if err := authorizeEditor(ctx); err != nil {
        return err
    }
    switch op {
    case resource.List, resource.Create, resource.Update, resource.Restore:
        return nil
    case resource.Delete:
        if post != nil && !post.Published {
            return nil
        }
    }
    return resource.ErrForbidden
}
```

One editorial team shares this table. `crud.AllRows` keeps the Laravel
query intact. `managePosts` still checks every operation. If teams own
separate records, [scope the query and authorize each write](organization-fields.md).

Add the resource to the modules in `main.go` once. On the site, keep
`cfg` and all your existing modules, including any custom pages.

```go
modules = append(modules, flint.CRUD(posts()))
panel := flint.New(cfg, modules...)
```

If the site currently passes `flint.Shell()...` inline, give it a name
with `modules := flint.Shell()` first. If it already has `flint.CRUD(...)`,
append `posts()` to that call. For the new project, keep
`adminauth.Module()` and `flint.Dashboard()` and add
`flint.Sidebar(), flint.CRUD(posts())` after them.

The resource supplies its own routes and menu link.

```sh
go run . migrate
SERVER_HOST=127.0.0.1 go run . serve
```

Open **Posts** in the sidebar. Use **New record** to save a draft called
**A weekend by the coast**. Edit its title and save again. Choose **Move
to trash**, confirm, then filter by **Deleted only**. Restore the post and
clear the filter. The edited title should still be there.

## Publish a draft

The title form cannot change `published`. Add a separate server action in
`publish.go`, beside `posts.go`. The handler supplies the new value.
`Writes` limits the columns the action may change.

<!-- source: testdata/first-login/tutorial/publish.go -->
```go
package main

import (
    "context"

    "app/models"

    "github.com/assurrussa/flint"
    "github.com/assurrussa/flint/resource"
)

func publishPost() flint.ActionSpec[models.Post] {
    return flint.Action[models.Post]("publish", "Publish").
        Icon("check").Confirm("Publish this post?").
        Authorize(func(ctx context.Context, post models.Post) error {
            if post.Published {
                return resource.ErrForbidden
            }
            return managePosts(ctx, resource.Update, &post)
        }).
        Writes("published").
        Handle(func(context.Context, models.Post) (map[string]any, error) {
            return map[string]any{"published": true}, nil
        })
}
```

Change `flint.CRUD(posts())` to `flint.CRUD(posts(publishPost()))` in
`main.go`. Restart the server. Open **Row actions** (the three dots),
select **Publish** and confirm.
After a reload the **Published** column shows **Yes**. Both **Publish** and
**Move to trash** disappear because the server checks the saved post.

To put **Publish** directly in each authorized row, use
`flint.CRUD(posts(publishPost().Primary()))`. On a draft, press Enter on
**Publish**, press Escape to cancel and check that focus returns to the
button. Confirm to publish. The action uses the same permission and revision
checks in either position. On a phone, select **Summary** to fit the
title, status and actions on the screen. The full table scrolls horizontally.

Try opening the same draft in two tabs. Change the title in one and try to
publish the old revision in the other. The second request returns HTTP 409.
Refresh the list, check the title and publish the current revision.

To switch clients, stop the server and run the same application with Vue.

```sh
FLINT_CLIENT=vue SERVER_HOST=127.0.0.1 go run . serve
```

## Check the policy

On the site, open the panel as the second staff member. The **Posts**
link is absent. Opening the panel's `/posts` route directly returns 403.
Remove just the posts registration and restart. The route now returns 404
for the editor, the site keeps serving its own pages and the posts remain
in the database.

<details>
<summary>Test the site policy and publication with Laravel Go</summary>

Keep the posts registration for normal use. Place `posts_test.go` beside
`main.go` in the sample site and run `go test -count=1 -run '^TestPublishPost$' .`.
This test uses an isolated SQLite database and Laravel's `ActingAs`.
Adjust the staff table if your policy reads other columns.

<!-- source: testdata/first-login/tutorial/site/posts_test.go -->
```go
package main

import (
    "path/filepath"
    "testing"

    "app/models"

    laravel "go.laravel.com"
    "go.laravel.com/db"
    "go.laravel.com/db/sqlite"
    "go.laravel.com/laraveltest"
    "go.laravel.com/model"

    "github.com/assurrussa/flint"
    flintreact "github.com/assurrussa/flint-assets/react"
)

func TestPublishPost(t *testing.T) {
    panel := flint.New(flint.Config{ClientFS: flintreact.FS(), Authorize: authorizeStaff}, flint.CRUD(posts(publishPost())))
    app := laraveltest.New(t, laravel.Options{
        Drivers: []db.Driver{sqlite.Driver}, Packages: []laravel.Package{panel},
    }, laraveltest.Env(map[string]string{
        "DATABASE_URL":   "sqlite:" + filepath.Join(t.TempDir(), "posts.sqlite"),
        "SESSION_DRIVER": "memory",
    }))
    for _, query := range []string{
        "CREATE TABLE users (id INTEGER PRIMARY KEY, email_verified_at DATETIME, is_staff BOOLEAN, can_publish BOOLEAN)",
        "INSERT INTO users VALUES (1, CURRENT_TIMESTAMP, true, true), (2, CURRENT_TIMESTAMP, true, false)",
        "CREATE TABLE posts (id INTEGER PRIMARY KEY, title TEXT, published BOOLEAN, revision INTEGER, deleted_at DATETIME)",
        "INSERT INTO posts VALUES (1, 'Draft', false, 2, NULL)",
    } {
        if _, err := db.Exec(app.Context(), query); err != nil {
            t.Fatal(err)
        }
    }

    const publish = "/admin/posts/1/actions/publish"
    request := map[string]any{"revision": "2", "confirmed": true}
    staff := app.ActingAs(&models.User{ID: 2})
    staff.PostJSON(publish, request).AssertForbidden()
    editor := app.ActingAs(&models.User{ID: 1})
    editor.PatchJSON("/admin/posts/1", map[string]any{
        "revision": "2", "values": map[string]any{"published": true},
    }).AssertStatus(422)
    editor.PostJSON(publish, map[string]any{"revision": "1", "confirmed": true}).AssertStatus(409)
    editor.PostJSON(publish, request).AssertOK()
    request["revision"] = "3"
    editor.PostJSON(publish, request).AssertForbidden()
    saved, err := model.Query[models.Post]().On(db.From(app.Context()).Writer()).WhereEq("id", 1).WhereEq("revision", 3).
        WhereEq("published", true).WhereEq("title", "Draft").Exists(app.Context())
    if err != nil || !saved {
        t.Fatalf("expected one publication, got %v, %v", saved, err)
    }
}
```

</details>

## Use the parts your application needs

- Keep your own login with a [staff policy](host-application.md).
- For multiple organizations, scope the query to the verified membership
  and authorize every write. The shared table above assumes a single team.
- For an existing create or publish command, follow
  [My posts](forms.md). Your HTTP handler receives the ordinary
  Laravel request, validates input and calls the application's use case.
  The standalone grid and form work without a CRUD registration.
