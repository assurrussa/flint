# Flint module lifecycle

A host registers Flint once with Laravel and passes the features it wants to `NewWithModules`. For a runnable one-file integration and a module with its own handler, start with [the minimal example](../examples/minimal). To exercise features together, use [the full starter](../examples/starter).

| Option | Installs or requires |
| --- | --- |
| `NewWithModules(config)` alone | Panel shell and explicit host admission; no Flint tables when storage features are absent |
| Dashboard, CRUD, Sidebar, Search, Breadcrumbs, Version | Selected routes, navigation, components or model registrations. The host owns its model schema |
| PersonalTheme, Locale, ProjectAppearance | Independent controls and their own Laravel migrations |
| Settings and Profile | UI and slots; independent authentication supplies a profile with sign-out if the host has not provided one |
| AccessConfig and Access | AccessConfig installs the authorization runtime and, with the built-in source, its schema; `Access()` adds the operator UI |
| IndependentAuth + optional AdminSSO | Separate admin accounts and sessions; external login is used only if an adapter was supplied |
| NotificationPreferencesConfig | Stored settings and native Laravel delivery resolution; Headless omits the built-in page. A mail or Telegram transport is always separate |

Disabling a module is a configuration change at startup, not dynamic code unloading. Disabled features do not publish their routes or navigation. Their tables are not removed. The standard React/Vue bundles can include components the current panel does not use.

## Schema and deployment

Use ordinary Laravel migrations. A module may list another module in `Requires` to enforce presence and registration order. Laravel applies migrations by **migration name** across the application, not by module registration order. A migration that depends on another table must sort after the migration creating the table. Test an empty database and a normal upgrade whenever adding a dependency; do not rename applied migrations to reorder them.

For the single-replica Dokploy starter, auto-migration is enabled by default and blocks HTTP startup until Laravel's `migrate --force` succeeds. With `FLINT_AUTO_MIGRATE=false`, the operator or a release job must run that command before serving. Do not run migrations in module registration, a request handler, or a Laravel tick. Use the same Laravel migration ledger and locks, with no automatic demo seeding or destructive rollback. For multiple replicas prefer a dedicated release job.

## Optional server services

Laravel package registration and CLI commands do not start Flint workers. For a server with RBAC or independent admin accounts, the host may opt into the optional wrapper after migrating:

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
