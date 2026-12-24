# Flint module lifecycle

A host registers Flint once with Laravel and passes the features it wants to `flint.New`. For a runnable one-file integration and a module with its own handler, start with [the minimal example](../examples/minimal). To exercise features together, use [the full starter](../examples/starter).

| Option | Installs or requires |
| --- | --- |
| `Shell(modules...)` | Dashboard, sidebar, breadcrumbs, navigation search and the supplied modules. [Example with host handlers](host-application.md) |
| `StandardModules()` | Dashboard, CRUD, sidebar, breadcrumbs and search. The host supplies authentication and panel admission |
| `flint.New(config)` alone | Panel shell and explicit host admission; no Flint tables when storage features are absent |
| [Standalone grid and form](standalone-forms.md) | Use `flint.Prefix`, `Get`, `Menu` and `Child` on ordinary module routes. The host handles submissions |
| Dashboard, CRUD, Sidebar, Search, Breadcrumbs, Version | Selected routes, navigation, components or model registrations. The host owns its model schema |
| [NavigationBadges](#sidebar-icons-counts-and-labels) | Optional icons and host-supplied counts or labels for visible sidebar links |
| [Workspace](workspace.md) | Per-account views, display, navigation and widget settings with one migration |
| [BackgroundOperations](background-operations.md) | Personal operation history, background exports and imports. Requires a durable Laravel queue, private disk and worker |
| [analytics.New](../integrations/analytics/README.md) | Site reports with a per-site read policy. Configured sources install migrations, a scheduled refresh and a Laravel queue job. Requires a durable queue and worker. Optional Google OAuth adds connection routes and encrypted storage |
| [flintmcp.New](mcp.md) | Personal keys and the local `flint:mcp` command for reads and optional proposals. Requires independent authentication, built-in Access, Settings and registered models |
| [flintmcp.Remote](remote-mcp.md#embed-the-integration) | OAuth clients over HTTPS, optionally alongside stdio in one module. Requires the same panel features, a token verifier and an account binding. Both transports require the journal and versioned model history for proposals |
| [RecordNavigation, DashboardWidgets](navigation-dashboard.md) | Resource search, badge refresh and dashboard providers selected by the host |
| PersonalTheme, Locale, ProjectAppearance | Independent controls and their own Laravel migrations |
| Settings and Profile | UI and slots; independent authentication supplies a profile with sign-out if the host has not provided one |
| Access | `flint.Access(cfg)` installs the authorization runtime, its schema (with the built-in source) and operator UI (`Headless: true` omits the UI; `Administrators: true` adds the administrator directory) |
| IndependentAuth | `flint.IndependentAuth(cfg)` adds separate admin accounts, sessions, MFA, invitations, optional SSO and default profile |
| NotificationPreferences | `flint.NotificationPreferences(cfg)` adds stored settings and native Laravel delivery resolution; `Headless` omits the built-in page. A mail or Telegram transport is always separate |

Disabling a module is a configuration change at startup, not dynamic code unloading. Disabled features do not publish their routes or navigation. Their tables are not removed. The standard React/Vue bundles can include components the current panel does not use.

Use the standard modules in an existing Laravel application:

```go
modules := append(flint.StandardModules(), catalog.Module())
panel := flint.New(flint.Config{ClientFS: flintreact.FS(), Authorize: policies.Staff}, modules...)
return panel.Run(options)
```

The same constructor accepts individually selected modules. Add
[resumable uploads](../integrations/gouploads) through an optional module
and declare fields on the resources that accept them.

## Choose what a module owns

Give the module a stable `ID`. Declare `Requires` for other modules that
must already be present. Routes, navigation and dashboard widgets can be
declared together as in the [reports example](routing.md#group-routes-and-enforce-a-policy).
A module can also contribute migrations, a Laravel package or an HTTP
service. Add only what the feature needs.

To make a feature optional, assemble the module list in the host before
calling `flint.New`. This example keeps Support available to every admitted
employee and makes Sales depend on the host's `enableReports` setting.

```go
modules := flint.Shell(support())
if enableReports {
    modules = append(modules, reports())
}
panel := flint.New(cfg, modules...)
```

After restarting with reports disabled, request the sales page and its
JSON endpoint directly. Neither should be registered. Verify the menu and
shortcut disappear, then re-enable the module and check the original data.
Keep authorization on enabled routes even when a feature is optional.

### Turn the notification center off and on

Keep the host's posts page enabled. Add the bell to the same panel only
when the application setting is on. Use the same database and table prefix
after every restart.

```go
modules := flint.Shell(posts)
if enableInbox {
    modules = append(modules, flint.NotificationCenter())
}
panel := flint.New(cfg, modules...)
```

1. Enable the module, migrate, then [deliver an export notice](dashboard.md#save-a-post-now-and-announce-an-export-later).
   Verify the bell shows one unread item.
2. Remove the module and restart. The posts page stays available.
   Under the `/office` mount, `/office/notifications/summary` returns 404.
   A call to `panel.Inbox().Notify` reports `flint.ErrOperationUnavailable`.
3. Re-enable the module and sign in as the same employee. The original
   unread message is still available.

Run `go test ./testdata/docs/office -run TestOfficeFeedback` in the Flint
checkout to try this sequence on SQLite with both client configurations.

## Extending Flint and Laravel

Choose features and drivers when building the Laravel application. Within
those features, staff can perform authorized operations and edit the settings
their modules expose. Keep provider credentials and driver selection in
Laravel configuration.

| Try it | What to change | How to verify |
| --- | --- | --- |
| [Custom pages](custom-pages.md) | Use your own components, API and [personal notifications](notification-center.md) without resources | `make test-consumer` |
| [Product resource](../examples/laravel-resource) | Declare fields, policy and model scope in the app | `go test ./examples/laravel-resource` |
| [About module](../examples/minimal) | Add or remove a single Inertia page and its navigation | `make minimal-react`, then restart with `make minimal-vue EXTRA=0` |
| [Named cache store](../examples/laravel-driver) | Register a Laravel driver, select it and switch stores with the same report page | `go test ./examples/laravel-driver` |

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
panel := flint.New(config, suppliers.Module(), flint.CRUD(), invoices.Module())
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

**For a custom screen**, pass `flint.Page` to `flint.New` and provide a
React or Vue component. The host supplies the Vite build through `Config.ClientFS`.
Your component can use its own markup, any application components or the
optional `DataGrid` from the SDK's `/datagrid` entry point. [Add an admin
page](custom-pages.md) shows a complete panel with no resource registrations.

**For a Laravel service or driver**, install a `laravel.Package` in the host's
`laravel.Options.Packages`. In its `Register` method, use the Laravel registrar
for the subsystem you extend. For example, [NotifyHub](../integrations/notifyhub/channel.go)
adds a notification channel with `NotificationChannels`. The host can use it
wherever it sends Laravel notifications. Independent account security mail has
its own [delivery configuration](admin-auth.md#configure-mail-and-server-services).

### Choose where a package lives

Use `options.Packages = append(options.Packages, reports.Cache{}, panel)`
if other parts of the application use the store. When the service belongs
only to the report module, use the following alternative at bootstrap.

```go
reportsPage := reports.Module(loadSummary)
reportsPage.Package = reports.Cache{}
panel := flint.New(config, flint.Sidebar(), reportsPage)
options.Packages = append(options.Packages, panel)
```

Use one registration site per service. Flint calls an installed module's
`Package.Register` in module dependency order. Removing `reportsPage` also
removes its registration, so select another `CACHE_STORE` at the same time.
Use `panel.Run(options)` for optional HTTP services. The
[runtime section](#optional-server-services) covers hosts that serve directly.

From a Laravel request or an application context, `flint.From(ctx)` resolves
the installed panel through `laravel.ServicesOf[*flint.Panel]`. This requires
the package to be installed. It does not authenticate callers. Direct record
operations require an admitted principal. The [attachment policy](../examples/starter/bootstrap/message_attachments.go)
shows how to resolve the panel without a startup closure. Existing code using
`PanelFromContext` in commands launched by `Panel.Run` and in `ServerRuntime`
can keep using its optional lookup.

### Laravel Go driver entry points

The following registrations use the Laravel Go v0.5.0
[package registrar](https://laravel.com/go/docs/packages). Register the
implementation in Go and select its name in the application environment.

| Application concern | Registration | Selection |
| --- | --- | --- |
| Cache, sessions and feature flags | `CacheStore`, `SessionStore`, `FeatureStore` | `CACHE_STORE`, `SESSION_DRIVER`, `FEATURE_STORE` |
| Jobs and durable workflows | `QueueConnection`, `WorkflowStore` | `QUEUE_CONNECTION`, `WORKFLOW_STORE` |
| Mail and notifications | `Mailer`, `NotificationChannels` | `MAIL_MAILER` or the channels selected by the notification |
| Application search | `SearchEngine` | `SEARCH_ENGINE` |
| Typed application service | `Services` | `laravel.ServicesOf[T](ctx)` |

Laravel owns the filesystems. Reference a configured disk in a resource
upload profile. Optional [resumable uploads](../integrations/gouploads)
and [media processing](../integrations/mediaresizer) have their own Go
modules. Ordinary notification channels and the independent login's
explicitly selected [authentication mail sender](../authmail) serve different purposes.

### Add a module setting

Install `flint.Settings()` once. Add a link to a module's existing page
using its configured panel prefix. Keep the resource and its link in the same
module so disabling it removes both.

```go
review.Settings = []flint.Setting{{
    ID: "catalog.review", Title: "Catalog access review",
    Group: flint.SettingProject, URL: base + "/change-approvals",
}}
```

Here `base` is the host's panel prefix without a trailing slash. A setting
uses an absolute local path. For a static panel page Flint reuses the
destination's navigation and route policies. A setting's `Authorize` can
restrict visibility further. Supply it for host URLs and dynamic record
links. The destination and every mutation still enforce their own policies. The
[external consumer](../examples/starter/web/testdata/consumer/module_composition.go)
includes the resource, policies and a versioned approval action under `/office`.
Run `make test-consumer` to try both clients with an owner and an editor.

Use `SettingSecurity` for personal links and `SettingProject` for shared
module links. Use `SettingInterface` or `SettingAppearance` for registered
controls inside the built-in sections. A link to an ordinary CRUD screen
prompts before leaving an edited appearance. Set `SettingsPage: true` only
for an Inertia screen that stays within the settings editor. It may supply
`settingsFormActions` with the paths of POST actions that return to that
screen. Native links still leave the document. Existing SDKs can render
project links as ordinary settings links. Rebuild to see the separate groups.

In the starter, an owner can open invitations from Access or Project settings.
The same settings groups appear on [mobile in Vue](starter-settings-vue.png).

![Invitations and personal and project settings in the React starter](starter-settings-react.png)

## Add a page

`flint.Page` returns a module that owns one screen and its optional API.
The same `ID` identifies the module and the navigation destination. For
example, a Vue client can supply `pages/Reports/Index.vue`, and a React
client can supply `pages/Reports/Index.tsx`.

```go
reports := flint.Page(flint.PageOptions{
    ID: "app.reports", Path: "/reports", Title: "Reports",
    Component: "Reports/Index", Order: 10,
})
```

Use `Load` for request-specific props. Declare additional handlers in `API`
to share the page's access rules while leaving the handlers out of the menu.
Removing the module also removes these endpoints. See the [page and API
example](custom-pages.md#load-data-and-refresh-it) for access, data loading
and SDK setup.

For multiple screens in a single module, group the routes with `Prefix`.
`Menu` adds a sidebar entry and `Child` adds a hidden detail page.

```go
reports := flint.Module{
    ID: "app.reports",
    Routes: flint.Prefix("/reports",
        flint.Inertia("/", "Reports/Index").Menu("app.reports", "Reports"),
        flint.Get("/{report}", showReport).Renders("Reports/Show").
            Child("app.reports", "app.reports.show", "Report details"),
    ),
}
```

Pass `reports` to `flint.New` and register the two components in the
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

Use `.Can("reports.view")` with Access or `.Policy(check)` for your own
policy. The policy protects direct access and the link. Protect each report
in its own handler or policy. POST actions and redirects can
continue to reference an existing destination without declaring another page.
Use `WithNavigation` to set more options, including order and localized titles.
Existing `Route` and `Navigation` declarations keep working.

## Share a header control

Register an application-wide indicator in `SlotHeader`. Its module can
provide fresh data on each authorized request through `PanelState.SlotProps`.
The following example uses a host callback that returns a label already
scoped to the current viewer.

```go
func statusModule(label func(*web.Request) string) flint.Module {
    const id = "app.status"
    return flint.Module{
        ID: id,
        Slots: []flint.Slot{{ID: id, Position: flint.SlotHeader, Order: 30}},
        Share: func(r *web.Request, state *flint.PanelState) error {
            state.SlotProps[id] = inertia.Props{"label": label(r)}
            return nil
        },
    }
}
```

Add the module to `flint.New`. Register the component in the client
with `slots: { 'app.status': './Status.vue' }` or its React equivalent
in `flintBuild`. It receives `SlotProps`, including the label at
`data?.label`. Use a slot for values shown across screens. Keep data used
only by one screen in that page's loader.

## Sidebar icons, counts and labels

For a fixed icon, add `.Icon("document")` to a route's `Menu`, set
`PageOptions.Icon` or set `resource.Navigation{Icon: "package"}` on the
resource. Dashboard metrics use the same icon as the corresponding link.

For dynamic counts, text or icon overrides, register `flint.NavigationBadges`
once alongside the sidebar. Match the stable
`Navigation.ID` declared on a page, such as `app.reports` above. For a CRUD
resource, pass its `Resource.Key` to `flint.ResourceDestination`. Both IDs
stay the same across languages and panel prefixes. Custom clients can read
them from `ShellProps.navigation[].id`.

This example uses `go.laravel.com/web` and `github.com/assurrussa/flint`.
The host supplies a catalog module with a `requests` resource and a function
that counts open requests **visible to the current viewer**.

```go
func panelWithBadges(cfg flint.Config, reports, catalog flint.Module, countOpen func(*web.Request) int) *flint.Panel {
    badges := flint.NavigationBadges(func(r *web.Request, id string) flint.NavigationBadge {
        switch id {
        case flint.ResourceDestination("requests"):
            return flint.NavigationBadge{Icon: "queue", Count: countOpen(r), Tone: "primary"}
        case "app.reports":
            return flint.NavigationBadge{
                Icon: "document", Text: "New", Texts: map[string]string{"ru": "Новое"}, Tone: "success",
            }
        default:
            return flint.NavigationBadge{}
        }
    })
    modules := append(flint.StandardModules(), reports, catalog, badges)
    return flint.New(cfg, modules...)
}
```

Flint calls the resolver only for authorized, visible destinations. Role
preview skips the resolver by default. The host still owns row visibility.
The [starter](../examples/starter/bootstrap/navigation.go) counts active
products only in the host catalog where all readers see the same rows.

Use an [icon name](../ui/src/shared/icons.ts) on its own or with a badge.
An unknown name keeps the default icon. A positive `Count` takes precedence
over `Text` and its localized `Texts`. A zero count without text hides the
badge. Choose `neutral` (default), `primary`, `success`, `warning` or `danger`.
Compact navigation keeps the full label in the link description and tooltip.

### Refresh badges on demand

Page visits supply `ShellProps.navigationBadges`, a map keyed by destination
ID. After a host action, a custom client can call `refreshNavigationBadges()`
from `@assurrussa/flint-react` or `@assurrussa/flint-vue`. Rebuild with the
matching SDK. The helper requests only the badge map through Inertia, keeping
the current form, validation errors and scroll position. The current page's
GET handler still runs. Keep expensive counts out of frequent refreshes.

The [Go test](../navigation_badges_test.go) covers visibility and clearing a
badge. The [custom SDK test](../examples/starter/web/tests/admin.spec.js)
refreshes a count while a form contains an unsaved field and a validation error.

For automatic refresh, [Record navigation and dashboard widgets](navigation-dashboard.md)
covers optional polling, WebSocket signals, personal favorites, recent records,
record search and the Go widget API. Background refresh is disabled by default.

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

The helper starts and joins only configured Flint services around the host's serving function. It does not run migrations, replace Laravel's server or register a queue or transport. Hosts with custom orchestration can still use `Access().Start` / `Access().Stop` and the individual auth helpers. Use `Access().Ready()` and `Auth().MailReady()` in the host's readiness check when applicable. Select the actual serve branch before calling this helper; a one-off console command must not start workers.

## Optional workflow packages

Use Laravel Go Workflows to coordinate multi-step application processes.
The [administrator invitation workflow](admin-invitations.md) is an opt-in
package for applications that provide an invitation lifecycle. It is separate
from the panel, authentication, and DataGrid; installing Flint alone
does not start a workflow or a worker.
