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
appear on write forms. You can declare `Scope` and `Authorize` directly on the
unified `flint.Resource[T]` struct or pass them via `flint.ModelOptions[T]`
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
  desktop, and `fields.Summarize(flint.SummarySum)` adds server-computed table
  totals.
- `RevisionColumn` lets the server reject an edit based on stale data.
  Every writer, including jobs and external import tools, must advance it.
- `SoftDelete` enables [3-mode trash, restore and optional `ForceDelete`](datagrid.md#resource-trash)
  using the existing deletion timestamp (direct field or embedded struct).

The catalog uses a [revision column](resource-modules.md). If you have no
revision column, review the [snapshot requirements](relation-forms.md#edit-without-a-revision-column)
before choosing a concurrency strategy.

## Scope reads and authorize operations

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
registration through a [module's Resources](modules.md#extending-flint-and-laravel).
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
the SQLite host checks on React and Vue. The [resource feature map](datagrid-resource-map.md)
links to separately tested features.

## Extend the screen

| Requirement | Next step |
| --- | --- |
| Select a category using the model's relationship | [Native belongs-to fields](relation-forms.md#native-belongs-to-fields) |
| Manage many-to-many links | [Related records](relation-forms.md) |
| Group fields or save one section | [Form layouts](resource-forms.md#layouts) |
| Add a command with its own policy | [Record actions](resource-actions.md) |
| Connect to a business database | [Connection and transaction boundaries](resource-forms.md#use-a-separate-database-for-ordinary-forms) |
| Attach private files | [File fields and optional adapters](integrations.md) |
| Inspect changes and recover a record | [History](resource-history.md) |

The [larger product example](../examples/laravel-resource/admin/products.go)
adds category selection, search, photos, actions and bulk restore without
adding UI methods to the model.

### Extend the product catalogue

1. To select a category, add `flint.BelongsTo[models.Product]` to
   `Resource.Relations` (or `ModelOptions.Relations`). The [product example](../examples/laravel-resource/admin/products.go)
   uses the model's native relation and excludes categories in the trash.
2. Put `name`, `price` and `active` on a Product tab and `category` on a
   Catalogue tab using [Presentation.Tabs](resource-forms.md). Both forms
   can share the layout.
3. Add an Activate [row action](datagrid-resource-map.md#validate-a-resource-and-add-a-row-action)
   to `Resource.Actions`. Authorize it for inactive products and have
   the handler return `map[string]any{"active": true}`. Flint checks the
   revision and both the update and action policies when the user clicks.
4. To create products from the seller editor or link existing stores, add
   a [relation manager](relation-manager.md) to the saved parent resource.
5. To group products with a custom page, use a [Go module](modules.md#extending-flint-and-laravel)
   with `Resources: []flint.Registration{products}` and the same route pattern as
   the [About module](../examples/minimal/main.go). Keep one `flint.CRUD()`
   without registrations in the panel. `StandardModules()` already includes it.

For a read-only product preview from Go, see [Read a registered resource](go-api.md#read-a-registered-resource).
