# Flint

Flint adds an admin panel to a Laravel Go application. Use the embedded React or Vue client for model-backed lists and forms, build [your own pages](docs/custom-pages.md), or combine both. The panel provides authentication hooks, authorized navigation, a shared layout and an optional [notification center](docs/notification-center.md).

[Documentation](https://assurrussa.github.io/flint/) ·
[Getting started](https://assurrussa.github.io/flint/docs/installation) ·
[API reference](https://assurrussa.github.io/flint/reference/packages) ·
[Context7](https://context7.com/assurrussa/flint) ·
[Markdown for AI](https://assurrussa.github.io/flint/llms.txt)

## Start here

Choose how people will sign in before registering the panel.

| Application | First sign-in |
| --- | --- |
| [New Laravel Go project](docs/installation.md#new-project-without-a-site-login) | Add `flint.IndependentAuth()`, run `go run . migrate` and `go run . flint:admin:create owner@example.test`. Open `/admin/login`. The first account becomes the owner. |
| [Site with an existing login](docs/installation.md#existing-site-with-a-staff-policy) | Keep Laravel Auth and the site's session. Set `LoginURL` to the site's sign-in route and supply a staff policy in `Config.Authorize`. |

The stock Laravel Go welcome page has no `/login` route. Use the first path
until the site supplies its own login. Both paths support embedded React and Vue.

[Read the Flint guide](docs/index.md), follow [Installation](docs/installation.md),
or [add a page with only Go](docs/first-panel.md).
For an existing back office, use the [admin migration roadmap](docs/admin-roadmap.md)
to decide what belongs in the host and what Flint already supports.
For an existing installation, see [Upgrading Flint](docs/upgrading.md).
Look up a [Go function](docs/go-api.md), [client SDK export](docs/sdk.md)
or [Artisan command](docs/cli.md).
To build a reusable component, follow [the extension walkthrough](docs/extensions.md).

- **Add Flint to your app:** [the minimal runnable example](examples/minimal) has its own site, embedded Flint, and one optional custom module. The normal client needs neither Node nor a separate frontend build.
- **Keep your Laravel handlers.** [My posts](docs/standalone-forms.md) connects a DataGrid and standalone forms to the application's routes, validation and use cases.
- **Add a model-backed CRUD screen:** [Your first resource](docs/resources.md) separates the Laravel Go model, the Flint resource, and the application build.
- **Try or deploy the full application:** [the Flint starter](examples/starter) remains the single full starter for Go and Dokploy. It includes independent accounts, Access, theme editing, deploy configuration and optional integrations.

From the repository root, run `make minimal-react` or `make minimal-vue`.
For the full starter, run `make starter-assets` and `make starter-init` once on a fresh
checkout. Create your first Flint account as shown in the [starter sign-in steps](examples/starter#run-the-example), then run `make starter-react` or `make starter-vue`. Run `make help` for local commands.

The [personal workspace guide](docs/workspace.md) covers saved table views,
project appearance and per-account display settings. See also
[form layouts](docs/resource-forms.md), [stable slugs](docs/resource-forms.md#stable-url-segments),
[saving one section at a time](docs/resource-forms.md#save-one-section-at-a-time),
[related records and the SDK picker](docs/relation-forms.md), [reactive forms and order items](docs/reactive-forms.md),
[record and bulk actions](docs/resource-actions.md), [CSV and XLSX exports](docs/resource-export.md),
[CSV and XLSX imports](docs/resource-import.md), [background operations](docs/background-operations.md),
and [record search and dashboard widgets](docs/navigation-dashboard.md).

Connect an assistant with a [local MCP key](docs/mcp.md) or
[Remote MCP over HTTPS with OAuth](docs/remote-mcp.md). Employees can allow
reads and opt into [proposals to create or update records](docs/remote-mcp.md#propose-a-change).
Only the employee who granted access can apply or reject a proposal in Flint.

For help with the public API, [use Context7](docs/context7.md) with the
library ID `/assurrussa/flint`. It works before you run the application.

For IDE assistance, [Developer MCP](docs/developer-mcp.md) describes the
registered resources, form layouts, relationships and active React or Vue
build. It runs locally with a separate credential and has no record tools.

## Workflows

Each optional workflow lives in its own Go package under [`workflows/`](workflows).
- [Administrator invitations](docs/admin-invitations.md): queues the invitation,
  waits for a decision and handles expiry. Off by default. Source: [`workflows/admininvite`](workflows/admininvite).
- [Queue monitor](docs/queue-monitor.md): optional read-only depths from native Laravel queue drivers.
- [Workflow monitor](docs/workflow-monitor.md): optional read-only panel view over the Laravel journal.

## Add Flint to a Laravel application

Use Go 1.27.5 and Laravel Go v0.4.0. Start with the [complete entry point for
a new app](testdata/first-login/main.go) or, for an existing site, use its own
staff policy in a function that returns an error.

```go
panel := flint.New(flint.Config{
    LoginURL: "/staff/sign-in",
    Authorize: policies.PanelPrincipal,
}, flint.Shell()...)
return panel.Run(bootstrap.Options())
```

`Shell` adds a dashboard, sidebar, breadcrumbs and navigation search without
requiring CRUD or database tables. Pass your modules to `flint.Shell(reports, posts)`
or select individual modules in `flint.New`. See the [host integration guide](docs/host-application.md)
for named routes, permissions and a working dashboard shortcut.

`Panel.Run` registers the panel alongside the host's packages and manages its
HTTP services. The host retains its own routes, authentication and database
configuration. A plain link to `/admin` loads the panel. Set `Client: flint.Vue`
to use Vue. After adding a module that stores data, run `go run . migrate`.
To add role management later, follow [the Access migration](docs/access.md#move-an-existing-site-to-access).

### Change the panel URL

Set `BasePath: "/panel"` in `flint.Config` to move the entire panel, including
Flint's own sign-in, forms and module routes. Module declarations keep relative
routes such as `/about`; use `flint.PanelURL(r, "/about")` in module handlers and
`panel.URL("/about")` from host code. Host login (`Config.LoginURL`), site routes,
and external APIs such as Laravel's `Routes.API` are separate and do not move.
Shared vendor assets and the public brand used by the host also keep their
published URLs.

`BasePath: "/"` is available for a dedicated panel. Do not register a host
homepage or other colliding routes there. Flint does not install an origin-wide
service worker in this mode; native HTML forms use the ordinary server-side
CSRF flow.
For independent auth, Flint’s
separate session cookie keeps its host-only, HttpOnly policy and scopes its
`Path` to the new base; a prefix change may require users to sign in again.
The host's Laravel session and the SSO provider's cookies are unchanged.
For AuthHub register the URL returned by `panel.AdminSSOCallbackPath()` on the
application origin. A custom SSO provider must implement
`flint.AdminSSOWithCallback` to use a non-default base.

### Optional model-backed CRUD

To manage a seller's products or link a product to several stores, add
[relation tabs](docs/relation-manager.md) to a resource. The embedded React
and Vue clients keep the parent draft open while related records are saved.

Use a [repeater](docs/reactive-forms.md#save-children-with-the-parent) when
the parent and its children must save together. The starter order form
filters products by seller, previews prices and totals, and commits the
order and its items in one transaction.

Use [record actions](docs/resource-actions.md) to confirm, process or cancel
saved orders from the row menu, detail view or page selection. Define the
form, policies and allowed changes once in Go for both embedded clients.
[Use the same action on a custom page](docs/resource-actions.md#use-an-action-on-a-custom-page)
with `flint.DescribeAction` and `RecordActionButton` in the React and Vue SDKs.

[Record history](docs/resource-history.md) lets staff compare changes made by
the application and the panel, then restore selected fields when authorized.
The optional audit log lists events without loading their snapshots.

Use [resource exports](docs/resource-export.md) to download all matching
orders or select orders across pages. Choose columns and arrange them
before downloading CSV or XLSX. The host limits the available fields and
grants export permission separately from viewing or editing an order.

In **Demo products**, [import a CSV or XLSX file](docs/resource-import.md).
Map columns and check matches by seller and SKU without changing the catalogue.
Confirm a clean preview to save the whole file in one transaction and see
each row's result. On an existing starter, [migrate the catalogue](docs/resource-import.md#upgrade-the-starter-catalogue)
before accepting writes.

For a complete example with the host's existing sign-in, see
[Add a product resource](docs/installation.md#add-products-to-the-same-panel)
and its [executable Go example](example_model_test.go).

Create a typed registration and pass it to `flint.CRUD(category)` in `flint.New`, alongside the other modules you want. For example:

```go
// fields is github.com/assurrussa/flint/resource/fields.
category := flint.Model(flint.Resource[models.Category]{
    Key: "categories", Title: "Categories",
    Fields: []flint.Field{
        fields.Text("name", "Name", fields.Column("display_name"),
            fields.Editable(), fields.Required(), fields.Filterable()),
    },
    Concurrency: flint.Concurrency{RevisionColumn: "revision"},
}, flint.ModelOptions[models.Category]{
    Scope: policies.CategoryScope, Authorize: policies.Category,
})
```

Open `/admin/categories` for the resource. The same [DataGrid](docs/datagrid.md) can also be used on a custom page without registering CRUD. The `settings` key is reserved for the panel. Pass only the modules you need to `flint.New`.

`Scope` restricts which records a user may see. `Authorize` checks operations and receives the selected model for updates and deletes. Return `resource.ErrForbidden` for a denial. Declare only data the panel is allowed to expose. `Column` defaults to `Key`. URLs, filters, forms and errors use the public key. Flint validates the binding during application startup.

Use an `int64` revision column to prevent overwriting concurrent changes. Every writer of the model must advance it. For legacy rows, use a nonnegative starting revision. A resource can explicitly permit last-write-wins or supply its own typed write callbacks. `AfterWrite` receives the transaction context. Use that context with the same database for any record that must commit or roll back alongside the change.

The runnable consumer in [examples/starter](examples/starter) includes policies, migrations, local login, a host React page and one resource shared by both Flint clients. Its [environment template](examples/starter/.env.example) includes a working local configuration and the commonly used Laravel Go settings.

### Identify the panel account

To let people edit their own details in either login mode, add
[profile fields](docs/admin-auth.md#add-fields-to-the-current-users-profile).
The host supplies the fields, validation and storage. Both embedded clients
render the form on the standard profile page.

Flint uses the authenticated Laravel user's ID by default. To use another identity provider, set `Config.ResolvePrincipal` to a function that returns the stable account identity from trusted authentication state. Flint resolves the principal once before panel authorization. Policies and profile callbacks can read it with `flint.PrincipalFrom(ctx)`. With a custom resolver, use that principal for panel authorization, resource scope, permissions and profile display. Laravel continues to expose the host session through its own authentication API.

```go
func resolvePanelPrincipal(r *web.Request) (flint.Principal, bool, error) {
    account, found, err := staffSessions.Account(r)
    if err != nil || !found {
        return flint.Principal{}, false, err
    }
    return flint.Principal{Namespace: "staff", Subject: account.ID}, true, nil
}
```

Use a stable namespace of up to 128 bytes from `a-z`, `0-9`, `.`, `_` and `-`. Flint reserves `laravel` for the host adapter and `flint-admin` for its own accounts. The subject can use up to 4096 bytes and must contain a non-whitespace character. Account IDs are case-sensitive. The resolver returns `found=false` for a guest and an error for a provider failure. The panel still checks admission after resolving the principal. The default adapter preserves existing language and appearance preferences.

### Use Flint's separate sign-in

Pass `flint.IndependentAuth(...)` to `flint.New`. Run the host commands below and open `/admin/login`.

```sh
go run . migrate
go run . flint:admin:create editor@example.test
```

The command prompts twice for the administrator's password. Flint stores its own account and password hash. Use at least 12 characters and keep the password within bcrypt's 72-byte input limit. Application users keep signing in through the site's own form. Without `flint.IndependentAuth(...)`, Flint uses the existing Laravel-host sign-in.

Flint uses the `flint_admin_session` cookie, scoped to the configured panel path (by default `/admin`) on the current host. The session expires after 120 minutes of inactivity. Production deployments should use HTTPS and set the application's public URL accordingly. Login rotates the cookie and CSRF token. Logging out from the panel revokes the server-side session in Flint. The site keeps its own cookie and session.

Flint rejects requests that carry multiple cookies named `flint_admin_session`. Opening the public login page with conflicting cookies clears the cookie scopes that could reach the page and starts a fresh guest session.

An independent account can sign into the panel. Use `flint.PrincipalFrom(ctx)` and the `flint-admin` namespace in any additional panel policy, model scope or business policy. The subject is the stable Flint account ID. Choose a deliberate mapping before exposing host records through CRUD. If you supply a profile module, read identity from the Flint principal. Flint otherwise adds a profile with the independent account's email and sign-out control. Configure a shared Laravel cache when login attempts need to be counted across application instances.

Independent login, setup, MFA, recovery and invitation acceptance use the same Inertia application document as the panel, but a separate guest layout built into both client bundles. The guest components require JavaScript and submit ordinary forms to Flint's existing authentication routes. One-time material is read from private document initialization data and never shared as Inertia props or history. Custom panel clients that use independent authentication must keep the `Flint/Guest` page or provide their own guest layout, and rebuild with the current SDK. This does not change the host application's login pages or sessions.

### Configure Flint table names

Flint uses the first nonempty value from `Config.TablePrefix` and `FLINT_TABLE_PREFIX` in the Laravel environment, with `flint_` as the default. Choose the prefix before the first Flint migration in a database. Changing the prefix later requires moving the tables explicitly because Laravel records which migrations have run.

Use a lowercase ASCII letter followed by lowercase ASCII letters, digits or underscores. The trailing underscore is part of the value. Laravel Go v0.2.0 normalizes environment values before Flint receives them. Surrounding whitespace can be stripped even from quoted values in a dotenv file. Flint validates the resolved prefix and checks `Config.TablePrefix` exactly as supplied. Flint validates all built-in SQL names at registration, including names for modules that are disabled. The prefix applies to Flint-owned tables. Application models and Laravel framework tables use their configured names.

## Compose the panel

[Share a complete back office between applications](docs/backoffice.md)
shows how two Laravel hosts install and upgrade one panel package while
retaining their own accounts, models, permissions and routes. Run
`make test-backoffice` to reproduce both installations with React and Vue.

Use `flint.New` to choose which features to install. Without modules, the authenticated `/admin` page and Flint's error page use the default Flint palette. A host can add [sidebar icons, counts and labels](docs/modules.md#sidebar-icons-counts-and-labels) to authorized links.

A panel can consist entirely of application pages. This example serves
`/admin/analytics` with an authorized menu entry, breadcrumbs and a personal
inbox. Build the `Analytics` component in your [custom client](#build-a-panel-with-custom-components)
and run the host migrations for the inbox.

```go
panel := flint.New(config,
    flint.Sidebar(), flint.Breadcrumbs(), flint.NotificationCenter(),
    flint.Page(flint.PageOptions{
        ID: "analytics", Path: "/analytics", Title: "Analytics", Component: "Analytics",
    }),
)
```

See [analytics and moderation](examples/starter/web/testdata/consumer/custom_pages.go)
for initial data, separate JSON handlers and a hidden detail page.

A feature package can supply its own models and policies through `Module.Resources`.
Install `flint.CRUD()` once to serve the resources from all enabled modules.
Try the [Laravel model and forms](examples/laravel-resource), [optional About module](examples/minimal)
or [Laravel cache driver](examples/laravel-driver). The [module guide](docs/modules.md#extending-flint-and-laravel)
shows how to combine them and add authorized settings.

```go
flint.New(
    flint.Config{Authorize: policies.PanelPrincipal},
    flint.Dashboard(), flint.CRUD(category), flint.ProjectAppearance(policies.AppearancePrincipal),
    flint.Sidebar(), flint.Breadcrumbs(), flint.Version(),
    flint.Search(), flint.Locale(), flint.PersonalTheme(), flint.Settings(),
    flint.Profile(flint.ProfileOptions{Identity: profileIdentity, LogoutURL: "/logout"}),
)
```

See the [module and runtime guide](docs/modules.md) for optional workers, migration order, and what remains when a module is disabled.

Each module can supply routes, migrations, navigation and UI slots. Add a `flint.Module` from the host or another package in place of a built-in module to replace it. The core owns `GET /admin`. A module can set `RootPage` to supply its content. Slot rendering follows `Order`, then component ID. A module's `Share` callback can pass data to a custom component through `PanelState.SlotProps` using that component's ID. Navigation and search use the registered destinations that the signed-in user is authorized to view.

Use [native Laravel Go scopes](docs/native-scopes.md) as filters and [link to a selection](docs/resource-links.md) from a record. A module can also declare [quick links in the header and dashboard](docs/header-links.md) for both React and Vue.

Set `Resource.Titles` and `Field.Labels` to supply host translations for `en` or `ru`. The language and personal color mode modules each store preferences by account. The native logout form uses the host's local POST route and CSRF protection. After enabling a module with migrations, run `go run . migrate` in the host application.

### Settings

[Notification preferences](docs/notification-preferences.md) are opt-in: the host declares event defaults and verified contacts, and the signed-in panel member chooses delivery under **Profile → Settings → Notifications**. Sending and queueing remain standard Laravel Notifications; no provider is required by Flint.

`flint.Settings()` adds `/admin/settings` to the sidebar and profile menu when the user has an available section. `flint.PersonalTheme()` and `flint.Locale()` contribute their controls to **Interface**. Pass `flint.Locale(flint.LocaleOptions{Default, Supported, Messages})` to enable additional BCP-47 languages (including `Dir: "rtl"`) and server-shared translations; client apps can also register UI strings with `registerMessages(locale, dict)`. `flint.ProjectAppearance()` contributes **Project appearance** at `/admin/settings/appearance`, which also works as a standalone page. The settings entry opens **Interface** when available, then **Project appearance**, then the first available host link.

A host module can contribute a local link to its own account security page.

```go
flint.Module{
    ID: "app.account-security",
    Settings: []flint.Setting{{
        ID: "app.account-security",
        Group: flint.SettingSecurity,
        Title: "Security",
        Titles: map[string]string{"ru": "Безопасность"},
        URL: "/account/security",
        Authorize: policies.AccountSecurity,
    }},
}
```

`Setting.Authorize` controls whether the link or control appears. The host also enforces access at its routes. Use `SettingInterface` or `SettingAppearance` with a `Component` registered in the SDK `slots` map to add a control. The React and Vue SDKs export `SettingComponentProps` with the shell props, `setting`, and optional `data` from `PanelState.SlotProps[setting.ID]`. To replace a built-in control, override its slot ID in `flintBuild`. The built-in IDs are `flint.settings.theme`, `flint.settings.locale`, and `flint.settings.appearance`.

## Declare CRUD filters

Declare exact filters and typed conditions beside each resource. The model can stay in the Laravel application without importing Flint. An exact filter refers to a readable field by its public key, even when Laravel maps it to a different column.

```go
options.Filters = []crud.Option[Category]{
    crud.WithFilters(crud.Exact[Category]("name")),
    crud.WithFilters(crud.Toggle("active", "Only active", func(
        query *model.Builder[Category], enabled bool,
    ) *model.Builder[Category] {
        return query.WhereEq("enabled", enabled)
    })),
}
```

Existing models can still provide defaults through `FlintFilters() []crud.Filter[Category]`. Use `crud.ExcludeFilters[Category]("name")` when a registration must omit an inherited filter. `Field.Filter` and `FlintFilters()` share the same namespace. Flint applies exclusions to inherited filters before adding resource filters. To replace an inherited key, exclude it and add its replacement. Duplicate effective keys fail application startup.

Use `crud.Scope` for a predicate with a `bool`, `int64`, or `string` input. Flint validates `filter.<key>` parameters before invoking any condition. It applies each condition as a separate `AND` group on top of the application's access scope. The same predicates apply to rows and the result count.

New filters skip empty and absent inputs and accept explicit `false` or `0`. Unchecking a previously enabled toggle omits its parameter. Older exact text filters declared with `Field.Filter` continue to match the empty string when a URL explicitly requests it.

Operators can [remove one applied filter](docs/datagrid.md#remove-one-active-filter).
The host can [set defaults and narrow a list](docs/datagrid.md#defaults-and-context-for-model-lists)
or [change the heading action](docs/resource-actions.md#add-an-action-to-the-list-heading)
based on the effective filters.

The resource list can refresh the current query, preview its readable fields, and delete an authorized row after confirmation. Versioned deletions use the row revision so a concurrent update requires another review.

Choose the [presentation of each resource](docs/datagrid.md#resource-presentation) in Go. For example, the starter opens product details in a drawer, creates products in a dialog and edits them on a full page with localized tabs.

## Appearance

The default Flint palette pairs crimson actions with neutral surfaces in light mode and rose actions with graphite surfaces in dark mode. Inter, Manrope and Fira Code ship with both clients, including Cyrillic. A new account follows the device. Switch between System, Light and Dark in the header. Flint saves the choice to the panel account across browsers.

See the [project appearance screen](docs/starter-appearance-vue.png) in the Vue starter.

The [gradient controls](docs/starter-gradient-react.png) offer four editable presets. Choose **Smooth**, **Fast** or **Static** and check the sample button before applying changes. The panel and guest screens respect the device's reduced motion setting. Existing gradients without a speed stay static.

At `/admin/settings/appearance`, the panel shows the project palette and primary button fill. Pass the edit policy to `flint.ProjectAppearance`. Editors can preview Flint, Ocean, Graphite, Emerald, Violet, or Mono in both modes side by side and choose the palette fill, a solid color, or a two-color gradient. The preview stays local until they apply it. A revision guards concurrent project edits.

Light and dark themes can each set an accent. It supplies the theme's base colors for the panel and guest forms, including the sidebar, surfaces, borders, and the primary button fill when it follows the palette. An explicit link color, page background, or primary button fill takes precedence. Reset returns the draft to Flint. Existing installations keep their saved palette and overrides until an editor applies a change. Run the host's `go run . migrate` when upgrading an installation with `ProjectAppearance` enabled.

Each mode has its own **Page background** controls. Choose a solid color or gradient and move **Background intensity** to preview it. A new background starts at 12%. At 0% the canvas is white in light mode and graphite in dark mode. At 100% it uses the chosen colors, with extra shading if a gradient needs it for readable text. Resetting the background leaves the accent, links, buttons and other mode intact.

The preview, panel and guest pages use the same settings. Existing solid backgrounds without an intensity keep their exact color. Flint softens older gradients only as needed for legibility. Go applications can set `appearance.Background.Intensity` to a pointer to an integer from 0 to 100. Use named fields for `appearance.Background` literals. The setting uses the existing theme JSON.

Both clients and the built-in sign-in forms use the project fill for primary actions. Secondary and destructive buttons stay distinct. Text fields and primary actions are compact on desktop and at least 44 px high on touch screens. The logo controls use the native file picker; its button and filename follow the browser’s language.

## Call panel operations from Go

Keep the `*flint.Panel` you register in `laravel.Options.Packages`. Set `Config.Authorize` to check admission for both the browser and Go callers. Opt-in RBAC (`flint.Access(...)`) can also supply admission. Keep rules that apply across transports in the shared admission and operation policies. HTTP middleware and custom route callbacks apply to browser requests.

For shared appearance edits, install `flint.ProjectAppearance(policies.ChangeAppearance)`. Each policy takes a `context.Context` and a `flint.Principal`. Users admitted to the panel can read its project appearance. The appearance policy also checks edit access. Return `resource.ErrForbidden` to deny the operation.

Register a separate `*flint.Panel` for each Laravel application. Bind the caller's context to that application using `app.Context(ctx)`. Authenticate the producer of each command in the host adapter and pass the resulting identity with `flint.WithPrincipal`.

```go
func changePalette(ctx context.Context, app *laravel.App, panel *flint.Panel,
    principal flint.Principal, palette string,
) (appearance.Outcome, error) {
    ctx = flint.WithPrincipal(app.Context(ctx), principal)
    project, err := panel.ReadProjectAppearance(ctx)
    if err != nil {
        return appearance.Outcome{}, err
    }
    project.Palette = palette
    return panel.SaveProjectAppearance(ctx, project)
}
```

The public `github.com/assurrussa/flint/appearance` package defines the project, outcome and errors. Use `errors.As` to handle an `*appearance.ConflictError` and inspect `Current` before submitting another edit. A successful save returns the resulting settings and `Changed`. Missing identity returns `flint.ErrUnauthenticated`. Use the registered panel instance and enable the project appearance module before calling these methods.

### Read a registered resource

Use `ListRecords` for a page and `ReadRecord` for a single active record by
its exact ID. Both use the resource's list policy and scope. A reader can
open the detail even when the edit form is forbidden.

```go
func productDetail(ctx context.Context, app *laravel.App, panel *flint.Panel,
    principal flint.Principal, id string,
) (resource.RecordDetail, error) {
    ctx = flint.WithPrincipal(app.Context(ctx), principal)
    return panel.ReadRecord(ctx, "products", id)
}
```

`RecordDetail` contains `ID` and `Values` keyed by public field name. Values
use the panel's display format, including related labels and RichText summaries.
`HideOnIndex` alone keeps a field visible in the detail. Unreadable fields,
`HideOnDetail` fields and uploads are omitted. The result carries no edit
revision, actions or form choices. See [operation boundaries](docs/architecture.md#application-operations)
for error handling and guidance on external clients.

### Update a registered resource

Use `ReadRecordForUpdate(ctx, key, id)` to retrieve a record and its revision before editing. The resource's `Scope` and `Authorize` callbacks run for both Go and browser calls. Host callbacks that support Go callers can obtain the identity with `flint.PrincipalFrom(ctx)` and resolve its team or other scope from application data.

```go
func disableCategory(ctx context.Context, panel *flint.Panel, id string) (resource.UpdateOutcome, error) {
    record, err := panel.ReadRecordForUpdate(ctx, "categories", id)
    if err != nil {
        return resource.UpdateOutcome{}, err
    }
    return panel.UpdateRecord(ctx, "categories", id, resource.UpdateCommand{
        Revision: record.Revision,
        Values:   map[string]any{"enabled": false},
    })
}
```

Pass strings for text fields, Booleans for Boolean fields, and signed Go integers for integer fields. An omitted key leaves the field unchanged. A `nil` value clears a nullable, nonrequired field. Zero values such as `false`, `0`, and `""` are explicit edits. Flint validates these values against the resource definition and returns the resulting record and `Changed`. Integer fields in the returned record use decimal strings, so send native Go integers when making a new patch.

For a model field with a custom JSON or text decoder, pass a value of the field's named Go scalar type. Its decoder handles the HTTP representation. Use `ModelOptions.ValidateCreate` and `ValidateUpdate` for [Laravel rules and row actions](docs/datagrid-resource-map.md#validate-a-resource-and-add-a-row-action) shared by HTTP and direct operations.

For [linked records](docs/relation-forms.md), pass the selection as a
`[]string` of IDs. A snapshot-based edit needs the original `Snapshot`
from the edit form in place of a numeric `Revision`.

Handle `resource.ErrNotFound` for an absent or out-of-scope record, `resource.ErrForbidden` for a denied operation, and `*resource.ConflictError` for a stale revision.

For a named operation, [execute a record action from Go](docs/resource-actions.md#call-an-action-from-go)
with `ExecuteRecordAction` or `ExecuteBulkRecordAction`. Both check the same
permissions, state and revisions as the browser.

## Roles and permissions

Enable opt-in panel membership, scoped roles, and shared permission checks with `flint.Access(...)` (set `AccessConfig.Headless: true` if you only want the API without the UI page). The [access guide](docs/access.md) covers bootstrap, startup readiness, host policies, background refresh and Redis.

For independent administrators, see [administrator authentication](docs/admin-auth.md). To send and verify one-time email codes for application actions, see [host confirmations](docs/otp.md).
It covers first-admin setup, MFA, account recovery, mail and AuthHub SSO.

## Build a panel with custom components

1. [Prepare the client](docs/installation.md#choose-how-to-extend-the-panel) from the host Go module with `go run github.com/assurrussa/flint/cmd/flint-ui -client react` (or `-client vue`). It creates `flint-ui/react` or `flint-ui/vue` with a Vite project and a local `flint-sdk.tgz`.
2. Add `pages/Analytics.tsx` or `pages/Analytics.vue`. New scaffolds include `pagesDir: './pages'` in `flintBuild`. Existing projects can enable it in `vite.config.ts`. Discovered pages use the standard shell. Explicit `pages` entries take precedence and control their own layout. Register custom fields and slots explicitly with `fields` and `slots`.
3. Run `npm ci && npm run typecheck:extensions && npm run build` in the generated directory. The [extension check](docs/catalog-package.md#check-installed-extensions) includes lazy package components. Embed the resulting `dist` in the application's Go binary, select it as an `fs.FS` rooted at `dist`, and set `flint.Config.ClientFS` to that filesystem.
4. Restart the application. Flint validates the client, contract and component registry at startup. The browser loads that bundle from the configured panel (by default `/admin`). Clients built with older SDK archives should be rebuilt before changing the panel path.

Once the host boots, `go run . flint:prepare-ui` refreshes its selected SDK. Use the standalone command above to recover a missing or stale build.

Custom bundles use client contract 9. Rebuild older bundles before upgrading: contract 8 does not preserve all article heading levels, and contract 7 cannot open inline video nodes in saved rich text. Contract 6 also lacks article tables, code blocks, quotes and H4 headings. Forms use server-provided action URLs to decide which controls to render. To upgrade an older build, run the preparation command, [match the Vite peer and refresh the lockfile](docs/upgrading.md#refresh-an-existing-custom-client), then rebuild and embed `dist`. Preparation replaces the SDK archive and preserves source, Vite configuration and lockfile. Flint starts when the selected bundle contains the fields, pages and slots required by the installed modules.

Custom fields and pages can inherit the selected palette using `--flint-*` CSS variables and the public UI-SDK v2 primitives (`PageHeader`, `Panel`, `Button`, `Badge`, `Alert`, `Modal`, `Drawer`, `Tabs`, `FormField`, `Icon`, `SectionEditor`, `RichTextEditor`, `FileUpload`) plus hooks/composables (`useLocale`, `usePanelRequest`, `useWriteState`, `useSectionEditor`). Flint's stylesheet wraps all rules in `@layer datagrid, flint.tokens, flint.base, flint.layout, flint.components, flint.utilities;` so unlayered application styles override defaults predictably, and `flintBuild` splits pages and heavy editors (`richtext-tiptap`, `tus-upload`) into lazy chunks.

### Artisan CLI generators and diagnostics

Every Flint panel registers these Laravel Go CLI commands:

- `flint:make:resource NAME` — generates a typed `flint.Model` / `flint.Resource[T]` starter file. Use `--model example.com/shop/models.Product` to register an existing model. Add [`--revision-column revision`](docs/resource-modules.md) for a fixed revision column and a variadic field list.
- `flint:make:page NAME --auth=host` — generates a `flint.PageWith[T]` module and a screen. [Choose a policy](docs/extensions.md#generate-a-page-or-dashboard-widget) with `--auth=host`, `--auth=rbac` or `--auth=panel`. Use `--client both` for React and Vue.
- `flint:make:module NAME` — generates a self-contained `flint.Module` skeleton. Run `go run . flint:make:module --auth=host Catalog` for an application policy. The default RBAC permission requires Access. Choose [`--kind=resources`](docs/resource-modules.md) to group registrations under one ID using the existing CRUD provider.
- `flint:make:field NAME` — generates a reusable Go declaration and a React or Vue field. Use `--client both` to generate both editors at once. Choose the binding with `--key` and `--component`, the output with `--client`, `--dir`, `--pkg` and `--ui-dir`. Existing files require `--force`.
- `flint:make:widget NAME --auth=rbac` — generates a `dashboard.Custom[T]` widget with a registered Access permission. The same three [policy choices](docs/extensions.md#generate-a-page-or-dashboard-widget) and `--client both` apply.
- `flint:doctor [--json] [--strict]` — checks client bundle contract/manifest parity, `BasePath` and `Vite` safety, module inventory and migrations. Before serving traffic, [verify the installed schema](docs/installation.md#check-deployment-readiness) on each required writer.

### Customize a resource record preview

Register a slot named `flint.resource.<resource key>.detail` in the same
client build. For example, `flint.resource.categories.detail` replaces the
content of the Categories **View** dialog. Flint retains its header,
close controls and focus behavior; without a slot the regular field list shows.

The React or Vue component receives `RecordDetailProps`: the row's `id`
and its readable, display-ready `values`. Use your own component markup
for layout, links, or structured content. Stored values are data, not HTML;
do not render them as raw markup. The slot does not fetch additional data
or grant access to hidden fields.

### Action feedback

Flint's Go handlers own the type, title, and localized text of built-in operation notifications. An explicit Refresh delivers its notification with the updated Inertia list. With server-side sessions, the resource editor uses Inertia redirects and one-time flash data, with field errors on the form page. The editor uses the JSON action contract with cookie sessions or when session middleware is unavailable. Table deletion and project appearance saves deliver their operation notifications in JSON. Hosts with custom client bundles should rebuild with the bundled SDK to receive server-driven notifications.

React and Vue render the same payload, including through a custom notification provider. A failure to reach the server uses a catalog supplied as an Inertia once prop. The panel loads a fresh catalog when the locale revision changes and uses it across visits. A confirmed deletion followed by a failed reload keeps its confirmed status and prompts the user to refresh. Diagnostics retain their separate permission checks.

Flint compares decoded model fields and normalized appearance settings after applying authorization and revision checks. A valid request with the current values succeeds quietly and keeps the existing revision.

Successful changes to the personal color mode or interface language are reflected directly in the panel. The panel shows a notification if saving or applying the preference fails.

Both SDKs export `confirmAction({ title, confirmLabel, danger })` and `notify({ type, title?, message })` for custom components. Await confirmation before performing a destructive action. Notification types are `success`, `info`, `warning`, and `error`.

The built-in confirmation and notification providers are enabled by default. Custom apps can replace either one with `mountFlint({ feedback: { confirm, notify } })`. A custom confirmation provider receives an `AbortSignal` so it can close its dialog on navigation. Set either provider to `false` to disable it. Disabled confirmation declines the action, and validation remains visible in the form when cards are disabled.

In React and Vue, custom `notify` providers can key queued notices by
`notification.operationId`. Pass an optional `feedback.dismissOperation(id)`
to remove the matching notice when a result arrives, My operations displays
the job, or Flint clears notices. Ignore IDs that have already timed out.

### Server error diagnostics

Server failures include a request ID that matches the server log. To enable technical details, set `Config.DiagnoseError` to a function that checks a dedicated permission on the current `*web.Request` and returns a `flint.Diagnostic{Code, Reason}` from a display-safe mapping of `flint.Failure.Err`. An empty diagnostic or a policy error keeps details from the response. Configuration is optional and works in production with application debug disabled. Error pages use session flash to keep details out of browser history. Without session middleware, pages show the request ID and JSON responses still use the policy. Keep SQL, credentials, submitted values, error chains, and stack traces out of the diagnostic description.

Custom sidebar components receive `sidebarCollapsed` in their slot props. Use it to present icon navigation on desktop and retain accessible labels for each destination.

See the [architecture](docs/architecture.md) for module ownership, the identity boundary and the implementation roadmap.

## Coordinate work across replicas

Install the optional `github.com/assurrussa/flint/locks` package in your Laravel Go application options. It works in handlers, jobs and commands that receive the application's context.

```go
options := laravel.Options{
	Packages: []laravel.Package{locks.Package{}},
}

// In a job or handler, use a context with the job or request deadline.
acquired, err := locks.From(ctx).WithTryLock(ctx, "catalog:rebuild", rebuildCatalog)
```

The package uses Laravel's `default` Redis connection. Set `RedisConnection` on `locks.Package` or set `FLINT_LOCKS_REDIS_CONNECTION` to use a named connection. Each lock attempt can retry a failed pool lookup. Once the service finds the pool, it uses that Laravel-owned pool until the app closes.

The default namespace comes from `APP_URL` and `APP_ENV`. Use the same `Namespace` or `FLINT_LOCKS_NAMESPACE` on replicas of one installation and different values for separate installations that share Redis. Pass a `locker.Store` in `locks.Package{Store: adapter}` to use your own backend.

`WithTryLock` returns `acquired == false` without an error when another worker holds the lease. `WithLock` waits within the provided context. The lease is renewed automatically, and the callback context is canceled if ownership is lost. Observe that context in the protected work. Keep database transactions, uniqueness constraints and fencing where correctness depends on them, including writes that must reject a stale worker. [Locker lease API](https://github.com/assurrussa/locker/tree/v0.1.0)

## Build and check Flint

Compare public packages and client types with `make check-api FLINT_API_BASE=bd55f25`.
Run `make test-api-consumers` for the earlier Catalog and standalone grids.
See [API compatibility](docs/api-compatibility.md) for baselines and migration rules.

Use `make coverage-root` for a SQLite statement profile of the public Go package.
It ignores external test fixtures. `make coverage-all` runs all five Go modules
with the same instrumentation, including callers in the Starter and adapters.
It requires the disposable databases for `make test-integration-db` below,
the four `FLINT_TEST_IMPORT_{SHARED,MIXED}_{POSTGRES,MYSQL}_URL` databases,
two distinct PostgreSQL databases for `FLINT_TEST_RBAC_FANOUT_PRIMARY_URL`
and `FLINT_TEST_RBAC_FANOUT_STALE_URL`, and a disposable Redis Unix socket
at `FLINT_TEST_REDIS_SOCKET`. Use fresh databases on every run.

Both commands print the report directory under the system temporary directory
or `FLINT_REPORT_DIR`. Open `coverage.html` to inspect the source. The report
includes Go's `root.cover`, `functions.txt`, and a `summary.json` with the
revision, module results and optional skips. The report records a SHA-256 digest
of the root Go sources and a `statements`
section with covered and missed counts, per-file totals and uncovered ranges.
A covered block counts once across packages. The command writes the report
before failing below 85% for `root` or 92% for `all`. It compares statement
counts before rounding. A change to HEAD or the measured Go sources during
the run invalidates the result. Run `python3 -B scripts/test_coverage.py` to check
the arithmetic. Compare two fresh runs with the same source digest and mode
by inspecting `statements.files` and the recorded skips. Only statements in
`github.com/assurrussa/flint` enter the denominator.
Independent browser processes, internal packages and client code need their own
checks. Avoid publishing reports containing application source or local paths.

### Test documentation

Run `make deps docs-deps browser-install` for setup. Then run `make docs-check`
to check links, the API reference, Go examples and interactive React and Vue
examples. The [documentation checks](CONTRIBUTING.md#check-the-documentation)
also cover a fresh consumer and the public installation revision.

### Quick checks during development

Use Go 1.27.5, Python 3, Node 24, npm and GNU Make from the repository root.
Install the UI dependencies once with `npm --prefix ui ci` or use the existing
`make deps` setup. Run `make check-fast` after a small change. It runs these
steps in order, even with `make -j`. Either step also works on its own.

| Command | Scope |
| --- | --- |
| `make check-fast-go` | Release-report regression tests and selected tests from all five Go modules, including minimal embedding, access control, SQLite CRUD, DataGrid, Starter CLI and adapters. No Node setup required. |
| `make check-fast-ui` | Incremental type checking for React and Vue, then selected Node tests for SDK exports, access, forms and grid settings. |

The [Go selection](scripts/test-fast.py) fails if a named test goes missing
or skips. Go uses its normal cache and defaults to two processors here.
Set `GOMAXPROCS=1` to use one. Node runs at most two test files at once.
TypeScript stores its incremental data under `ui/node_modules/.cache`.
The first run can take longer while dependencies compile.

Run `make test-client-compatibility` with Chromium and the Starter web
dependencies installed to check an older contract-9 client against current
Go code. The test requires local Git commit `5680d48`. For React and Vue it
checks a read-only seller catalog and editable sellers against the previous
dist, then refreshes the old scaffold through standalone `flint-ui` and
repeats both checks. The [client recovery guide](docs/installation.md#match-a-custom-client-to-the-registered-resources)
explains which apps require a rebuild.

For [first login](docs/installation.md#reproduce-the-first-login), run
`make docs-test-install` for the public installation guide or
`make test-first-login` for the checked-out commit. Both use Docker and the official Laravel Go template.
Use `make test-generated-components` to exercise the [new CLI policies](CHANGELOG.md)
in built React and Vue applications. Run `make test-sso` to check
[AuthHub rotation and sign-in recovery](docs/admin-auth.md#recover-from-an-unavailable-sso-session)
with a local TLS issuer. All three checks use the Starter's Chromium setup.

### Full checks before integration

For a release rehearsal, follow the [version matrix and release checklist](docs/releasing.md).
`make rehearse-rc` tests six fresh installations and exports the proposed Go
dependency patches for the [next candidate](docs/releasing.md#rehearse-the-module-set).
It leaves the checkout and its tags untouched.
`make release-check` includes `check-all`, the [adapter installs](docs/integrations-release.md)
and the [six upgrade and recovery cases](docs/consumer-upgrade.md#rehearse-an-upgrade-and-recovery).
It requires a clean Git checkout and provisions disposable databases through Docker.

Finish with `make check`, or `make check-all` when running the SQL matrix.
The quick checks omit the rest of the suite, full vet, formatting, lint,
regeneration checks, browser scenarios and clean consumers. For the full
setup, run these commands from the repository root.

```sh
make deps
make lint-install
make browser-install
make check
```

`make lint-install` builds the pinned golangci-lint version into the ignored
`.cache/tools` directory. The Make targets use it when installed and otherwise
look for `golangci-lint` on `PATH`. The configured formatters, including
gofumpt and gci, come with golangci-lint. Run `make fmt` to apply the same
formatting rules that `make fmt-check` verifies.

`make check` runs the Go suite (including the minimal example and SQLite),
format and lint checks, UI checks, Chromium scenarios for React and Vue, and a
clean consumer that installs the packaged module and both SDKs. Go tests,
vet and lint cover the root, starter, GoUploads, Media Resizer and MCP modules.
Three further clean builds each require a single integration to check that
its declared dependencies work without the checkout's local replacements.
The consumer
checks the independent guest Inertia screen and its private initialization boundary, and verifies
that a custom bundle without `Flint/Guest` is rejected only when independent
authentication is enabled. The gate also compares the generated bundles, SDK
archives and scaffold lockfiles with a fresh build.
Run `make ui-build` to refresh those files after UI changes. See `make help`
for individual commands and [the starter checks](examples/starter#run-the-checks)
for prerequisites.
Run `make test-extensions` for the custom module, training desk and installed
Catalog packages in a clean application with both clients.

Use `make test-integration-db` for the PostgreSQL and MySQL fixture suites, or
`make check-all` to require them alongside the normal checks. For each engine,
set the `FLINT_TEST_{POSTGRES,MYSQL}_URL` starter DSN and the separate DSNs
listed by `make test-integration-db`, including `FLINT_TEST_INBOX_POSTGRES_URL`
and `FLINT_TEST_INBOX_MYSQL_URL` for notification delivery and reads.
Use `FLINT_TEST_IMPORT_POSTGRES_URL` and `FLINT_TEST_IMPORT_MYSQL_URL` for
[resource imports on a business database](docs/resource-import.md#use-a-business-database).
For each engine, set `FLINT_TEST_IMPORT_PANEL_{POSTGRES,MYSQL}_URL` and
`FLINT_TEST_BACKGROUND_IMPORT_{POSTGRES,MYSQL}_URL` to two additional,
separate databases for [queued imports](docs/background-operations.md#applying-on-another-database).
The target fails early if any required DSN is missing.
Two further fixtures are optional per engine. Set
`FLINT_TEST_IMPORT_SHARED_{POSTGRES,MYSQL}_URL` to exercise rollback when
the resource explicitly uses the panel writer. Set
`FLINT_TEST_IMPORT_MIXED_{POSTGRES,MYSQL}_URL` to queue a write from a SQLite
panel to that engine. Give each fixture its own empty database.
Use **dedicated disposable databases**. Tests run migrations,
write fixtures, and may clean up tables. Redis and the PostgreSQL replica
scenarios remain opt-in via their test environment variables.

To exercise the strict doctor against PostgreSQL and MySQL, optionally set
`FLINT_TEST_DOCTOR_POSTGRES_URL` and `FLINT_TEST_DOCTOR_MYSQL_URL` to separate,
empty disposable databases and run `go test -count=1 -run TestDoctorStrictIndependentLogin .`.
This test migrates each database and deliberately removes a required column.
Supply fresh databases for every run. Never share them with the other fixtures.
SQLite runs by default.

Run `make test-browser-sections` for the React and Vue section editors on
SQLite, `make test-browser-sections-sql` for PostgreSQL and MySQL, or
`make test-browser-sections-matrix` for all six `(SQLite, PostgreSQL, MySQL) × (React, Vue)`
combinations in one build. Give each client and engine its own empty test
database using `FLINT_TEST_SECTIONS_REACT_POSTGRES_URL`,
`FLINT_TEST_SECTIONS_VUE_POSTGRES_URL`, `FLINT_TEST_SECTIONS_REACT_MYSQL_URL`
and `FLINT_TEST_SECTIONS_VUE_MYSQL_URL`. `make check-all` validates all four
URLs and verifies each database is empty upfront, then runs all six client and
database combinations.

Run `make test-browser-action-forms` for TicketDesk and OrderDesk on SQLite in
the independent consumer, `make test-browser-action-forms-sql` for PostgreSQL
and MySQL, or `make test-browser-action-forms-matrix` for all six combinations
from a single consumer build. `make test-browser-action-forms-sql` and
`make check-all` require four more empty databases, one per client and engine.
Set `FLINT_TEST_ACTION_FORMS_REACT_POSTGRES_URL`,
`FLINT_TEST_ACTION_FORMS_VUE_POSTGRES_URL`,
`FLINT_TEST_ACTION_FORMS_REACT_MYSQL_URL` and
`FLINT_TEST_ACTION_FORMS_VUE_MYSQL_URL`. Both suites run through the shared
[SQL matrix runner](scripts/test-sql-matrix.sh) (`--engines`, `--clients`,
`--preflight-only`, `--dry-run`) and print a full six-cell summary table.
`make check` uses SQLite for these scenarios.

The default clean consumer exercises batch editing on SQLite. For all six
client and database combinations, run `make test-browser-batch-edit-matrix`
separately with four empty disposable databases. Set
`FLINT_TEST_BATCH_EDIT_REACT_POSTGRES_URL`, `FLINT_TEST_BATCH_EDIT_VUE_POSTGRES_URL`,
`FLINT_TEST_BATCH_EDIT_REACT_MYSQL_URL` and `FLINT_TEST_BATCH_EDIT_VUE_MYSQL_URL`.
The runner checks every selected database before it builds the consumer.

Run `make test-realtime` (local TLS/browser) and `make test-echo` (published
GoWebSocket, or pass `GOWEBSOCKET=/path/to/checkout`) when changing those integrations.
## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for local development and pull request
checks. The [resource example](examples/laravel-resource) is a good starting
point for changes to lists, forms, or fields.

## License

Flint's own code is licensed under the [MIT License](LICENSE).
Third-party code and assets retain their respective licenses.
