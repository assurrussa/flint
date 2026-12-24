# Go API guide

Import `github.com/assurrussa/flint` in the host. The root package
builds the panel and connects modules to Laravel Go. Use the
[package index](../reference/packages.md) for exact signatures, fields,
methods and source locations.

Press `/` on the documentation site and type the name you would write in
Go. Search for `fields.Text` to open the field builder or `form.Form` to
open the standalone form type. For a field or method, try
`flint.Config.BasePath` or `Panel.Run`. The result shows its signature
and links to the type that declares it.

## Everyday starter set

Start with these core entry points when wiring a panel, registering
models and writing custom Go handlers:

| Task | API | Guide |
| --- | --- | --- |
| Register the Laravel package | [New](../reference/go/flint.md#new), [Panel](../reference/go/flint.md#panel) | [Host application](host-application.md) |
| Choose mount, identity, storage and client | [Config](../reference/go/flint.md#config) | [Configuration](configuration.md) |
| Add dashboard, sidebar, breadcrumbs and search | [Shell](../reference/go/flint.md#shell) | [Your first panel](first-panel.md) |
| Group related functionality | [Module](../reference/go/flint.md#module) | [Modules](modules-and-slots.md) |
| Bind a typed CRUD model | [Model](../reference/go/flint.md#model), [Resource](../reference/go/flint.md#resource), [CRUD](../reference/go/flint.md#crud) | [Resources](resources.md) |
| Read or update records from Go | `panel.Records()` (`List`, `Read`, `ReadForUpdate`, `Update`) | [Read](#read-a-registered-resource) / [Update](#update-a-registered-resource) |

### Build a panel

```go
cfg := flint.Config{
    ClientFS:  flintreact.FS(),
    LoginURL:  "/staff/sign-in",
    Authorize: authorizeStaff,
}
panel := flint.New(cfg, flint.Shell(support())...)
```

The [first panel example](first-panel.md) defines `support`. The host's
staff policy receives the context and a verified principal.

### Bind a model

[Model](../reference/go/flint.md#model) binds a unified
[Resource](../reference/go/flint.md#resource). Pass the registration to
[CRUD](../reference/go/flint.md#crud) once. See [the product tutorial](resources.md).

Most resources need only `github.com/assurrussa/flint` and
`github.com/assurrussa/flint/resource/fields`: the root `flint` package focuses
on panel composition (`New`, `Panel`, `Shell`, `CRUD`, `Model`, `Resource`),
routing, standalone `Grid` / `Form`, Eloquent lifecycle helpers
(`ModelPolicy`, `AuthorizeModel`, `AuthorizeOperations`, `AuthorizeRBAC`,
`ValidateForm`, `ValidateRules`, `ValidatePatchForm`, `ValidatePatchRules`,
`DeleteDenied`), and core aliases (`AllRows`, `ModeFullPage`, `ErrForbidden`,
`ErrNotFound`). Domain modules live in dedicated subpackages:

| Subpackage | Entry points |
| --- | --- |
| `github.com/assurrussa/flint/access` | `access.Module`, `access.Config`, `access.Preview`, `access.Policies`, `access.ScopeRef` |
| `github.com/assurrussa/flint/adminauth` | `adminauth.Module`, `adminauth.Config`, `adminauth.SecurityConfig`, `adminauth.SSO`, `adminauth.MFARequired` |
| `github.com/assurrussa/flint/profile` | `profile.Module`, `profile.StaffModule`, `profile.FieldsFromForm`, `profile.SectionFromForm` |
| `github.com/assurrussa/flint/operations` | `operations.Module`, `operations.Config`, `operations.Export`, `operations.Import`, `operations.ExportFile` |
| `github.com/assurrussa/flint/history` | `history.AuditModule`, `history.For`, `history.AuditSource` |
| `github.com/assurrussa/flint/inbox` | `inbox.Module`, `inbox.Preferences`, `inbox.Message`, `inbox.Kind` |
| `github.com/assurrussa/flint/monitor` | `monitor.Queues`, `monitor.Workflows`, `monitor.ModelFields` |
| `github.com/assurrussa/flint/dashboard` | `dashboard.Metric`, `dashboard.Chart`, `dashboard.CountModel`, `dashboard.SumModel`, `dashboard.AvgModel`, `dashboard.TrendCount`, `dashboard.TrendSum` |
| `github.com/assurrussa/flint/authmail` | `authmail.FromConfig`, `authmail.Laravel`, `authmail.NewOTP` |
In `resource/fields`, `fields.EditableFields(...)` and `fields.Merge(...)` group
writable form fields without repeating `fields.Editable()`, `fields.ColSpan(n)` /
`fields.ColSpanFull()` control desktop form grid widths, and `fields.Summarize(...)`
adds server-computed table footer totals.

- [resource/fields](../reference/go/resource-fields.md) builds field definitions and options.
- [resource](../reference/go/resource.md) defines operations, presentation and record contracts.
- [crud](../reference/go/crud.md) supplies typed filters for model sources.
- [datagrid](../reference/go/datagrid.md) and its [Laravel adapter](../reference/go/datagrid-laravel.md) support standalone lists.
- [dashboard](../reference/go/dashboard.md) builds widgets and actions.

### Connect your own handlers

| Intent | API | Return value or effect |
| --- | --- | --- |
| Build a route | [Get](../reference/go/flint.md#get), [Route](../reference/go/flint.md#route) | Panel-relative route with optional name, menu and checks |
| Apply a group path | [Prefix](../reference/go/flint.md#prefix), [Routes](../reference/go/flint.md#routes) | Copies of routes under one prefix |
| Resolve a local URL | [PanelURL](../reference/go/flint.md#panelurl) | Request-bound URL within the active mount |
| Get the current identity | [PrincipalFrom](../reference/go/flint.md#principalfrom) | Verified principal and presence flag |
| Return a text screen | [Info](../reference/go/flint.md#info) | Built-in Inertia page with a return link |
| Return projected rows | [RenderGrid](../reference/go/flint.md#rendergrid), [Grid](../reference/go/flint.md#grid) | Authorized values and actions |
| Display a command | [RenderForm](../reference/go/flint.md#renderform), [form](../reference/go/form.md) | A controlled form that submits to a Laravel handler |

The host performs [validation and writes](authorization.md). Use `panel.URL`
from a site route and `flint.PanelMutationURL` for an authorized action
in a custom panel handler. Check for an empty action URL before rendering it.

## Advanced services & integrations

Add these modules, sub-facades and optional adapters when your application
needs panel-managed accounts, RBAC, background operations, audit history,
distributed locks or external integrations:

| Task | API | Guide |
| --- | --- | --- |
| Add separate accounts | [IndependentAuth](../reference/go/adminauth.md#module) | [Authentication](admin-auth.md) |
| Manage roles | [Access](../reference/go/access.md#module) | [Grants and scopes](access.md) |
| Inspect a narrower role | [RolePreview](../reference/go/access.md#preview) | [Read-only conditions](access.md#optional-role-preview) |
| Coordinate leases across replicas | `locks.Package` (`integrations/locks`) | [Coordinate work across replicas](#coordinate-work-across-replicas) |
| Connect analytics, uploads, MCP or OIDC | Optional `integrations/*` modules | [Integrations](integrations.md) |

### Sub-facades on `*flint.Panel`

Call panel services from Go handlers, commands or queue workers through seven
typed sub-facades (`panel.Records()` for everyday resource access, and six
specialized service facades):

| Sub-facade | Primary operations |
| --- | --- |
| `panel.Records()` | `List`, `Read`, `Count`, `Create`, `ReadForUpdate`, `Update`, `RunAction`, `RunBulkAction`, `PreviewImport`, `ApplyImport` |
| `panel.Access()` | `Check`, `Evaluate`, `Read`, `Change`, `CreateRole`, `AssignRole`, `Start`, `Stop`, `WaitReady`, `Status`, `WatchChanges` |
| `panel.Auth()` | `MailReady`, `ReadySSO`, `RunMail`, `RunMailCleanup`, `SSOCallbackPath`, `SessionMiddleware`, `RealtimeIdentity`, `ReadRealtimeSession` |
| `panel.Operations()` | `QueueExport`, `OpenExport`, `List`, `Read`, `MarkRead`, `Dismiss` |
| `panel.Appearance()` | `Read`, `Save` |
| `panel.History()` | `Read`, `Compare`, `PreviewRestore`, `Restore`, `AuditEvents` |
| `panel.Inbox()` | `Notify`, `Queue`, `Contact`, `ResolvePreference`, `SetPreference` |

## Work outside a page request

Within the registered Laravel app, `flint.From(ctx)` returns the panel.
Use an application context carrying the verified principal for a direct
operation. See [reading a record](#read-a-registered-resource)
and [delivering an inbox event](background-operations.md#deliver-an-event).
Bind the actor from a trusted server source. Constructing a principal does
not verify the identity or grant access.

Use the [integration guide](integrations.md) to decide when a separate Go
module or worker is needed. For the browser APIs see [the SDK](sdk.md).

## Call panel operations from Go

Keep the `*flint.Panel` you register in `laravel.Options.Packages`. Set `Config.Authorize` to check admission for both the browser and Go callers. Opt-in RBAC (`access.Module(...)`) can also supply admission. Keep rules that apply across transports in the shared admission and operation policies. HTTP middleware and custom route callbacks apply to browser requests.

For shared appearance edits, install `flint.ProjectAppearance(policies.ChangeAppearance)`. Each policy takes a `context.Context` and a `flint.Principal`. Users admitted to the panel can read its project appearance. The appearance policy also checks edit access. Return `resource.ErrForbidden` to deny the operation.

Register a separate `*flint.Panel` for each Laravel application. Bind the caller's context to that application using `app.Context(ctx)`. Authenticate the producer of each command in the host adapter and pass the resulting identity with `flint.WithPrincipal`.

```go
func changePalette(ctx context.Context, app *laravel.App, panel *flint.Panel,
    principal flint.Principal, palette string,
) (appearance.Outcome, error) {
    ctx = flint.WithPrincipal(app.Context(ctx), principal)
    project, err := panel.Appearance().Read(ctx)
    if err != nil {
        return appearance.Outcome{}, err
    }
    project.Palette = palette
    return panel.Appearance().Save(ctx, project)
}
```

The public `github.com/assurrussa/flint/appearance` package defines the project, outcome and errors. Use `errors.As` to handle an `*appearance.ConflictError` and inspect `Current` before submitting another edit. A successful save returns the resulting settings and `Changed`. Missing identity returns `flint.ErrUnauthenticated`. Use the registered panel instance and enable the project appearance module before calling these methods.

### Read a registered resource

Use `panel.Records().List` for a page and `panel.Records().Read` for a single active record by
its exact ID. Both use the resource's list policy and scope. A reader can
open the detail even when the edit form is forbidden.

```go
func productDetail(ctx context.Context, app *laravel.App, panel *flint.Panel,
    principal flint.Principal, id string,
) (resource.RecordDetail, error) {
    ctx = flint.WithPrincipal(app.Context(ctx), principal)
    return panel.Records().Read(ctx, "products", id)
}
```

`RecordDetail` contains `ID` and `Values` keyed by public field name. Values
use the panel's display format, including related labels and RichText summaries.
`HideOnIndex` alone keeps a field visible in the detail. Unreadable fields,
`HideOnDetail` fields and uploads are omitted. The result carries no edit
revision, actions or form choices. See [operation boundaries](architecture.md#application-operations)
for error handling and guidance on external clients.

### Update a registered resource

Use `panel.Records().ReadForUpdate(ctx, key, id)` to retrieve a record and its revision before editing. The resource's `Scope` and `Authorize` callbacks run for both Go and browser calls. Host callbacks that support Go callers can obtain the identity with `flint.PrincipalFrom(ctx)` and resolve its team or other scope from application data.

```go
func disableCategory(ctx context.Context, panel *flint.Panel, id string) (resource.UpdateOutcome, error) {
    record, err := panel.Records().ReadForUpdate(ctx, "categories", id)
    if err != nil {
        return resource.UpdateOutcome{}, err
    }
    return panel.Records().Update(ctx, "categories", id, resource.UpdateCommand{
        Revision: record.Revision,
        Values:   map[string]any{"enabled": false},
    })
}
```

Pass strings for text fields, Booleans for Boolean fields, and signed Go integers for integer fields. An omitted key leaves the field unchanged. A `nil` value clears a nullable, nonrequired field. Zero values such as `false`, `0`, and `""` are explicit edits. Flint validates these values against the resource definition and returns the resulting record and `Changed`. Integer fields in the returned record use decimal strings, so send native Go integers when making a new patch.

For a model field with a custom JSON or text decoder, pass a value of the field's named Go scalar type. Its decoder handles the HTTP representation. Use `flint.Resource[T].ValidateCreate` and `ValidateUpdate` for [Laravel rules and row actions](resources.md#validate-a-resource-and-add-a-row-action) shared by HTTP and direct operations.

For [linked records](relations.md), pass the selection as a
`[]string` of IDs. A snapshot-based edit needs the original `Snapshot`
from the edit form in place of a numeric `Revision`.

Handle `resource.ErrNotFound` for an absent or out-of-scope record, `resource.ErrForbidden` for a denied operation, and `*resource.ConflictError` for a stale revision.

For a named operation, [execute a record action from Go](actions-and-data.md#call-an-action-from-go)
with `panel.Records().RunAction` or `panel.Records().RunBulkAction`. Both check the same
permissions, state and revisions as the browser.

## Coordinate work across replicas

Install the optional `github.com/assurrussa/flint/integrations/locks` package in your Laravel Go application options. It works in handlers, jobs and commands that receive the application's context.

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
