# Flint

Build an admin panel in Laravel Go. Flint supplies a shared Inertia layout,
navigation, dashboards, data grids and forms. Your application keeps its
routes, sign-in, validation, transactions and business logic.

[Documentation](https://assurrussa.github.io/flint/) ·
[Getting started](https://assurrussa.github.io/flint/docs/installation) ·
[API reference](https://assurrussa.github.io/flint/reference/packages) ·
[Context7](https://context7.com/assurrussa/flint) ·
[Markdown for AI](https://assurrussa.github.io/flint/llms.txt)

![Flint starter dashboard with orders, metrics and shortcuts](docs/starter-dashboard-react.png)

## Start here

Use Go 1.27.5 with Laravel Go v0.4.0. The Go module includes both React
and Vue. The embedded clients work without a Node build.

[Install Flint v1.0.0-rc.1](docs/installation.md#install-the-go-module)
and choose the [optional adapters](docs/integrations.md#install-matching-versions)
you need at `v0.1.0-rc.1`. See the [release notes](https://github.com/assurrussa/flint/releases/tag/v1.0.0-rc.1)
before upgrading from an earlier preview.

| Your starting point | First step |
| --- | --- |
| New Laravel Go project | [Install Flint and create an owner](docs/installation.md#new-project-without-a-site-login). The Laravel welcome page has no login. |
| Existing site | [Use the site's session and a staff policy](docs/host-application.md). |
| Local evaluation | Run `make minimal-react` or `make minimal-vue` from this checkout. Open the address printed in the terminal. |
| A complete working app | [Run the starter](examples/starter#run-the-example) with independent accounts, roles and sample records. |

## Add Flint to a Laravel application

After [installing Flint](docs/installation.md), use the site's login URL
and an admission policy that checks the verified principal.

```go
panel := flint.New(flint.Config{
    LoginURL: "/staff/sign-in",
    Authorize: policies.PanelPrincipal,
}, flint.Shell()...)
return panel.Run(bootstrap.Options())
```

`flint.Shell()` adds a dashboard, sidebar, breadcrumbs and navigation search.
The default panel lives at `/admin`. Set `Client: flint.Vue` for Vue or
`BasePath: "/office"` to [move the panel](docs/configuration.md#change-the-panel-base-path-from-admin-to-office).
The [minimal application](examples/minimal) shows how to mount a module
beside an existing site.

## Keep your own handlers

Pass an ordinary Laravel Go handler and a policy to the
[posts module](testdata/docs/office/posts.go). Add the resulting module
to `flint.Shell(...)`.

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

`GetGrid` and `GetForm` tell the embedded client which page to render.
`Menu` puts the list in navigation. `Child` gives the form a breadcrumb
and return link. The POST handler can bind a request, validate it and pass
a DTO to an application use case.
[Follow the request through My posts](docs/standalone-forms.md) for
separate create, update, trash and restore handlers.

## Optional model-backed CRUD

When you want Flint to handle standard operations, [declare a model
resource](docs/resources.md) with its fields, scope and policy. Work through
[the posts tutorial](docs/posts-tutorial.md) to add a custom publish action.
A panel can combine resources and independent pages.

## Compose the panel

| Task | Guide |
| --- | --- |
| List records or render a form without CRUD | [DataGrid](docs/grids.md) and [Form](docs/forms.md) |
| Add permissions, scoped roles or staff profiles | [Access](docs/access.md) and [staff profiles](docs/staff-profiles.md) |
| Build a dashboard and global search | [Widgets and search providers](docs/dashboard.md) |
| Deliver updates in the background | [Notification center](docs/notification-center.md) and [operations](docs/background-operations.md) |
| Add file fields or a rich text editor | [Files and images](docs/resource-files.md) and [rich text](docs/rich-text.md) |
| Configure colors and personal views | [Workspace](docs/workspace.md) |
| Build a custom client or use standalone controls | [Component gallery](docs/component-gallery.md) and [React and Vue SDK](docs/sdk.md) |
| Call panel operations from a job | [Go API guide](docs/go-api.md#work-outside-a-page-request) |
| Share an admin package between applications | [Two hosts, one back office](docs/backoffice.md) |

Browse the [complete guide](docs/index.md), [Artisan commands](docs/cli.md)
and [upgrade instructions](docs/upgrading.md). For a coding assistant,
use the [Context7 library](docs/context7.md) `/assurrussa/flint`.

## Build a panel with custom components

[Prepare the SDK](docs/sdk.md#prepare-and-build) for the selected client.
The [gallery](docs/component-gallery.md) lets you try each component and
copy the React or Vue example.

## Call panel operations from Go

### Read a registered resource

[Read a record or list a page](docs/go-api.md#read-a-registered-resource)
using the calling employee's identity and resource scope.

### Update a registered resource

[Submit changes](docs/go-api.md#update-a-registered-resource) with the
current revision and handle conflicting edits.

## Build and check Flint

See [development setup and database fixtures](CONTRIBUTING.md#build-and-check-flint).
Use `make check-fast` during development, `make check` before submitting
and `make check-all` for the SQL matrix.

### Quick checks during development

[Choose a focused check](CONTRIBUTING.md#quick-checks-during-development)
for Go, clients, generated assets or documentation.

### Full checks before integration

[Run the complete checks](CONTRIBUTING.md#full-checks-before-integration)
with dedicated test databases.

## Contributing

[Report a bug](https://github.com/assurrussa/flint/issues/new) with the Flint
revision, the client and a minimal reproduction. For vulnerabilities, use
[private security reporting](SECURITY.md) and keep details out of public issues.

See [CONTRIBUTING.md](CONTRIBUTING.md) for local development and pull request
checks. The [resource example](examples/laravel-resource) is a good starting
point for changes to lists, forms, or fields.

## License

Flint's own code is licensed under the [MIT License](LICENSE).
Third-party code and assets retain their respective licenses.
