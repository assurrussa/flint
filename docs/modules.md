# Flint module lifecycle

A host registers Flint once with Laravel and passes the features it wants to `NewWithModules`. For a runnable one-file integration and a module with its own handler, start with [the minimal example](../examples/minimal). To exercise features together, use [the full starter](../examples/starter).

| Option | Installs or requires |
| --- | --- |
| `StandardModules()` | Dashboard, CRUD, sidebar, breadcrumbs and search. The host supplies authentication and panel admission |
| `NewWithModules(config)` alone | Panel shell and explicit host admission; no Flint tables when storage features are absent |
| Dashboard, CRUD, Sidebar, Search, Breadcrumbs, Version | Selected routes, navigation, components or model registrations. The host owns its model schema |
| PersonalTheme, Locale, ProjectAppearance | Independent controls and their own Laravel migrations |
| Settings and Profile | UI and slots; independent authentication supplies a profile with sign-out if the host has not provided one |
| AccessConfig and Access | AccessConfig installs the authorization runtime and, with the built-in source, its schema; `Access()` adds the operator UI |
| IndependentAuth + optional AdminSSO | Separate admin accounts and sessions; external login is used only if an adapter was supplied |
| NotificationPreferencesConfig | Stored settings and native Laravel delivery resolution; Headless omits the built-in page. A mail or Telegram transport is always separate |

Disabling a module is a configuration change at startup, not dynamic code unloading. Disabled features do not publish their routes or navigation. Their tables are not removed. The standard React/Vue bundles can include components the current panel does not use.

Use the standard modules in an existing Laravel application:

```go
modules := append(flint.StandardModules(), catalog.Module())
panel := flint.NewWithModules(flint.Config{AuthorizePrincipal: policies.Staff}, modules...)
return panel.Run(options)
```

The same constructor accepts individually selected modules. Add
[resumable uploads](../integrations/gouploads) through an optional module
and declare fields on the resources that accept them.

## Extending Flint and Laravel

**For a model-backed list or form**, return a Flint module from your Go package.
Keep the model declaration with its scope and write policy. A suppliers
package can return its existing `flint.Model` registration in `Module.Resources`.

```go
func Module() flint.Module {
    return flint.Module{
        ID:        "catalog.suppliers",
        Resources: []flint.Registration{supplierResource()},
    }
}
```

The host selects the modules and installs CRUD once.

```go
panel := flint.NewWithModules(config, suppliers.Module(), flint.CRUD(), invoices.Module())
```

Both resources use the built-in React or Vue screens. The host can also pass
its own registrations to `flint.CRUD(...)`. Each resource key must be unique
across the panel. Removing a contributor and restarting removes access to its
resources through panel routes and Go operations. Its stored records survive.
If an enabled RichText field uses an attachment resource from that contributor,
also remove the field's attachment binding or disable the module that declares
the field. Flint checks these references at startup.
The [independent starter](../examples/starter/bootstrap/catalog.go) uses one
CRUD module for its optional product catalogue and posts with attachments.

**For a custom screen**, declare its route in a Flint module. Import `Shell`
from `@assurrussa/flint-react` or `@assurrussa/flint-vue`. For a standalone
grid, import `DataGrid` from the same SDK's `/datagrid` entry point. The host
registers the page with `flintBuild` from `/build` and supplies the resulting
Vite build through `Config.ClientFS`. Follow [Add an admin page](custom-pages.md)
for a working list and detail page in each client.

**For a Laravel service or driver**, install a `laravel.Package` in the host's
`laravel.Options.Packages`. In its `Register` method, use the Laravel registrar
for the subsystem you extend. For example, [NotifyHub](../notifyhub/channel.go)
adds a notification channel with `NotificationChannels`. The host can use it
wherever it sends Laravel notifications. Independent account security mail has
its own [delivery configuration](admin-auth.md#configure-mail-and-authhub).

## Add a page

For the complete setup, including the Vite registry and React or Vue shell,
follow [Add an admin page](custom-pages.md).

Give the normal module route a title and a stable navigation ID. There is no
second path declaration or separate registration in `Module.Pages`:

```go
reports := flint.Module{
    ID: "app.reports",
    Routes: []flint.Route{
        (flint.Route{Method: http.MethodGet, Path: "/reports", Page: "Reports/Index"}).
            WithNavigation(flint.Navigation{ID: "app.reports", Title: "Reports"}),
        (flint.Route{Method: http.MethodGet, Path: "/reports/{report}", Page: "Reports/Show", Handler: showReport}).
            WithNavigation(flint.Navigation{
                ID: "app.reports.show", Title: "Report details", Parent: "app.reports", Hidden: true,
            }),
    },
}
```

Pass `reports` to `NewWithModules` and register the two components in the
chosen Inertia client. Without a handler Flint renders the declared component.
For a page using `Sidebar()` and `Breadcrumbs()`, Flint uses the declared parent
to build the trail and active link. It defaults to the panel home, regardless
of the URL prefix. A hidden page participates in the trail without appearing in
the menu; parameterized routes must be hidden. A parameterized ancestor appears
as a label when the current route supplies its parameters and its policy allows
access. Flint does not infer a URL for that ancestor. To render a Back button in
a custom page, pass `flint.PanelBack(r)` from the handler and use its URL when
nonempty. Flint uses the nearest accessible ancestor with a link, not browser
history.

The route's existing `Permission` or `Authorize` protects both direct access
and its link. A parent is navigation, not inherited access control: protect an
individual report in its own handler or policy. POST actions and redirects can
continue to reference an existing destination without declaring another page.
Existing `Route` and `Navigation` declarations keep working.

## Schema and deployment

Use ordinary Laravel migrations. A module may list another module in `Requires` to enforce presence and registration order. Laravel applies migrations by **migration name** across the application, not by module registration order. A migration that depends on another table must sort after the migration creating the table. Test an empty database and a normal upgrade whenever adding a dependency; do not rename applied migrations to reorder them.

For the single-replica Dokploy starter, auto-migration is enabled by default and blocks HTTP startup until Laravel's `migrate --force` succeeds. With `FLINT_AUTO_MIGRATE=false`, the operator or a release job must run that command before serving. Do not run migrations in module registration, a request handler, or a Laravel tick. Use the same Laravel migration ledger and locks, with no automatic demo seeding or destructive rollback. For multiple replicas prefer a dedicated release job.

## Optional server services

Laravel package registration and ordinary CLI commands do not start Flint workers.
Use `panel.Run(options)` to dispatch normal Laravel commands and start the
configured Flint services during the native HTTP lifecycle. For an application
that calls `app.Serve` directly, wrap its serving function after migrating:

```go
// Construct app with laravel.New(options) and defer app.Close() in the host.
err := panel.RunServerRuntime(app.Context(ctx), func(ctx context.Context) error {
    return app.Serve(ctx, ":8080")
})
```

The helper starts and joins only configured Flint services around the host's serving function. It does not run migrations, replace Laravel's server or register a queue or transport. Hosts with custom orchestration can still use `StartAccess` / `StopAccess` and the individual auth helpers. Use `AccessReady()` and `AuthMailReady()` in the host's readiness check when applicable. Select the actual serve branch before calling this helper; a one-off console command must not start workers.


## Optional workflow packages

Use Laravel Go Workflows to coordinate multi-step application processes.
The [administrator invitation workflow](admin-invitations.md) is an opt-in
package for applications that provide an invitation lifecycle. It is separate
from the panel, authentication, and DataGrid; installing Flint alone
does not start a workflow or a worker.
