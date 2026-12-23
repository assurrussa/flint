# Flint

Build an admin panel in Laravel Go. Flint provides a composable Inertia shell,
navigation, dashboards, DataGrids, forms, RBAC, independent auth and optional
model-backed CRUD — while your application keeps ownership of its routes,
authentication, validation, database transactions and business logic.

[Documentation (EN)](https://assurrussa.github.io/flint/) ·
[Документация (RU)](https://assurrussa.github.io/flint/ru/) ·
[Quickstart](https://assurrussa.github.io/flint/docs/installation) ·
[API reference](https://assurrussa.github.io/flint/reference/packages) ·
[Context7](https://context7.com/assurrussa/flint) ·
[llms.txt](https://assurrussa.github.io/flint/llms.txt)

![Flint starter dashboard with orders, metrics and shortcuts](docs/starter-dashboard-react.png)

## Start here

Requires Go 1.27.5 and Laravel Go v0.5.0. React 19 and Vue 3.5 clients have full
feature and SDK parity (285 exports each). Prebuilt client bundles live in the
zero-dependency `github.com/assurrussa/flint-assets` module so Go-only apps need
no Node.js build.

[Install Flint v1.0.0](docs/installation.md#install-the-go-module) and add
only the [optional adapters](docs/integrations.md#install-matching-versions)
you need at `v0.1.0`.

| Your starting point | First step |
| --- | --- |
| New Laravel Go project (5-minute SQLite Quickstart) | [Install Flint and create an owner](docs/installation.md#new-project-without-a-site-login) |
| Existing Laravel Go site | [Mount Flint with your staff policy](docs/host-application.md) |
| Local preview from this repo | Run `make minimal-react` or `make minimal-vue` |
| Full showcase app | [Run the starter](examples/starter#run-the-example) (auth, RBAC, catalog, queues, uploads, realtime) |

## Add Flint to a Laravel Go application

Install `flint` and `flint-assets` (or scaffold directly before wiring Flint with
`go run github.com/assurrussa/flint/cmd/flint install`), keep your site's login
route, and provide an explicit staff admission policy:

```go
panel := flint.New(flint.Config{
    ClientFS:  flintreact.FS(),
    LoginURL:  "/staff/sign-in",
    Authorize: policies.PanelPrincipal,
}, flint.Shell()...)
return panel.Run(bootstrap.Options())
```

Pass `ClientFS: flintreact.FS()` (or `Client: flint.Vue, ClientFS: flintvue.FS()`)
from `github.com/assurrussa/flint-assets/{react,vue}` for zero-Node prebuilt UI,
or point `ClientFS` / `Vite` at your own custom client workspace. `flint.Shell()`
registers the dashboard, sidebar, breadcrumbs and global search under `/admin`
(configurable via `BasePath`). See [examples/minimal](examples/minimal).

## Keep your own handlers

Mount ordinary Laravel Go handlers alongside your policies using `flint.GetGrid`,
`flint.GetForm`, `flint.Prefix` and `flint.Module` ([posts module](testdata/docs/office/posts.go)):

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

`GetGrid` and `GetForm` render built-in Inertia screens without registering
CRUD. `Menu` registers the sidebar entry, `Child` wires breadcrumbs and return
links, and your POST handler owns request binding, validation and use cases.
See [Posts with your own handlers](docs/standalone-forms.md).

## Optional model-backed CRUD

When you want conventional resource screens, [declare a typed model resource](docs/resources.md)
with unified `flint.Model[T](flint.Resource[T]{...})`: explicit fields
(`Text`, `Select`, `KeyValue`, `Color`, lazy `Markdown`/`Code`, `JSONRepeater`,
`Tags`, `RichText`, files, `ColSpan`, `Summarize` table totals), multi-value
`WhereIn` filters, rich `When` rules, 3-mode `SoftDelete` with `ForceDelete`,
two-mode record actions (`.Writes(...)` and `.Effect(...)`), native relationships
(`BelongsTo` with `+ Create` modal, `BelongsToMany` with editable `PivotFields`,
`MorphToSelect`, `MorphMany`), scopes, policies and per-actor/per-record dynamic
field visibility (`AuthorizeFields` / `AuthorizeRecordFields`). See the
[posts tutorial](docs/posts-tutorial.md) or
[Order fields by role and organization](docs/organization-fields.md).

## Compose the panel

| Task | Guide |
| --- | --- |
| List records or render a form without CRUD | [DataGrid](docs/grids.md) and [Form](docs/forms.md) |
| Add roles, scoped permissions and read-only role preview | [Access](docs/access.md) and [Staff profiles](docs/staff-profiles.md) |
| Hide or lock resource fields per role or record | [Dynamic field policies](docs/organization-fields.md) |
| Add independent login, MFA, SSO and invitations | [Independent auth](docs/admin-auth.md) and [Invitations](docs/admin-invitations.md) |
| Build dashboards, widgets and global search | [Dashboard](docs/dashboard.md) and [Navigation](docs/navigation-dashboard.md) |
| Deliver inbox notifications and queued exports/imports | [Notification center](docs/notification-center.md) and [Background operations](docs/background-operations.md) |
| Add file uploads, galleries and RichText | [Files and images](docs/resource-files.md) and [Rich text](docs/rich-text.md) |
| Customize pages, fields or widgets with Vite HMR | [Custom pages](docs/custom-pages.md), [Client SDK](docs/sdk.md) and [Component gallery](docs/component-gallery.md) |
| Scaffold code and check deployments via Artisan | [Artisan CLI commands](docs/cli.md) |
| Call panel operations programmatically from Go | [Go API guide](docs/go-api.md#work-outside-a-page-request) |
| Share a module or panel across applications | [Two hosts, one back office](docs/backoffice.md) |

Browse the [complete English guide](docs/index.md), the
[Russian guide](docs/ru/index.md), [Artisan commands](docs/cli.md) and
[Upgrading Flint](docs/upgrading.md). For AI assistants, use Context7
`/assurrussa/flint` ([guide](docs/context7.md)).

## Build a panel with custom components

Scaffold a React or Vue workspace with `go run github.com/assurrussa/flint/cmd/flint install --ui`
(or `go run . flint:install --ui`), run `npm run dev` for Vite HMR in `APP_ENV=local`,
and drop pages, fields, cells or widgets into `pages/`, `fields/`, `cells/` and
`widgets/` for auto-discovery. Build dashboards and custom screens with layout
primitives (`Columns`, `Stack`, `DescriptionList`), `FieldRenderer`, zero-dependency
`<Chart>`, `<MetricCard>`, `Card`, Top-Layer `Popover`/`DropdownMenu`, `EmptyState`,
`Skeleton`, open SVG icons (`registerIcons` / `Config.Icons`), custom `Cmd+K`
commands (`registerSearchCommands`) and standalone `notify()` (with Toast Undo
actions) / `confirmAction()`. See [Client SDK](docs/sdk.md#prepare-and-build)
and the [component gallery](docs/component-gallery.md).

## Call panel operations from Go

### Read a registered resource

[Read a record or list a page](docs/go-api.md#read-a-registered-resource)
through `panel.Records()` using the caller's verified principal and scope.

### Update a registered resource

[Submit changes](docs/go-api.md#update-a-registered-resource) with optimistic
revision checks and conflict handling.

## Build and check Flint

See [development setup and database fixtures](CONTRIBUTING.md#build-and-check-flint).
Use `make check-fast` while iterating, `make check` before opening a PR and
`make check-all` (or `make check-all-docker`) for the full SQLite/PostgreSQL/MySQL matrix.

### Quick checks during development

[Choose a focused check](CONTRIBUTING.md#build-and-check-flint) for
Go, clients, generated assets or documentation.

### Full checks before integration

[Run the complete checks](CONTRIBUTING.md#additional-targeted-checks) with
dedicated test databases.

## Contributing

[Open an issue](https://github.com/assurrussa/flint/issues/new/choose) with your
Flint version, client (`react` or `vue`) and a minimal reproduction. Report
security issues privately via [SECURITY.md](SECURITY.md).

See [CONTRIBUTING.md](CONTRIBUTING.md) and [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md).

## License

Flint is open-source software licensed under the [MIT License](LICENSE).
See [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) for bundled third-party licenses.
