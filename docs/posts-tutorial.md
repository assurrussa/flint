# Build a posts panel

Create a draft, edit its title, move it to the trash, restore it and publish it.
The same Go code serves the embedded React and Vue clients. This example uses
one editorial team. Every independent administrator can edit posts. Only
drafts can be published or moved to the trash.

<details lang="ru">
<summary>Как создать и опубликовать первый пост</summary>

Установите Flint в новый проект Laravel Go, добавьте таблицу и модель `Post`.
В форме можно изменить только заголовок. Для публикации откройте меню строки и
выберите **Publish**. Сервер проверит право на операцию и текущую версию записи.

</details>

## Install the panel

Start with Go 1.27.5, Git and a fresh PostgreSQL database. In a new directory
run the following commands. If you already followed [Installation](installation.md#new-project-without-a-site-login),
keep your application, key and account and [add the table](#add-the-posts-table).

```sh
git clone --branch v0.4.0 --depth 1 https://github.com/laravel/go.git newsroom
cd newsroom
cp .env.example .env
```

Set `DATABASE_URL` in `.env` to your empty database. Use
`APP_URL=http://127.0.0.1:8000` and `SESSION_DRIVER=database`. Generate the
application key once and install Flint.

```sh
go run . key:generate
go get github.com/assurrussa/flint@v0.0.0-20261219125403-59905a4f0bf9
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
)

func main() {
    panel := flint.New(flint.Config{
        Client:   flint.Client(os.Getenv("FLINT_CLIENT")),
        BasePath: os.Getenv("FLINT_BASE_PATH"),
    }, flint.IndependentAuth(), flint.Dashboard())
    if err := panel.Run(bootstrap.Options()); err != nil {
        log.Fatal(err)
    }
}
```

```sh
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

    "go.laravel.com/model"

    "github.com/assurrussa/flint"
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
        Concurrency: flint.Concurrency{RevisionColumn: "revision"},
        SoftDelete:  true,
    }, flint.ModelOptions[models.Post]{
        Scope: func(_ context.Context, query *model.Builder[models.Post]) *model.Builder[models.Post] {
            return query // One editorial team shares this table.
        },
        Authorize:     managePosts,
        RecordActions: actions,
    })
}

func managePosts(ctx context.Context, op resource.Operation, post *models.Post) error {
    user, ok := flint.PrincipalFrom(ctx)
    if !ok || user.Namespace != "flint-admin" {
        return resource.ErrForbidden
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

Replace the module list at the end of the `flint.New` call in `main.go`.
Pass `flint.IndependentAuth(), flint.Dashboard(), flint.Sidebar(), flint.CRUD(posts())`.
There is no additional route or menu entry to register for this resource.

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

func publishPost() flint.RecordAction[models.Post] {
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

To switch clients, stop the server and run the same application with Vue.

```sh
FLINT_CLIENT=vue SERVER_HOST=127.0.0.1 go run . serve
```

## Use the parts your application needs

- Keep your own login with a [staff policy](host-application.md).
- For multiple organizations, scope the query to the verified membership
  and authorize every write. The shared table above assumes a single team.
- For an existing create or publish command, follow
  [My posts](standalone-forms.md). Your HTTP handler receives the ordinary
  Laravel request, validates input and calls the application's use case.
  The standalone grid and form work without a CRUD registration.
