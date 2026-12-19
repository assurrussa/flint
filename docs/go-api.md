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

## Build a panel

```go
cfg := flint.Config{LoginURL: "/staff/sign-in", Authorize: authorizeStaff}
panel := flint.New(cfg, flint.Shell(support())...)
```

The [first panel example](first-panel.md) defines `support`. The host's
staff policy receives the context and a verified principal.

| Task | API | Guide |
| --- | --- | --- |
| Register the Laravel package | [New](../reference/go/flint.md#new), [Panel](../reference/go/flint.md#panel) | [Host application](host-application.md) |
| Choose mount, identity, storage and client | [Config](../reference/go/flint.md#config) | [Configuration](configuration.md) |
| Add dashboard, sidebar, breadcrumbs and search | [Shell](../reference/go/flint.md#shell) | [Your first panel](first-panel.md) |
| Group related functionality | [Module](../reference/go/flint.md#module) | [Modules](modules.md) |
| Add separate accounts | [IndependentAuth](../reference/go/flint.md#independentauth) | [Authentication](admin-auth.md) |
| Manage roles | [Access](../reference/go/flint.md#access) | [Grants and scopes](access.md) |
| Inspect a narrower role | [RolePreview](../reference/go/flint.md#rolepreview) | [Read-only conditions](access.md#optional-role-preview) |

## Connect your own handlers

| Intent | API | Return value or effect |
| --- | --- | --- |
| Build a route | [Get](../reference/go/flint.md#get), [Route](../reference/go/flint.md#route) | Panel-relative route with optional name, menu and checks |
| Apply a group path | [Prefix](../reference/go/flint.md#prefix), [Routes](../reference/go/flint.md#routes) | Copies of routes under one prefix |
| Resolve a local URL | [PanelURL](../reference/go/flint.md#panelurl) | Request-bound URL within the active mount |
| Get the current identity | [PrincipalFrom](../reference/go/flint.md#principalfrom) | Verified principal and presence flag |
| Return a text screen | [Info](../reference/go/flint.md#info) | Built-in Inertia page with a return link |
| Return projected rows | [RenderGrid](../reference/go/flint.md#rendergrid), [Grid](../reference/go/flint.md#grid) | Authorized values and actions |
| Display a command | [RenderForm](../reference/go/flint.md#renderform), [form](../reference/go/form.md) | A controlled form that submits to a Laravel handler |

The host performs [validation and writes](requests.md). Use `panel.URL`
from a site route and `flint.PanelMutationURL` for an authorized action
in a custom panel handler. Check for an empty action URL before rendering it.

## Bind a model

[Model](../reference/go/flint.md#model) pairs a
[Resource](../reference/go/flint.md#resource) with
[ModelOptions](../reference/go/flint.md#modeloptions). Pass the registration
to [CRUD](../reference/go/flint.md#crud) once. See [the product tutorial](resources.md).

- [resource/fields](../reference/go/resource-fields.md) builds field definitions and options.
- [resource](../reference/go/resource.md) defines operations, presentation and record contracts.
- [crud](../reference/go/crud.md) supplies typed filters for model sources.
- [datagrid](../reference/go/datagrid.md) and its [Laravel adapter](../reference/go/datagrid-laravel.md) support standalone lists.
- [dashboard](../reference/go/dashboard.md) builds widgets and actions.

## Work outside a page request

Within the registered Laravel app, `flint.From(ctx)` returns the panel.
Use an application context carrying the verified principal for a direct
operation. See [reading a record](../README.md#read-a-registered-resource)
and [delivering an inbox event](notification-center.md#deliver-an-event).
Bind the actor from a trusted server source. Constructing a principal does
not verify the identity or grant access.

Use the [integration guide](integrations.md) to decide when a separate Go
module or worker is needed. For the browser APIs see [the SDK](sdk.md).
