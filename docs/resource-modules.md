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

On the current branch, a resource with a complete declaration also gets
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
