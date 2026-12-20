# Add a panel to an existing Laravel Go application

First [install the Go module](installation.md#install-the-go-module).
Keep the application's login, sessions and `laravel.Options`. Start with
the embedded client. The [minimal app](../examples/minimal/main.go) runs
the host website and the panel in one process.

For a single page, begin with [Your first panel](first-panel.md). The example
below adds a reporting section with several routes and a shared policy.

## Mount a shell

```go
panel := flint.New(flint.Config{
    LoginURL: "/staff/sign-in",
    Authorize: policies.PanelPrincipal,
}, flint.Shell(reports.Module())...)
return panel.Run(bootstrap.Options())
```

`Authorize` receives the context and a verified `flint.Principal`. Return
`resource.ErrForbidden` for a visitor who cannot enter. With Laravel Auth,
Flint already knows how to resolve the signed-in user. An application with
a different session can supply `ResolvePrincipal`.

`Shell` installs a dashboard, sidebar, breadcrumbs and navigation search.
It adds no tables. To choose each part individually, pass the modules
directly to `flint.New`. To include the model-backed resource engine, add
`flint.CRUD(...)` or start from `flint.StandardModules()`.

![The minimal host's React dashboard with a shortcut to its own module](host-dashboard-react.png)

The [same module on Vue](host-page-vue.png) opens under the host's
`/office` prefix. The resource section appears only when the viewer has
resource links. A standard breadcrumb to the parent also serves as the
return link on built-in info and standalone form pages.

An application that already owns the Laravel lifecycle can register
`panel` in `laravel.Options.Packages`. See the [module lifecycle](modules.md)
before adding services that start and stop with the HTTP process.

<details lang="ru">
<summary>Как пустить в панель сотрудников через логин сайта</summary>

Оставьте регистрацию маршрутов сайта и сессии в Laravel Go. Задайте адрес входа в
`Config.LoginURL`, а в `Config.Authorize` проверьте сотрудника по подтверждённой личности.
Проверьте вход с обычной учётной записью сайта и прямую ссылку на закрытую страницу.

</details>

## Declare a section once

This module uses `github.com/assurrussa/flint`, its `dashboard` package
and `go.laravel.com/web`. The application supplies a policy and two handlers.
The landing page uses the built-in text component, so this example needs no
client build.

```go
func Module() flint.Module {
    const id = "reports.sales"
    return flint.Module{
        ID: id,
        Navigation: []flint.Navigation{flint.MenuGroup("reports", "Reports")},
        Routes: flint.Prefix("/sales",
            flint.Get("/", index).Name("office.sales").Renders(flint.InfoPage).
                Menu(id, "Sales").Under("reports").Icon("document"),
            flint.Get("/{id}/totals", totals).API(),
        ).Policy(viewSales),
        Widgets: []flint.DashboardWidget{
            dashboard.Actions("shortcuts", "Quick links").Items(
                dashboard.Link(id, "Sales"),
            ),
        },
    }
}

func index(r *web.Request) *web.Response {
    return flint.Info(r, "", "Choose a reporting period in your account.")
}
```

- With an empty title, `Info` reuses the menu title. The host supplies
  the body. The same title default applies to `RenderGrid` and `RenderForm`.
- `viewSales(*web.Request) error` applies to both routes. The same
  decision governs the link, menu group, search result and shortcut.
  The totals handler must still check access to the requested record.
- `Name` registers an application-wide Laravel route. From a website
  handler, use `urls.Route(r, "office.sales")` or
  `web.RedirectRoute("office.sales")`. Changing `BasePath` to `"/office"`
  moves the endpoint to `/office/sales`. Keep `flint.` names for the panel.
  Inside a read-only view use `flint.PanelURL` and `flint.PanelMutationURL`
  for the current, possibly restricted, mount.
- `API()` serves the handler's response without building navigation or
  Inertia props. Use it for JSON and downloads inside the panel. Admission,
  policies, middleware and CSRF checks still apply. Register public APIs and
  site routes on Laravel's router.
- `WithMiddleware` accepts ordinary Laravel middleware after the module's
  middleware. Use `Policy` for a rule that must also hide a link. Check the
  [read-only requirements](access.md) before enabling role preview.

## Choose what Flint renders

| Application need | Entry point | Application responsibility |
| --- | --- | --- |
| A dashboard card or shortcut | [Dashboard builders](navigation-dashboard.md) | Choose the data source and scope it to the viewer |
| A list and a form over existing handlers | [RenderGrid and RenderForm](standalone-forms.md) | Requests, validation, DTOs, use cases and responses |
| Conventional model management | [Model and CRUD](../README.md#optional-model-backed-crud) | Model, fields, access, scopes and write lifecycle |
| A custom Inertia screen | [PageWith or Get and Renders](custom-pages.md) | Supply the component and its data |
| A static custom Inertia screen | `flint.Inertia("/help", "App/Help")` | Register the component in the chosen client |
| A notification history | [NotificationCenter](notification-center.md) | Choose recipients, delivery and retention |

`Renders` registers the component dependency even when the route has no
menu entry. Reserve `Module.Pages` for extra components selected dynamically
and for a custom root. The panel verifies the selected client on startup.

## Running HTTP services

Registering `panel` in `options.Packages` fits a host that owns the lifecycle.
To let Flint manage the panel's HTTP services, use `return panel.Run(options)`
at your command entry point. It registers the package, dispatches Laravel's
commands and joins the services before closing the app. Only a serving HTTP
host starts them. Migrations, console commands and queue workers do not.

If the application calls `app.Serve` directly, wrap it once with
[`panel.RunServerRuntime`](modules.md#optional-server-services). Both paths
manage Access, the independent login mail worker and SSO readiness when
configured. Starting those services again in the host would duplicate work.

### Keep list policies efficient

Create the lookup once during panel composition with
`lookup := laravel.OnceFor(loadStaff)`. Key it by the verified Flint principal
and any tenant that affects the read. Share directory reads within the
current HTTP request and check each row independently.
See [Measure list policies](access.md#measure-list-policies).

## Add roles only when needed

Keep the host policy, or [install Access](access.md#move-an-existing-site-to-access)
and use `.Can("sales.view")` on a route or a group. Access discovers these
keys during registration. No second list of route permissions is needed.
A group requirement and the individual route's checks must all pass.

```go
routes := flint.Prefix("/sales",
    flint.Get("/", index).Renders(flint.InfoPage).Menu("sales", "Sales"),
    flint.Post("/export", export).Can("sales.export").API(),
).Can("sales.view")
```

Use `flint.Can(r, "sales.export")` to decide whether to offer the export
on the sales page. Use `flint.CheckPermission` when a handler needs to
distinguish denial from an unavailable permission service. Check the
operation and its data scope on the server for every write.

The [host tests](../routes_test.go) exercise both root and nested mounts,
ordinary Laravel links, menu filtering and direct requests with only one
of the two required permissions. [My posts](standalone-forms.md) shows
the whole write flow with both clients. Its list and forms reuse their route
titles. [One host catalog](standalone-forms.md#translate-the-host-screens)
also translates the navigation, dashboard headings and shortcuts, field
labels and Laravel error messages. Lists and dashboard feeds keep their
record values unchanged.
