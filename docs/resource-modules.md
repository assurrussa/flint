# Register versioned models in a module

## Choose fields from a model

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

## Keep resource keys independent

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

## Generate names for the editor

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

## Inspect registered fields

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

## Show a field map to developers

Register the optional module with an explicit disclosure policy. This
example uses the panel's Access module and selects only invoices.

```go
diagnostics := flint.ModelFields(func(r *web.Request, key string) bool {
    return key == "invoices" && flint.Can(r, flint.ModelFieldsView)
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

## Supply fields at registration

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
items := resources.ProductResource(flint.ModelOptions[models.Product]{
    Scope: crud.ModelScope((models.Product{}).Active),
    Authorize: flint.AuthorizeModel(policies.Product),
}, fields.Text("title", "Title", fields.Editable(), fields.Required()))

mods := append(flint.StandardModules(), modules.InventoryModule(items))
panel := flint.New(cfg, mods...)
```

Use `crud.ModelScope` for a [native model scope](native-scopes.md) like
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

## Compare two applications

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

### Shop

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

### Warehouse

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
