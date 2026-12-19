# Your first panel

Give employees a **Support** link in the sidebar. It will open a page with
a breadcrumb and a message from the server. The only new code is Go.

Start with the [installation guide](installation.md#install-the-go-module).
Keep your existing Laravel session and staff policy. If your app has no
login route, finish the [independent login setup](installation.md#new-project-without-a-site-login)
before adding this page.

## Add a page

Create `support.go` beside `main.go`. This is the complete file.

<!-- source: testdata/first-login/host/support.go -->
```go
package main

import (
    "go.laravel.com/web"

    "github.com/assurrussa/flint"
)

func support() flint.Module {
    return flint.Module{
        ID: "office.support",
        Routes: flint.Routes{
            flint.Get("/support", help).Renders(flint.InfoPage).
                Menu("support", "Support").Icon("document"),
        },
    }
}

func help(r *web.Request) *web.Response {
    return flint.Info(r, "", "Contact the service desk for access changes.")
}
```

`Get` takes a Laravel Go handler. `Renders` tells Flint which Inertia
component the client must have. `Menu` gives the page a stable ID and
a title. An empty title in `Info` reuses that title. Change "Support" in
one place to update the sidebar, breadcrumb and heading.

### Add a reports page with the embedded Inertia client

A simple Go report can use the same built-in page. Register
`flint.Get("/sales", sales).Renders(flint.InfoPage).Menu("sales", "Sales")`
in `Module.Routes`. Limit access to the intended employees with
`.Policy(viewSales)`. The handler returns the report text.

<!-- source: testdata/first-login/host/reports.go | func sales -->
```go
func sales(r *web.Request) *web.Response {
    return flint.Info(r, "", "Sales reports are available to managers.")
}
```

The [working reports module](routing.md#group-routes-and-enforce-a-policy)
adds a detail page and an API endpoint under the same policy. Use the
[standalone grid](grids.md) for a report with columns and row actions.

<details lang="ru">
<summary>Как добавить страницу отчётов на Go</summary>

Зарегистрируйте
`flint.Get("/sales", sales).Renders(flint.InfoPage).Menu("sales", "Продажи")`.
Ограничьте доступ через `.Policy(viewSales)`. Обработчик `sales` может
вернуть `flint.Info(r, "", body)` с текстом отчёта. Встроенные
клиенты Inertia уже содержат этот экран. Для строк с действиями используйте
`flint.GetGrid`.

</details>

## Mount the panel

In a site that already has a staff sign-in route, use your own
`authorizeStaff` function. Keep your existing bootstrap options and
[site routes](host-application.md). Import `log`, `app/bootstrap` and
`github.com/assurrussa/flint` in `main.go`.

```go
func main() {
    panel := flint.New(flint.Config{
        LoginURL:  "/staff/sign-in",
        Authorize: authorizeStaff,
    }, flint.Shell(support())...)
    if err := panel.Run(bootstrap.Options()); err != nil {
        log.Fatal(err)
    }
}
```

`flint.Shell` returns a slice of modules. The final `...` passes each
module into `flint.New`. You get the dashboard, sidebar, breadcrumbs,
navigation search and the Support page. No resource registration, migration
or JavaScript build is needed for this page.

### Using separate administrator accounts

If you followed the new project guide, keep the same login module and
replace the single dashboard registration with the shell. Preserve your
existing `Client` and `BasePath` settings.

```go
modules := flint.Shell(flint.IndependentAuth(), support())
panel := flint.New(cfg, modules...)
```

### Keeping the Laravel lifecycle

If your host calls `laravel.Run` itself, append the panel to the existing
packages before startup. Register it once. Keep the web routes and middleware
on the original options.

```go
options := bootstrap.Options()
options.Packages = append(options.Packages, panel)
laravel.Run(options)
```

When you add workers or background services, review the [module
lifecycle](modules.md) and [HTTP service setup](installation.md#running-http-services).

## Open the page

Run `go run . serve` and visit `/admin/support`. Try these checks.

1. As a guest, follow the redirect to the configured login.
2. As an admitted employee, open **Support**. The heading and the message
   should appear in the same layout as the dashboard.
3. On a host with staff admission, sign in as a customer. A direct request
   should return 403.
4. Set `BasePath` to `"/office"` and `Client` to `flint.Vue`. Restart and
   open `/office/support`. The application sign-in URL stays the same.

To remove the page, remove `support()` from `Shell` and restart the
application. The page, sidebar entry and search result disappear together.

Next, [add a named route](routing.md), [group related pages](navigation.md)
or [build a list and form with your own handlers](standalone-forms.md).
