# Modules, lifecycle and slots


This chapter covers: [Modules](#flint-module-lifecycle), [Extensions](#build-and-verify-a-panel-extension), [Header links](#quick-links-in-the-shared-header-and-dashboard), [Catalog package](#share-a-flint-extension-between-applications).


## Flint module lifecycle

A host registers Flint once with Laravel and passes the features it wants to `flint.New`. For a runnable one-file integration and a module with its own handler, start with [the minimal example](../examples/minimal). To exercise features together, use [the full starter](../examples/starter).

| Option | Installs or requires |
| --- | --- |
| `Shell(modules...)` | Dashboard, sidebar, breadcrumbs, navigation search and the supplied modules. [Example with host handlers](host-application.md) |
| `StandardModules()` | Dashboard, CRUD, sidebar, breadcrumbs and search. The host supplies authentication and panel admission |
| `flint.New(config)` alone | Panel shell and explicit host admission; no Flint tables when storage features are absent |
| [Standalone grid and form](forms.md) | Use `flint.Prefix`, `Get`, `Menu` and `Child` on ordinary module routes. The host handles submissions |
| Dashboard, CRUD, Sidebar, Search, Breadcrumbs, Version | Selected routes, navigation, components or model registrations. The host owns its model schema |
| [NavigationBadges](#sidebar-icons-counts-and-labels) | Optional icons and host-supplied counts or labels for visible sidebar links |
| [Workspace](datagrid-advanced.md) | Per-account views, display, navigation and widget settings with one migration |
| [BackgroundOperations](background-operations.md) | Personal operation history, background exports and imports. Requires a durable Laravel queue, private disk and worker |
| [analytics.New](../integrations/analytics/README.md) | Site reports with a per-site read policy. Configured sources install migrations, a scheduled refresh and a Laravel queue job. Requires a durable queue and worker. Optional Google OAuth adds connection routes and encrypted storage |
| [flintmcp.New](mcp.md) | Personal keys and the local `flint:mcp` command for reads and optional proposals. Requires independent authentication, built-in Access, Settings and registered models |
| [flintmcp.Remote](mcp.md#embed-the-integration) | OAuth clients over HTTPS, optionally alongside stdio in one module. Requires the same panel features, a token verifier and an account binding. Both transports require the journal and versioned model history for proposals |
| [RecordNavigation, DashboardWidgets](navigation.md) | Resource search, badge refresh and dashboard providers selected by the host |
| PersonalTheme, Locale, ProjectAppearance | Independent controls and their own Laravel migrations |
| Settings and Profile | UI and slots; independent authentication supplies a profile with sign-out if the host has not provided one |
| Access | `access.Module(cfg)` installs the authorization runtime, its schema (with the built-in source) and operator UI (`Headless: true` omits the UI; `Administrators: true` adds the administrator directory) |
| IndependentAuth | `adminauth.Module(cfg)` adds separate admin accounts, sessions, MFA, invitations, optional SSO and default profile |
| NotificationPreferences | `inbox.Preferences(cfg)` adds stored settings and native Laravel delivery resolution; `Headless` omits the built-in page. A mail or Telegram transport is always separate |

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

### Choose what a module owns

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

#### Turn the notification center off and on

Keep the host's posts page enabled. Add the bell to the same panel only
when the application setting is on. Use the same database and table prefix
after every restart.

```go
modules := flint.Shell(posts)
if enableInbox {
    modules = append(modules, inbox.Module())
}
panel := flint.New(cfg, modules...)
```

1. Enable the module, migrate, then [deliver an export notice](ui-components.md#save-a-post-now-and-announce-an-export-later).
   Verify the bell shows one unread item.
2. Remove the module and restart. The posts page stays available.
   Under the `/office` mount, `/office/notifications/summary` returns 404.
   A call to `panel.Inbox().Notify` reports `flint.ErrOperationUnavailable`.
3. Re-enable the module and sign in as the same employee. The original
   unread message is still available.

Run `go test ./testdata/docs/office -run TestOfficeFeedback` in the Flint
checkout to try this sequence on SQLite with both client configurations.

### Extending Flint and Laravel

Choose features and drivers when building the Laravel application. Within
those features, staff can perform authorized operations and edit the settings
their modules expose. Keep provider credentials and driver selection in
Laravel configuration.

| Try it | What to change | How to verify |
| --- | --- | --- |
| [Custom pages](custom-pages.md) | Use your own components, API and [personal notifications](background-operations.md) without resources | `make test-consumer` |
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

#### Choose where a package lives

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

#### Laravel Go driver entry points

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

#### Add a module setting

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

### Add a page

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

### Share a header control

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

### Sidebar icons, counts and labels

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

#### Refresh badges on demand

Page visits supply `ShellProps.navigationBadges`, a map keyed by destination
ID. After a host action, a custom client can call `refreshNavigationBadges()`
from `@assurrussa/flint-react` or `@assurrussa/flint-vue`. Rebuild with the
matching SDK. The helper requests only the badge map through Inertia, keeping
the current form, validation errors and scroll position. The current page's
GET handler still runs. Keep expensive counts out of frequent refreshes.

The [Go test](../navigation_badges_test.go) covers visibility and clearing a
badge. The [custom SDK test](../examples/starter/web/tests/admin.spec.js)
refreshes a count while a form contains an unsaved field and a validation error.

For automatic refresh, [Record navigation and dashboard widgets](navigation.md)
covers optional polling, WebSocket signals, personal favorites, recent records,
record search and the Go widget API. Background refresh is disabled by default.

### Schema and deployment

Use ordinary Laravel migrations. A module may list another module in `Requires` to enforce presence and registration order. Laravel applies migrations by **migration name** across the application, not by module registration order. A migration that depends on another table must sort after the migration creating the table. Test an empty database and a normal upgrade whenever adding a dependency; do not rename applied migrations to reorder them.

For the single-replica Dokploy starter, auto-migration is enabled by default and blocks HTTP startup until Laravel's `migrate --force` succeeds. With `FLINT_AUTO_MIGRATE=false`, the operator or a release job must run that command before serving. Do not run migrations in module registration, a request handler, or a Laravel tick. Use the same Laravel migration ledger and locks, with no automatic demo seeding or destructive rollback. For multiple replicas prefer a dedicated release job.

### Optional server services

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

### Optional workflow packages

Use Laravel Go Workflows to coordinate multi-step application processes.
The [administrator invitation workflow](admin-invitations-and-profiles.md) is an opt-in
package for applications that provide an invitation lifecycle. It is separate
from the panel, authentication, and DataGrid; installing Flint alone
does not start a workflow or a worker.


## Build and verify a panel extension

Start with the public API. Use a standard field or a Go-only module when
the embedded client already renders what the application needs. Add a
client component when the workflow actually needs a custom control.
The [minimal host](../examples/minimal) is the shortest working example.
For a reusable module, follow [Catalog from a Laravel model to two installed
clients](#share-a-flint-extension-between-applications). Both applications load one versioned Go
module and the same UI package.

Use the same [SDK controls](ui-components.md) for forms, status badges, keyboard shortcuts and icon buttons as the built-in clients.

### Check the deployed client

Deploy the whole output directory from one build. The client manifest lists
SHA-256 hashes for the application, stylesheet and split assets. Flint verifies
them while computing its asset version and rejects missing or changed files at
startup. Restore the complete directory or rebuild it with the matching SDK.
The manifest is part of the release and must come from a trusted source.

Older compatible clients without an inventory still boot. Run
`flint:doctor --json` and check `info.verifiedAssets`. Zero indicates a
legacy manifest. Refresh the SDK and rebuild to enable these checks.

### Generate a page or dashboard widget

Choose who may see the data before connecting an application query. Both
generators require `--auth`. A missing or unknown value stops generation
before any file is written.

| Mode | Who can open the page or see the widget |
| --- | --- |
| `--auth=host` | Admitted users who pass the supplied `func(*web.Request) error`. A nil function denies access. |
| `--auth=rbac` | Admitted users with the generated permission. Install `access.Module(...)` before running the generator. |
| `--auth=panel` | Every admitted panel member. The host still owns login and admission. |

For example, in a host with Access, run

```sh
go run . flint:make:page Insights --auth=host --client both
go run . flint:make:widget Stats --auth=rbac --client both
```

Register the resulting Go declarations with your existing modules.
Here `mayReadInsights` is the host's policy and `metrics` is an optional
`flint.Route`. Include `flint.Dashboard()` if your modules do not already
provide it.

```go
modules = append(modules,
    pages.InsightsPage(mayReadInsights, metrics),
    flint.DashboardWidgets(widgets.StatsWidget()),
)
```

The page passes its optional routes to `PageOptions.API`. Navigation, the
page loader and each API endpoint share the page check. Endpoints may
further restrict access. Dashboard checks run before loading widget data.
Scope each query to its viewer even when the screen itself is authorized.

Grant `app.widget.stats.view` to the appropriate roles in Access. RBAC
pages register `<module ID>.view`, such as `app.insights.view`. RBAC widgets
register `app.widget.<key>.view`. Changing a widget's `--key` also changes
its permission. The generator prints the exact key.

New workspaces scaffolded with `flint:install --ui` enable zero-config
auto-discovery in `vite.config.ts`:

- `pagesDir: './pages'` maps `pages/Insights.tsx` (or `.vue`) to `Insights`
- `fieldsDir: './fields'` maps `fields/StockCodeField.tsx` to `app.field.stock-code`
- `widgetsDir: './widgets'` maps `widgets/StatsWidget.tsx` to `app.widget.stats`
- `cellsDir: './cells'` maps `cells/StatusCell.tsx` to `app.cell.status` (used with `fields.DisplayComponent` or `fields.IndexComponent`)

You can still supply explicit `pages`, `fields`, `cells` or `slots` maps when
you need custom IDs or paths. Run `npm install && npm run typecheck:extensions && npm run build`
in each client, then point the panel at that client's `dist` (or use
`npm run dev` with `Config.Vite` in `APP_ENV=local`).

To register custom SVG icons alongside the built-in set, call
`registerIcons({ invoice: { viewBox: '0 0 24 24', paths: ['M6 3h9l4 4v14H6z'] } })`
in your client entry point (or pass validated `flint.IconSpec` path definitions via
`Config.Icons` on the Go side so React and Vue share the exact same icons).

Omit `--client` to use the configured client or select `react` or `vue`.
With `--client both`, each command writes one Go file and both components.
`--dir` selects the Go directory. A custom `--ui-dir` receives separate
`react/` and `vue/` directories in this mode. Check the paths printed by
the generator. A collision stops all writes unless you pass `--force`.
A later write failure restores replaced files and removes new files.

### Make one field

From the root of a Laravel Go host with Flint registered, prepare the
client and generate the field before adding it to a resource. For an
existing custom client, [refresh its SDK](upgrading.md#refresh-an-existing-custom-client).

```sh
go run github.com/assurrussa/flint/cmd/flint prepare-ui --client=vue
go run . flint:make:field StockCode --client vue
```

The field generator writes `internal/panel/fields/stock_code.go` and
`flint-ui/vue/fields/StockCodeField.vue`. For React, use `react` in both
commands to generate `flint-ui/react/fields/StockCodeField.tsx`. Set the
binding with `--key`, the component ID with `--component`, the Go package
with `--pkg` and output directories with `--dir` and `--ui-dir`.
Check existing files before using `--force`. If a generated Go filename
would select a test or a specific target platform, Flint appends
`__flint` to the stem. For example, `AbTest` generates `ab_test__flint.go`.
Use the path printed by the command. If writing the client file fails,
the generator rolls back the Go file, including a file replaced with
`--force`.

Use `--client both` to produce a single Go file and both client editors.
With a custom `--ui-dir`, this mode writes to `react/` and `vue/` beneath
that directory. The generator checks all destinations before writing.
Failing to write the last editor also rolls back the first editor.

If you use auto-discovery (`fieldsDir: './fields'`), `fields/StockCodeField.vue`
is registered automatically as `app.field.stock-code`. To bind a custom ID or
path explicitly, pass it in `flintBuild` inside `flint-ui/vue/vite.config.ts`:

```ts
export default defineConfig(() => flintBuild('vue', {
  pagesDir: './pages',
  fieldsDir: './fields',
  widgetsDir: './widgets',
  cellsDir: './cells',
  fields: { 'app.field.stock-code': './fields/StockCodeField.vue' },
}))
```

For React, use `flintBuild('react', ...)` and the `.tsx` file. Run
`npm install` and `npm run build` in the selected client directory.
For local Vue development, set `Client: flint.Vue` and
`ClientFS: os.DirFS("flint-ui/vue/dist")` in `flint.Config`. Use
`flint.React` and `flint-ui/react/dist` for React. In production, supply
an embedded filesystem rooted at the built `dist` directory.

Import the generated Go package as `catalogfields` and include
`catalogfields.StockCodeField()` in the resource's `Fields`. The model
must map the `stock_code` column. Keep scope, authorization and validation
on the server. Test a denied edit, invalid input and a save followed by
reopening the record.

Use `catalogfields.StockCodeFieldFor("sku", "SKU", fields.Required())`
and `catalogfields.StockCodeFieldFor("vendor_code", "Vendor code")`
to bind the same control to two model fields. Callers can supply ordinary
`fields.Option` values after the generated defaults.

To restore the standard text editor, remove `fields.Component(...)` from
the Go declaration first. Flint checks each declared component at startup.
Then remove the unused client registration and rebuild.

### Compose a work page

The [training resource](../examples/starter/web/testdata/consumer/training.go)
declares a host model, a policy and two sections. Its
[desk](../examples/starter/web/testdata/consumer/training_desk.go) loads
the visible rows through `Records().List`. Selecting one retrieves its two
`SectionForm` values with a single `flint.EditSections` call. Each editor
reuses the server's field declarations, has an independent snapshot and
uses the saved record ID as its target. A 409 in one section leaves the
other draft in place.

The publication preview reads the current record through the update
policy. Confirmation sends its snapshot to `Records().Update`. A competing
edit requires another preview. This example deliberately does not opt
into automatic retries of an unknown publication result.

Compare [React](../examples/starter/web/testdata/consumer/TrainingDesk.tsx)
and [Vue](../examples/starter/web/testdata/consumer/TrainingDesk.vue).
They share [the schedule data and requests](../examples/starter/web/testdata/consumer/trainingSchedule.ts).
The standalone schedule uses the SDK DataGrid. Its personal layout is
saved explicitly under a [registered workspace key](datagrid-advanced.md#standalone-tables-on-custom-pages).
The table itself needs no second CRUD registration.

### Extend an existing module

The [review extension](../examples/starter/web/testdata/consumer/module_composition.go)
narrows a category list to locked records, adds review notes, an approval
action, a dashboard widget and slots. The server rechecks access on
mutation. The same host supplies its own login and public health route.
Keep the optional registration together with its client components.
When removing it, drop its declarations and keep the underlying resource
and data. The guest layout receives children only.

### Upgrade an existing client

1. Upgrade the Go dependency and [refresh the SDK](upgrading.md#refresh-an-existing-custom-client)
   from that revision. Keep the application's Vite configuration and existing
   component IDs. Embedded clients update with the Go module. No database
   migration is required.
2. Check custom MultiSelect editors. The old client passed `null` for stored lists.
   Expect a string array for saved selections, including `[]` when cleared.
   Read optional `choices` from the editor props. Confirm server validation
   still rejects unknown values.
3. Existing `EditSection` loaders and explicit `fields` still work. To adopt
   automatic editors, return `SectionForm` from `EditSections`, then remove
   the repeated field list. See [supported controls](resource-forms.md#save-one-section-at-a-time).
   If the page mirrors section data in a grid, keep the save handler and
   [also call it on conflict resolution](custom-pages.md#save-a-resource-section)
   using `onRebased` in React or `@rebased` in Vue.
4. [Check installed extensions](#check-installed-extensions)
   with `npm run typecheck:extensions` before rebuilding each client.
   Both SDKs export `FormGroup`, `FormLayout`, `When`, `GridView` and
   `ProfilePageProps`. Older generated field files can stay in place.
   To obtain a new factory, generate it in a separate directory and port
   any custom editor code before replacing files.

### Reproduce the checks

From the Flint repository, install the UI and starter test dependencies
as described in [Build and check Flint](../CONTRIBUTING.md#build-and-check-flint).
Run `make test-extensions` to package the module, install it in a clean host
and exercise the two custom clients. This uses the SDK archives in the
checkout. Rebuild them with `make ui-build` after changing SDK source.

The [browser scenarios](../examples/starter/web/tests/module-composition.spec.js)
cover guest and denied access, independent drafts, invalid input, conflicts,
preview, confirmation and persisted layout. Use `make test-consumer` for
the complete clean installation including the default embedded clients.


## Quick links in the shared header and dashboard

Define a [resource selection](fields-and-files.md) once. Add a shortcut to the header of either embedded client, the dashboard, or both. The header also accepts a registered navigation ID through `Destination`. Give every header link a unique ID.

```go
const images crud.Key[bool] = "images"
pictures := flint.ResourceLink("demo-message-attachments").Filters(images.Set(true))

shortcuts := flint.Module{
    ID: "example.shortcuts",
    HeaderLinks: []flint.HeaderLink{{
        ID: "example.images", Label: "Images", Icon: "folder",
        Labels: map[string]string{"ru": "Изображения"},
        Link: pictures,
    }},
    Widgets: []dashboard.Widget{
        dashboard.Actions("media", "Media").Span(4).Items(
            dashboard.Filtered(pictures, "Images"),
        ),
    },
}
```

Use the resource key and filter registered by your own app. Include `flint.Dashboard()` if using widgets. The [starter](../examples/starter/bootstrap/message_attachments.go) contributes its shortcut from the same module that owns the two demo resources. Disabling that module removes the shortcut.

- Set either `Destination` or `Link`. Static filtered actions and header links are checked at startup. For a dynamic widget, a malformed selection fails only that widget.
- Optional `Authorize func(*web.Request) error` narrows access. Optional `Count func(*web.Request) (int, error)` runs after visibility checks. Count only rows the viewer can see. A positive result shows a badge. A denial hides the shortcut. Unexpected provider errors propagate. Role previews skip these host callbacks.
- The first link is visible in a wide header. Narrow headers group the links in a keyboard-accessible menu. Custom Inertia clients should use the current SDK and handle `headerLinks` on partial reloads, including an empty array after a permission change.
- On the access page, follow the count beside a role to see its assignments. The URL keeps the selected role across a reload. The assignment filter affects presentation only. Editing or deleting a role still requires the ordinary authorized request and the expected generation.

[Roles and assignments in React](starter-roles-react.png) · [Quick links in Vue on mobile](starter-links-vue.png)


## Share a Flint extension between applications

The [Catalog module](../examples/starter/web/testdata/catalog/module.go) is
a complete example. Its Go package declares two resources, a confirmed
publish action, a header shortcut and a page. Its [UI package](../examples/starter/web/testdata/catalog/ui)
supplies two editors and the page content for each client. All package names
under `example.test` and `@example` belong to the test fixture.

[React desktop](catalog-react.png) · [Vue at 390 px](catalog-vue-mobile.png)

### Start with an existing Laravel application

Keep the host's routes, Laravel login, session and staff admission policy.
[The minimal application](../examples/minimal/main.go) registers the panel in
`laravel.Options.Packages`. A standard resource, an Info page and built-in
components use the embedded client. Register `flint.CRUD(...)` once for
model-backed resources, or use the CRUD module included in
`flint.StandardModules()`.

When adding a resource for an existing Laravel model, use the host project
root and the full Go import path.

```sh
go run . flint:make:resource Product --model example.com/shop/models.Product
go run . flint:make:module Catalog --auth host
```

The generated registration takes the field list, concurrency settings and
model options. An example host with a revision column can use the following
declarations. The application supplies both policies.

```go
products := resources.ProductResource(
    []flint.Field{fields.Text("title", "Title", fields.Editable(), fields.Required())},
    flint.Concurrency{RevisionColumn: "revision"},
    flint.Resource[models.Product]{
        Scope: crud.ModelScope((models.Product{}).Active),
        Authorize: policies.Product,
    },
)
admin := flint.New(cfg, flint.CRUD(products), modules.CatalogModule(
    flint.AuthorizeAbility(policies.ViewCatalog),
))
```

This module generator produces a starter Info route. Its host policy guards
both the route and its navigation item. A nil policy denies access.
The default `--auth rbac` mode still declares a permission and expects
Flint Access. The model controls its table, so `--model` excludes `--table`.
The application owns migrations. Use a context-aware scope for tenant checks
and a separate [filter](fields-and-files.md) for optional list selections.

### Reuse a field and a section

Generate the two clients at once when maintaining a shared package.

```sh
go run . flint:make:field StockCode --client both --component catalog.code
```

The existing zero-argument `StockCodeField()` uses the generated defaults.
The new factory accepts a binding, label and ordinary Flint field options.
The [Catalog Go package](../examples/starter/web/testdata/catalog/module.go)
uses this pattern for both registrations.

```go
sku := catalog.StockCodeFieldFor("sku", "SKU", fields.Required(), fields.Sortable())
vendor := catalog.StockCodeFieldFor("vendor_code", "Vendor code", fields.Required())
```

Use the generated files as the starting point for your package's components.
Keep transformations and constraints that protect business data in Laravel.
A custom MultiSelect edits a `db.JSON[[]string]` field. React receives
`value` and `onChange`, Vue receives `modelValue` and emits `update:modelValue`.
Both receive the authorized `choices` when available. Preserve the distinction
between an empty array and a missing selection. See the [React](../examples/starter/web/testdata/catalog/ui/react/Tags.tsx)
and [Vue](../examples/starter/web/testdata/catalog/ui/vue/Tags.vue) implementations.

The desk lists scoped products through `Records().List`. It requests two
[automatic section forms](custom-pages.md#save-a-resource-section) for the
first visible product. The general section reuses the SKU editor. Pricing
saves separately. The tags control belongs to the full CRUD form. The module
uses the built-in row action for publication, with the authoritative policy,
revision and confirmation checks on the server.

### Package and install

Version the Go package as a Go module. Keep the app's models and connection
in the host. The [shop](../examples/starter/web/testdata/catalog-hosts/shop/main.go)
registers a Product and restricts edits to the owner. The
[warehouse](../examples/starter/web/testdata/catalog-hosts/warehouse/main.go)
uses a StockItem with different property names and admits authorized staff.
The shared [test bootstrap](../examples/starter/web/testdata/catalog-hosts/host/host.go)
creates a private fixture database. Real hosts pass their existing connection.

```go
modules := append(flint.StandardModules(), catalog.Module(catalog.Config[Product, Supplier]{
    Connection: business,
    ProductScope: (Product{}).Active,
    SupplierScope: (Supplier{}).ActiveOnly,
    Authorize: policies.AppearancePrincipal,
    Published: func(p Product) bool { return p.Published },
}))
admin := flint.New(cfg, modules...)
```

The example expects the product fields `sku`, `title`, `tags`, `price` and
`published`, the supplier field `vendor_code` and numeric revisions.
Adapt this contract in your own package before distribution.

Build a tarball with `npm pack` in the UI directory. Install that archive in
the prepared Flint client with `npm install /path/to/archive.tgz`.
The [package exports](../examples/starter/web/testdata/catalog/ui/package.json)
provide separate entries for each framework. The entry contains component
import paths, so Vite can load pages lazily.

```ts
import { defineConfig } from 'vite'
import { flintBuild } from '@assurrussa/flint-vue/build'
import { catalog } from '@example/flint-catalog/vue'

export default defineConfig(() => flintBuild('vue', {
  pagesDir: './pages',
  extensions: [catalog],
}))
```

For React use the React build helper, the `/react` entry and
`flintBuild('react', ...)`. Preserve the existing local maps. Run
`npm run typecheck:extensions && npm run build` and point `ClientFS` at the result. A second host installs
the same two packages and supplies its own configuration.

Each `FlintExtension` has a unique `id` and optional `fields`, `pages` and
`slots` maps. Use package subpaths or absolute paths with default exports.
Namespace each component key. Duplicate IDs, duplicate keys within one
registry, collisions with local entries and reserved `Flint/` pages fail
the build. Existing app overrides and exclusions for stock entries retain
their behavior. Extension pages receive the standard Shell automatically.
A missing component required by the Go panel fails startup.

### Check installed extensions

Run the check from the generated client directory before deploying a bundle.
In a fresh project with the packages already locked, use

```sh
npm ci
npm run typecheck:extensions && npm run build
```

The regular `npm run typecheck` follows TypeScript imports. Vite creates some
imports at build time, including the lazy `Catalog/Desk` page. The extension
check loads the project's Vite configuration and resolves the registered
fields, pages and slots, including local replacements and their package
originals. It adds these files to the application's own TypeScript roots.
Only the selected client and its imports enter the check. An unrelated file
in another dependency stays out. React uses `tsc` and Vue uses `vue-tsc`.

For a custom client, update `@assurrussa/flint-react` or `@assurrussa/flint-vue`
(or run `go run . flint:upgrade --apply` if migrating from a legacy `flint-sdk.tgz`).
Keep the existing Vite configuration, aliases and `overrides`. Merge the missing
development dependencies and scripts from the
[React](../ui/scaffold/react/package.json) or [Vue](../ui/scaffold/vue/package.json)
template into the host's `package.json`. For example, add this entry to
`scripts` for React, substituting `flint-vue` for Vue.

```json
{
  "scripts": {
    "typecheck:extensions": "node ./node_modules/@assurrussa/flint-react/typecheck.mjs"
  }
}
```

Keep the application's `tsconfig.json`. For a client without one, start with
the [React](../ui/scaffold/react/tsconfig.json) or [Vue](../ui/scaffold/vue/tsconfig.json)
config. [Match the Vite peer and refresh the SDK lockfile](upgrading.md#refresh-an-existing-custom-client), then repeat
the clean install and check above. Supply custom paths and the build mode
when needed, for example
`npm run typecheck:extensions -- --project tsconfig.app.json --config vite.admin.ts --mode staging`.
The check runs without emitting JavaScript, enables type checking even if
the build uses `noCheck`, and uses a temporary configuration and separate
incremental cache beside the project's config. That directory must be writable.

#### Separate configuration for older SDKs

If you keep an earlier SDK, you can maintain an explicit list instead.
Save this example as `tsconfig.catalog.json` beside the original config
for a React application with both example packages and the local editor.

```json
{
  "extends": "./tsconfig.json",
  "compilerOptions": { "noEmit": true, "rootDir": "." },
  "files": [
    "app.ts", "vite.config.ts", "LocalCode.tsx",
    "node_modules/@example/flint-catalog/react/index.d.mts",
    "node_modules/@example/flint-catalog/react/Code.tsx",
    "node_modules/@example/flint-catalog/react/Tags.tsx",
    "node_modules/@example/flint-catalog/react/Desk.tsx",
    "node_modules/@example/flint-catalog-hints/index.d.mts",
    "node_modules/@example/flint-catalog-hints/Guide.tsx",
    "node_modules/@example/flint-catalog-hints/Hint.tsx"
  ]
}
```

For Vue, change the Catalog directory from `react/` to `vue/` and every
`.tsx` suffix to `.vue`. Keep your own `include` patterns and copy any
existing explicit `files` entries into this list. Add or remove entries as
you change the registrations. Use `npx tsc -p tsconfig.catalog.json` for
React or `npx vue-tsc -p tsconfig.catalog.json` for Vue.

### Combine packages and replace one editor

The [second package](../examples/starter/web/testdata/catalog-hints)
provides a guide page, a hint slot and localized hints. The host wraps the original
editor in [Vue](../examples/starter/web/testdata/catalog-local/LocalCode.vue)
or [React](../examples/starter/web/testdata/catalog-local/LocalCode.tsx).
The guide and field use the same translation key.

```ts
import { hints } from '@example/flint-catalog-hints'

export default defineConfig(() => flintBuild('vue', {
  extensions: [catalog, hints('vue')],
  overrides: {
    fields: { 'catalog.code': './LocalCode.vue' },
    messages: { en: { 'catalog.codeHint': 'Enter a code in uppercase.' } },
  },
}))
```

Use `overrides` to replace existing package fields, pages, slots or translations.
A missing target fails the build. Packages cannot claim the IDs `application`
or `Flint`. The build reports both package IDs for a duplicate contribution,
even if the host also replaces it. A package declares `messages` by locale
using dotted keys such as `catalog.codeHint`. Locale matching ignores case.
Flint reserves `error.*` and `recordCount.*`. The English replacement above
leaves the Russian text intact. The manifest lists `extensions` and records
the active source of each custom component and locale/key pair in `owners`.
These diagnostics grant no permissions.

Register the guide on the server with `flint.Page` as in
[the host](../examples/starter/web/testdata/catalog-hosts/host/host.go).
To remove it, drop the module and its package and overrides, rebuild the
client and restart. The original Catalog editor remains installed.

### Ship a prebuilt client

A Go package can distribute the complete build alongside its modules.
Build once when the package changes. Include the manifest and lazy assets
in the same release. For example, the package can expose this helper.

```go
//go:embed all:dist
var client embed.FS

func ConfigureClient(cfg *flint.Config) error {
    files, err := fs.Sub(client, "dist")
    if err != nil {
        return err
    }
    cfg.Client, cfg.ClientFS = flint.Vue, files
    return nil
}
```

Import `embed`, `io/fs` and `github.com/assurrussa/flint`. Call the helper
before `flint.New`. Consumers need no Node toolchain until they customize
the client. A single `ClientFS` supplies one complete build. Combining
different UI packages requires building their shared registry together.

### Verify and upgrade

Run `make test-extensions` from Flint. The clean consumer resolves Catalog
from a private Go proxy and installs the same npm archive for React and
Vue. Each client bundle is exercised on both hosts. The
[Playwright scenarios](../examples/starter/web/tests/catalog-package.spec.js)
cover restricted records, different policies, the two code bindings, empty
and populated selections, independent edits, publication and mobile width.
The two-tab scenario [compares the draft SKU with the server value at
390 px](catalog-conflict-react.png). Accepting the newer SKU updates the
grid while the unsaved price remains in its own editor.

For existing hosts, see [upgrading the extension SDK](#upgrade-an-existing-client)
and run `make test-upgrade` when verifying upgrades against a prior revision.
