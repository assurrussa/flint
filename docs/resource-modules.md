# Register versioned models in a module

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
- Without `--revision-column`, an existing-model factory still takes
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
