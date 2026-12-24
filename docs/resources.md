# Your first model resource

A model resource binds an existing Laravel Go model to standard list, detail,
create and edit screens without moving schema ownership or business rules into
Flint. When a screen already relies on custom HTTP handlers, prefer
[standalone grids](grids.md) and [forms](forms.md) instead.

The example below comes from [a running Go test](../example_model_test.go) for
a product catalog where staff can edit prices and move inactive items to the
trash, while attempts to delete an active product are rejected on the server.

## Start with the model

Start from a regular Laravel Go model backed by your own migration — here a
`products` table with an integer ID, name, integer price in cents, active flag,
revision counter and nullable `deleted_at` timestamp (import `time` in the model file):

<!-- source: example_model_test.go | type Product -->
```go
type Product struct {
    ID        int64
    Name      string
    Price     int64
    Active    bool
    Revision  int64
    DeletedAt *time.Time
}
```

The model stays in your application's ordinary `models` package with zero UI
methods or Flint imports. When registering the resource from another package,
qualify the type as `models.Product`.

## Declare fields

In your admin package, import `github.com/assurrussa/flint`,
`github.com/assurrussa/flint/crud`, `github.com/assurrussa/flint/resource` and
`github.com/assurrussa/flint/resource/fields`. The resource `Key` determines
its URL under `BasePath`, and only fields explicitly marked `fields.Editable()`
appear on write forms. Declare `Scope` and `Authorize` directly on the
unified `flint.Resource[T]` struct
(using `flint.AuthorizeRBAC`, `flint.Revision("revision")` or
`flint.SnapshotConcurrency()` for common defaults):

<!-- source: example_model_test.go | func products -->
```go
func products() flint.Registration {
    return flint.Model(flint.Resource[Product]{
        Key: "products", Title: "Products",
        Fields: []flint.Field{
            fields.Text("name", "Name", fields.Editable(), fields.Required(), fields.Searchable()),
            fields.Integer("price", "Price in cents", fields.Editable(), fields.Required(), fields.Sortable()),
            fields.Boolean("active", "Active", fields.Editable(), fields.Filterable()),
        },
        Concurrency: flint.Concurrency{RevisionColumn: "revision"},
        SoftDelete:  true,

        Scope: crud.AllRows[Product], Authorize: authorizeProduct,
    },
    )
}
```

- `Searchable` makes the product name available for text search.
- `Sortable` lets the user change the order by price.
- `Filterable` offers a filter for active and inactive products.
- `fields.EditableFields(...)` and `fields.Merge(...)` let you mark a group of
  form fields writable in one call while keeping read-only columns fail-closed;
  `fields.ColSpan(2)` / `fields.ColSpanFull()` span multiple form columns on
  desktop, and `fields.Summarize(resource.SummarySum)` adds server-computed table
  totals.
- `RevisionColumn` lets the server reject an edit based on stale data.
  Every writer, including jobs and external import tools, must advance it.
- `SoftDelete` enables [3-mode trash, restore and optional `ForceDelete`](datagrid-advanced.md#resource-trash)
  using the existing deletion timestamp (direct field or embedded struct).

The catalog uses a [revision column](resources.md). If you have no
revision column, review the [snapshot requirements](relations.md#edit-without-a-revision-column)
before choosing a concurrency strategy.

## Scope reads and authorize operations

### Four-layer Eloquent CRUD lifecycle

Flint aligns resource authorization, validation and writes with Laravel Go
models:

1. **Authorization:** Pair `flint.AuthorizeModel(flint.ModelPolicy[User, Product]{...})`
   with native `go.laravel.com/auth` policy functions (`ViewAny`, `List`,
   `View(*T)`, `Create`, `Update(*T)`, `Delete(*T)`, `Restore(*T)`,
   `ForceDelete(*T)`, `Export`, `Import`). Apps without `access.Module` can
   use `flint.AuthorizeOperations[T](ops, rules...)` with `PrincipalFrom`.
2. **Validation (full & patch):** Use `flint.ValidateForm` /
   `flint.ValidateRules` for full create/update checks, and
   `flint.ValidatePatchForm` / `flint.ValidatePatchRules` on
   `ValidateUpdateWith` so independent sections, batch edits and inline edits
   validate only touched paths while keeping untouched fields available for
   cross-field rules.
3. **Delete guards:** Return `flint.DeleteDenied("message")` from
   `ValidateDelete` or an Eloquent `Deleting(ctx)` hook to surface a clear
   HTTP 422 notice on delete, trash, restore or force-delete.
4. **Operation-scoped fields:** Mark fields with `fields.CreateOnly()` or
   `fields.UpdateOnly()` and embed value objects with `db:",embed"`.

Import `context` for the policy. Every admitted employee in this example
shares the same catalog. `crud.AllRows[Product]` keeps the existing query,
connection and filters. It never grants permission. Registration still
requires both `Scope` and `Authorize` (see the explicit scope example
[in the posts tutorial](posts-tutorial.md#give-editors-a-list-and-a-form)).

For [multiple organizations](organization-fields.md), restrict the builder
to the verified tenant. A missing membership must deny access.

<!-- source: example_model_test.go | func authorizeProduct -->
```go
func authorizeProduct(_ context.Context, operation resource.Operation, row *Product) error {
    switch operation {
    case resource.List, resource.Create, resource.Update, resource.Restore:
    case resource.Delete:
        if row == nil || row.Active {
            return resource.ErrForbidden
        }
    default:
        return resource.ErrForbidden
    }
    return nil
}
```

The operation policy is independent of admission. The example permits
listing, creating, updating and restoring. Delete requires an inactive
row. An unknown operation is denied. For per-employee grants, combine the
policy with [Access](access.md#bind-permissions-to-operations).

## Register once

Keep the application's existing `cfg`, staff policy and modules.
If you started with `flint.Shell()`, assign it to `modules` first.

```go
modules = append(modules, flint.CRUD(products()))
panel := flint.New(cfg, modules...)
```

If you already registered `flint.CRUD(...)`, add `products()` to that
call. Use only one CRUD module.

If your app already has `flint.StandardModules()`, contribute the
registration through a [module's Resources](modules-and-slots.md#extending-flint-and-laravel).
That preset includes CRUD. Keep [host bootstrap and service
startup](first-panel.md#mount-the-panel) unchanged.

## Verify the catalog

Open `/admin/products` as an employee. Create a desk priced at 15000
cents and a chair priced at 5000. Change the sort direction, filter on
active products and search by name. Try the following checks.

| Check | Expected result |
| --- | --- |
| A guest opens the list | Redirect to the configured login |
| A customer without staff access requests the URL | HTTP 403 |
| Delete an active desk | Denied, including on a direct write |
| Deactivate the chair and move it to trash | It leaves the active list |
| Restore the chair using the current revision | The original ID and data return |
| Submit an older revision | No newer values are overwritten |

Run `go test . -run TestModelWithHostAuth` from the repository root for
the SQLite host checks on React and Vue. The [resource feature map](resources.md)
links to separately tested features.

## Extend the screen

| Requirement | Next step |
| --- | --- |
| Select a category using the model's relationship | [Native belongs-to fields](relations.md#native-belongs-to-fields) |
| Manage many-to-many links | [Related records](relations.md) |
| Group fields or save one section | [Form layouts](resource-forms.md#layouts) |
| Add a command with its own policy | [Record actions](actions-and-data.md) |
| Connect to a business database | [Connection and transaction boundaries](resource-forms.md#use-a-separate-database-for-ordinary-forms) |
| Attach private files | [File fields and optional adapters](integrations.md) |
| Inspect changes and recover a record | [History](actions-and-data.md) |

The [larger product example](../examples/laravel-resource/admin/products.go)
adds category selection, search, photos, actions and bulk restore without
adding UI methods to the model.

### Extend the product catalogue

1. To select a category, add `flint.BelongsTo[models.Product]` to
   `Resource.Relations`. The [product example](../examples/laravel-resource/admin/products.go)
   uses the model's native relation and excludes categories in the trash.
2. Put `name`, `price` and `active` on a Product tab and `category` on a
   Catalogue tab using [Presentation.Tabs](resource-forms.md). Both forms
   can share the layout.
3. Add an Activate [row action](#validate-a-resource-and-add-a-row-action)
   to `Resource.Actions`. Authorize it for inactive products and have
   the handler return `map[string]any{"active": true}`. Flint checks the
   revision and both the update and action policies when the user clicks.
4. To create products from the seller editor or link existing stores, add
   a [relation manager](relations.md) to the saved parent resource.
5. To group products with a custom page, use a [Go module](modules-and-slots.md#extending-flint-and-laravel)
   with `Resources: []flint.Registration{products}` and the same route pattern as
   the [About module](../examples/minimal/main.go). Keep one `flint.CRUD()`
   without registrations in the panel. `StandardModules()` already includes it.

For a read-only product preview from Go, see [Read a registered resource](go-api.md#read-a-registered-resource).


## DataGrid resource map

A model-backed resource declares its fields and server-side policy once. Use
the same DataGrid for a resource index or a standalone page with its own source.

| Area | Flint interface | Implementation status |
| --- | --- | --- |
| Resource registration | `flint.Model` with a typed `flint.Resource[T]`, installed through `flint.CRUD`. | The resource gets an index, a row view and CRUD forms without separate client pages. Define scope and policy explicitly. |
| [Reactive forms](reactive-and-precognition.md) | `Resource.Reactive`, `Resource.Repeaters`, `resource.All` and `resource.Any`. | The [orders scenario](../examples/starter/web/tests/orders.spec.js) covers seller-dependent choices, order totals, editable rows and a nested order editor in React and Vue. |
| Field declarations | `fields.Text`, `fields.Textarea`, `fields.Boolean`, `fields.Integer`. | These helpers emit the existing field contract. Fields are read-only unless declared `Editable()`; editing a field does not grant permission to write. |
| [Create form suggestions](fields-and-files.md#create-form-suggestions) | `fields.Initial(value)` for scalar and static choice fields, `fields.InitialFromFilter(key)` on a native belongs-to field. | React and Vue display editable suggestions. A direct request may still omit the field under the original write rules. |
| Validation | `fields.Required()`, `Resource.ValidateCreate` and `ValidateUpdate`. | Run Laravel Go rules on the candidate model before a write. |
| Presentation and sorting | `fields.HideOnIndex()`, `HideOnDetail()`, `Filterable()` and `Sortable()`. | The table and detail can show different subsets of the readable fields. |
| Filters | `Resource.Filters`, with typed `crud.Scope` and `crud.Toggle` callbacks for custom conditions, or `fields.ToggleFilter` for an existing boolean field. | Filter predicates are applied on the server without widening the resource's scope. |
| Search | `SearchColumns` on the standalone Laravel model adapter, `fields.Searchable()` or `crud.Search` on a resource. | Resource search uses declared fields or a host scope. See [list search and relation filters](datagrid-advanced.md#list-search-and-relation-filters). |
| Row actions | [`flint.Action` and `flint.FormAction`](actions-and-data.md) cover row, detail and selection commands in `Resource.Actions`. A standalone grid uses `datagrid.Action[T].Visible`. | The resource checks update permission and the action policy again on the locked record. Standalone handlers enforce their own policies. |
| Relationships | [Laravel Go model relationships](https://laravel.com/go/docs/model-relationships) and explicit model loading. | A scoped native belongs-to selector supports batched labels and opt-in server-side search with `fields.SearchChoicesBy`. See [native belongs-to fields](relations.md#native-belongs-to-fields). |
| Authorization | `Resource.Scope` and `Authorize`. | The server scopes records and enforces operation-specific policies. UI visibility never grants write access. |
| [List and form navigation](datagrid-advanced.md#returning-from-a-resource-form) | `datagrid.Pagination`, list query, scoped create and edit links. | Save, delete and cancel return to a fresh selection, including page size and page or cursor. Appended batches and scroll position are not restored. |
| [Resource presentation](fields-and-files.md#resource-presentation) | `resource.Presentation` and `resource.FormTab` on a model resource. | The [starter browser tests](../examples/starter/web/tests/administrator-directory.spec.js) exercise dialogs, drawers, full pages, tab validation and draft files in React and Vue. Each tab uses existing fields and policies. |
| Resource lifecycle | Native model loading and transactional `AfterWrite`. | The host owns domain effects and retention. |

The [starter's Category declaration](../examples/starter/bootstrap/app.go)
uses these field helpers without changing its model, filters, authorization or
transaction hook. See [DataGrid acceptance](datagrid-advanced.md#resource-acceptance)
for the expected behavior in React and Vue.

The built-in administrator directory selects the DataGrid page only when
the loaded SDK advertises it. Clients that declare only the base directory page keep the
original read-only directory and its complete list of live accounts until they are rebuilt. The current
page searches and paginates on the server; permissions and assigned scopes
are unchanged. Search treats SQL wildcard characters as ordinary text. Case folding follows
the database; bare SQLite does not fold non-ASCII names.

### Validate a resource and add a row action

A resource can use the application's [Laravel Go validation rules](https://laravel.com/go/docs/validation#validating-data-without-a-request)
without replacing the model writer. In an existing article resource, use a rule
for the title at creation and an additional rule when publishing.

```go
options.ValidateCreate = func(ctx context.Context, article Article) (validation.Errors, error) {
    return validation.Validate(ctx, &article, rule.Field(&article.Title, rule.Required, rule.Max(150)))
}
options.ValidateUpdate = func(ctx context.Context, article Article) (validation.Errors, error) {
    return validation.Validate(ctx, &article,
        rule.Field(&article.Title, rule.Required, rule.Max(150)),
        rule.Field(&article.Summary, rule.When(article.Published, rule.Required)),
    )
}

options.Actions = []flint.RecordAction[Article]{
    flint.Action[Article]("publish", "Publish").
        Authorize(func(ctx context.Context, article Article) error {
            if article.Published {
                return resource.ErrForbidden
            }
            return policies.Publish(ctx, article)
        }).
        Writes("published").
        Handle(func(context.Context, Article) (map[string]any, error) {
            return map[string]any{"published": true}, nil
        }),
}
```

Import `go.laravel.com/validation`, `go.laravel.com/validation/rule` and
`github.com/assurrussa/flint/resource`. A validation error can identify an
editable field by its public key, mapped column, or the JSON name of a direct
model field (its Go name by default). Each hook runs in the write transaction. The
update hook sees the full candidate including existing values for omitted fields.
Flint returns the first message for each editable field and a form error for
unknown keys. A failure to run validation aborts the transaction.

The publish example requires an editable boolean `published`, a revision column
and the standard model writer. The action supplies values by public field key.
The client sends only the displayed revision. Use the same update policy that
guards the underlying fields in an ordinary edit. The action policy restricts
the shortcut itself. Place domain rules that apply to every write in the
model or validation hook. Keep callbacks free of side effects and use
`AfterWrite` for transactional work.

From a trusted host handler with a verified principal, use
`flint.From(ctx).Records().RunAction(ctx, "articles", id, "publish", resource.ActionCommand{Revision: revision})`.
This follows the same scope, update policy, action policy and version check
as the browser. Use `errors.As` with `*resource.ValidationError` to inspect
the same field messages as the HTTP 422 response.

Use `fields.HideOnIndex()` on a long description to show it only in the detail,
or `fields.HideOnDetail()` on a short table-only label. The index and detail
share their response data. These options control presentation. Set `Read` to
false to exclude a field from the read projection. Rebuild custom clients
with the current SDK to display these controls.

### Laravel Go model lifecycle

The default Laravel-backed CRUD persists through the framework's
`model.Create`, `model.Update`, and `model.Delete`. A host can implement the
model hooks and register native `Created[T]`, `Updated[T]`, and `Deleted[T]`
listeners. Unchanged, rejected, or rolled-back writes do not reach ordinary
post-commit listeners. A host-supplied write callback owns its lifecycle;
bulk SQL on a builder is not equivalent to a model write.

Use `laravel.Listen` for work after commit and `laravel.ListenQueued` for
native queue handoff. Neither makes the domain commit and successful handoff
one atomic operation: a crash or queue outage after commit can lose delivery.
When the delivery is mandatory, persist an outbox intent in the same writer
transaction (for example via the resource's transactional `AfterWrite`),
and use a retrying worker and an idempotent consumer. Queue/outbox payloads
should contain only the identifiers and fields actually needed.


## Register versioned models in a module

### Choose fields from a model

Suppose the application already has an [Invoice model](../testdata/resource-modules/models/invoice.go).
From the application root, use its Go import path and the physical name
of its revision column. Previewing a model leaves the output directory untouched.

```sh
go run . flint:make:resource Invoice --model example.com/shop/models.Invoice --revision-column row_version --suggest
```

The command reads Go declarations for the current build. It uses Laravel
column names and `db` tags. Here the Go field `Title` maps to `subject`.
Pick the columns the panel should read, in display order.

```sh
go run . flint:make:resource Invoice --model example.com/shop/models.Invoice --revision-column row_version --fields=subject,amount,paid
```

For this complete declaration, the generator also writes
`internal/panel/resources/invoice_test.go`. Run `go test ./internal/panel/resources`.
The test admits a staff user to the panel and verifies that listing and
creating invoices still return 403. Keep the unassigned user in the test
and add a positive case when you supply the policy. The generator checks both
paths before writing files. Review both before using `--force`.

Open `internal/panel/resources/invoice.go`. The generated fields look like this.

```go
columns := []flint.Field{
    fields.Text("subject", "Subject", fields.Sortable()),
    fields.Decimal("amount", "Amount", fields.Sortable()),
    fields.Boolean("paid", "Paid", fields.Filterable()),
}
```

1. Restrict the supplied query in `Scope`, for example to the current organization.
2. Replace the default denial in `Authorize` with your application's policy.
   Check the operation and the record. The list operation has no record.
3. Add `fields.Editable()` only to columns users may change. Decide which
   operations accept writes and validate them on the server.
4. Register `flint.CRUD(resources.InvoiceResource())` once. If you omitted
   `--revision-column`, pass the concurrency policy to `InvoiceResource`.
   Factories that need arguments leave the test setup to the caller.

The generator recognizes direct exported strings, booleans, signed integers,
`float64`, `time.Time`, Laravel `date.Date` and `numeric.Decimal`, including
pointers to those types. It skips the model ID, the specified revision,
ignored columns and relationships. Unknown, repeated or unsupported names
stop generation before an existing file can be replaced. For embedded
columns, custom types or relationships, declare the fields directly in Go.
The generator never reads rows or infers permissions from the model.

### Keep resource keys independent

The preview prints a Go comment before each declaration. Use `--suggest`
with `--fields=subject,amount,paid` to narrow the list without creating
files. Given the model above, the selected fields have these bindings.

| Go field | Go type | Model column | Flint constructor |
| --- | --- | --- | --- |
| `Invoice.Title` | `string` | `subject` | `fields.Text` |
| `Invoice.Amount` | `numeric.Decimal` | `amount` | `fields.Decimal` |
| `Invoice.Paid` | `bool` | `paid` | `fields.Boolean` |

Keep the public key `title` in forms and filters even when the database uses
`subject`.

```go
fields.Text("title", "Title", fields.Column("subject"))
```

Renaming `Title` to `Heading` with the same `db` tag leaves this binding
valid. If you change the tag as well, registration reports the resource,
the public key and the unmapped column. Update the binding before running
any command that boots the panel.

### Generate names for the editor

This optional command writes only `internal/panel/resources/invoice_columns_gen.go`.
Use the same model, resource name, revision column, directory, package and
field selection when checking it in CI.

```sh
go run . flint:make:resource Invoice --model example.com/shop/models.Invoice --revision-column row_version --generate-columns
go run . flint:make:resource Invoice --model example.com/shop/models.Invoice --revision-column row_version --check-columns
```

The generated Go variable lists supported direct columns. Treat it as
read-only. Use `fields.Text(InvoiceColumns.Title, "Subject")` or
`fields.Column(InvoiceColumns.Title)` in the resource package. Repeating
generation leaves an identical file alone. It refuses to replace edited
or unrelated files. The check fails on missing or stale output and never
writes. A Go field rename changes the selector to `InvoiceColumns.Heading`.
If the application no longer compiles, run the generator from a small
Artisan entry point that registers Flint without importing that resource.
You can keep using strings throughout, without any generated names.

### Inspect registered fields

After registration, print the bindings for one resource. After migrating,
add the strict command to CI alongside the
[normal deployment checks](cli.md#inspect-a-deployment).

```sh
go run . flint:doctor --fields=invoices
go run . flint:doctor --fields=invoices --strict --json
```

JSON includes `ok`, `resource`, `model`, `connection` and `fields`. The
focused command leaves module checks to a separate `flint:doctor --strict`
run. Without `--strict` it uses only registered metadata. Strict mode
checks column names on the resource writer or the connection selected
by its Laravel scope. The scope must be safe to build in the current
context without reading rows. Connection names in the output describe
how the writer was chosen. Credentials and driver errors are omitted.

| Status | Meaning |
| --- | --- |
| `unchecked` | No schema inspection was requested. |
| `found` | The writer reports the column, including a read-only view projection. |
| `missing` | The selected schema lacks the table or the column. Apply the appropriate migration. |
| `unverifiable` | Flint could not resolve the source or inspect its metadata. Check the application context, connection and metadata permissions. |
| `virtual` | This value has no direct physical field to verify. |

Missing and unverifiable bindings fail strict mode. An unknown resource
also exits with code 1. Embedded fields include their full Go path.
A related text projection checks the target column. For `belongs_to`,
`has_one` and `has_many`, the map also checks both join columns, including
overrides in the model tag. A missing key appears separately even when
the projected text column exists. A computed control without
`Persist()` is virtual. A persisted calculation checks its actual column.
These checks do not validate column types, pivot constraints, callback
logic or write permissions.

### Show a field map to developers

Register the optional module with an explicit disclosure policy. This
example uses the panel's Access module and selects only invoices.

```go
diagnostics := monitor.ModelFields(func(r *web.Request, key string) bool {
    return key == "invoices" && flint.Can(r, monitor.ModelFieldsView)
})
```

Pass `diagnostics` to `flint.New` with the other modules. Grant
`model-fields.view` to the intended developers. Open **Model fields** or
visit `/admin/developer/fields/invoices` under the configured panel base.
Use a current client that declares `Flint/ModelFields`. The page applies
the policy to each resource on every visit and uses the same strict report
as the CLI. It displays metadata only. The report goes into the current
Inertia flash and stays out of common props, client history and MCP
descriptions. With independent authentication, going back or forward reloads
the document and checks access again. If the host restores the page without
a report, choose **Reload** to request a new one.

With the full Starter, enable `FLINT_MODEL_FIELDS=true` with Access and open
`/admin/developer/fields/demo-products`. Set it back to `false` and restart
to remove the routes. Run `make test-browser-model-fields` for both clients.

![Product field map in React](model-fields-react.png)

![Product field map in Vue](model-fields-vue.png)

### Supply fields at registration

When an existing Laravel model already has a dedicated `int64` revision column,
the generator can put its physical name in the resource declaration. Run these
commands from the host application with Flint registered.

```sh
go run . flint:make:resource Product --model example.com/shop/models.Product --revision-column revision
go run . flint:make:module Inventory --kind=resources
```

The default output directories are `internal/panel/resources` and
`internal/panel/modules`. Import those packages in the host. Pass the
application's Laravel model scope and typed policy explicitly. For example,
`policies.Product` can be a `flint.ModelPolicy[models.User, models.Product]`
when the current guard supplies a `models.User`.

```go
items := resources.ProductResource(flint.Resource[models.Product]{
    Scope: crud.ModelScope((models.Product{}).Active),
    Authorize: flint.AuthorizeModel(policies.Product),
}, fields.Text("title", "Title", fields.Editable(), fields.Required()))

mods := append(flint.StandardModules(), modules.InventoryModule(items))
panel := flint.New(cfg, mods...)
```

Use `crud.ModelScope` for a [native model scope](fields-and-files.md) like
`Active`. For tenant or user restrictions, pass the context-aware
`Scope` function directly. The application still owns panel admission,
model definitions, migrations and initial revision values. Registration
rejects a missing scope or authorization function. An omitted method of
`ModelPolicy` denies the corresponding operation.

- `--revision-column` requires `--model` and an unqualified column name.
  At startup Flint checks the model mapping and requires an independent
  `int64` column. The primary key cannot double as the revision.
- `--kind=resources` uses an independent copy of the registration slice
  and the stable ID `app.inventory` (override with `--id`). It contributes
  no page or grants. Each resource retains its own policy, so omit `--auth`.
  `flint.StandardModules()` already installs CRUD. A custom set of modules
  needs exactly one `flint.CRUD()` provider. Duplicate IDs and duplicate
  resource keys fail on startup.
- Without `--fields` or `--revision-column`, an existing-model factory still takes
  `(fields, concurrency, options)`. Without `--kind=resources`, the module
  generator retains its page with RBAC or `--auth=host`. Keep an existing
  declaration or use the full `flint.Model` for custom relationships,
  `Snapshot`, `SoftDelete` and other application-specific rules.

### Compare two applications

The [shop](../testdata/resource-modules/after/shop.go) and
[warehouse](../testdata/resource-modules/after/warehouse.go) use different
[models](../testdata/resource-modules/models/models.go) and revision columns.
Both put the generated files in the same Go package as the registration.
The [test](../internal/commands/make_resource_module_test.go) runs Artisan,
formats each file with `gofmt`, and counts physical lines including imports
and blank lines. The manual count covers the complete registration file.
The unchanged models, policies and test setup are outside both counts.

| Host | Column | Manual before | Manual after | Generated before | Generated after |
| --- | --- | ---: | ---: | ---: | ---: |
| Shop | `revision` | 16 | 14 | 21 | 35 |
| Warehouse | `version` | 19 | 15 | 21 | 35 |

Each new resource factory takes 20 lines. The 15-line module is generated
once per application and can accept multiple resources. The two hosts
need less handwritten configuration and more generated code. Both keep
the same public Flint API.

#### Shop

```diff
-items := ProductResource(
-    []flint.Field{fields.Text("title", "Title", fields.Editable(), fields.Required())},
-    flint.Concurrency{RevisionColumn: "revision"},
-    options,
+items := ProductResource(options,
+    fields.Text("title", "Title", fields.Editable(), fields.Required()),
 )
-return flint.Module{ID: "app.inventory", Resources: []flint.Registration{items}}
+return InventoryModule(items)
```

#### Warehouse

```diff
-items := StockResource(
-    []flint.Field{
-        fields.Text("caption", "Caption", fields.Editable(), fields.Required()),
-        fields.Integer("warehouse", "Warehouse"),
-    },
-    flint.Concurrency{RevisionColumn: "version"},
-    options,
+items := StockResource(options,
+    fields.Text("caption", "Caption", fields.Editable(), fields.Required()),
+    fields.Integer("warehouse", "Warehouse"),
 )
-return flint.Module{ID: "app.inventory", Resources: []flint.Registration{items}}
+return InventoryModule(items)
```

Run the comparison from the Flint repository.

```sh
go test -count=1 -v ./internal/commands -run 'TestMakeResource|TestMakeModule|TestResourceModules'
```

Both generations run the same [HTTP contract](../testdata/resource-modules/common/contract_test.go)
on SQLite with React and Vue selected in turn. A reader sees the scoped
list and receives 403 on update. Out-of-scope rows return 404. The editor's
first PATCH succeeds and the second with the stale revision returns 409.
Removing the module closes its routes. Restoring it exposes the saved
value with the incremented revision.
