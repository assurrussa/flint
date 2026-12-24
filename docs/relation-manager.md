# Manage related records

Add a collection tab to an existing Flint resource with `flint.Related`. A
seller can have a **Products** tab for creating and editing products. A product
can have a **Stores** tab for choosing stores that already exist. Both use
the built-in DataGrid and the host's Laravel models. The embedded React and
Vue clients need no application frontend code.

The seller's **Orders** tab opens a [reactive order form](reactive-forms.md).
The seller is fixed by the tab. The order and all its items save together
while the seller's unsaved edits stay in the outer form.

Try the [starter catalogue](../examples/starter/README.md#try-native-model-relationships)
or follow the [resource installation guide](installation.md#add-products-to-the-same-panel)
to add Flint to an existing application.

Run `make test-browser-relations` from the repository root to exercise the
seller and store flows in both clients with temporary starter databases.

![Seller with an unsaved name and the Products tab open in Vue](starter-seller-products-vue.png)

## Add a read-only tab

Keep the relationship on the Laravel model. For example, the starter has
this field on `DemoSeller`.

```go
Products []DemoProduct `model:"has_many,foreign_key=seller_id,scope=Active"`
```

Register both resources in the same panel. Add the following field to the
seller's `flint.Resource[models.DemoSeller]`.

```go
RelationManagers: []flint.RelationManager[models.DemoSeller]{
    flint.Related[models.DemoSeller, models.DemoProduct]("products", "demo-products"),
},
```

The first argument is the model's relationship name in snake case. The second
is the key of the registered product resource. Flint takes the title, readable
index columns, filters, sort options and pagination from that resource.
The two resources can come from different enabled modules. Keep one
`flint.CRUD()` registration in the panel.

Flint validates declarations at startup. Use direct `[]Child` fields tagged
`has_many`, `belongs_to_many` or `morph_many,name=<prefix>` (which filters on
`<prefix>_type` and `<prefix>_id` and fills both polymorphic columns
automatically when `AllowCreate()` is enabled). Tab keys must be unique across
the resource's field tabs and collection tabs. If a module is optional, install
its tab and target together. A missing resource, a model type mismatch or an
unsupported action causes a configuration error.

## Create and edit children

Enable each operation independently. This is the seller tab from the
[starter registrations](../examples/starter/bootstrap/catalog.go).

```go
products := flint.Related[models.DemoSeller, models.DemoProduct](
    "products", "demo-products",
).Title("Products").
    Titles(map[string]string{"ru": "Товары"}).
    Columns("name", "detail.sku").
    AllowCreate().
    AllowEdit()
```

Use `products` as the element of `RelationManagers`. The nested editor reuses
the product form, validation, upload settings, revision policy and write
hooks. Flint supplies the saved seller ID before validating the product.
The child resource may expose a seller selector on its own page. That selector
is omitted inside the seller tab, and submissions cannot override its value.
Move a product to another seller through its ordinary authorized editor.

![Product editor over the seller form in React](starter-nested-product-react.png)

Writable collections require the parent primary key and a directly mapped
foreign key of the same underlying kind on the child. The foreign key may be
nullable. Keep conditions on editable fields independent of this locked key.
If the child create form exposes the key, it must accept the parent without
`VisibleWhen` or `EditableWhen` conditions.
If the relationship has a native scope, supply defaults or form fields that
make the new record satisfy it. The write rolls back if the saved row would
fall outside the collection.

## Attach and detach existing records

For a selection that should wait for the parent save, use a
[relation form](relation-forms.md). Each relationship has one write path
on a resource. A read-only tab can still display those links.

Keep the intermediate table and column names on the [Laravel model](../examples/starter/models/demo_catalog.go).
Give each parent and target pair a unique database constraint. In the product
registration, use typed policies for the operations you support.

```go
func canLinkStore(_ context.Context, product models.DemoProduct, store models.DemoStore) error {
    if product.DeletedAt != nil || store.DeletedAt != nil {
        return resource.ErrForbidden
    }
    return nil
}

func storeTab() flint.RelationManager[models.DemoProduct] {
    return flint.Related[models.DemoProduct, models.DemoStore]("stores", "demo-stores").
        Columns("name").
        AllowAttach(canLinkStore).
        AllowDetach(canLinkStore)
}
```

The picker searches visible targets and excludes current links. Users can
select up to 100 records across pages. Each pair must pass its policy. A
failure rolls back the whole selection. Detach requires confirmation and
removes just the selected link. Neither operation saves or deletes the store.

[See the mobile store picker in Vue](starter-store-picker-mobile-vue.png).

A native scope can restrict rows using intermediate-table data. Reflect any
eligibility constraints in `AllowAttach` so the picker can disable ineligible
candidates before a link exists. Flint checks membership again after insertion.
The intermediate table must accept the defaults used by Laravel's
`model.AttachTo`. Editing additional fields on the link is outside this API.

## Permissions and transactions

| Operation | Required checks |
| --- | --- |
| View a tab | List permission on both resources, a visible active parent and the scoped target query |
| Create a child | Parent update, target create and `AllowCreate()` |
| Edit a child | Parent update, membership, target update and `AllowEdit()` |
| Attach or detach | Parent update, visible target and the corresponding pair policy |

The host's scopes and Flint Access apply together. Role preview keeps its
restricted read decision and blocks mutations. The server repeats the checks
on direct requests. It locks the parent and the relevant target rows when
writing, and uses the registered child writer or Laravel's native link
operation in the same transaction. Both resources must use the same database
connection. Writes must use the connection bound to the transaction context.

Changes to a collection commit immediately. The parent revision and unsaved
form values stay intact. Cancelling the parent leaves those changes in place.
A child revision conflict stays in the child editor. On a new parent choose
**Save and continue editing** to obtain a saved record first.

## Presentation and limits

- Tabs follow the existing field groups. The standard record viewer is
  read-only. The editor opens one level of child dialogs. Each table loads on
  first use and keeps its own query and selection.
- `Title` replaces the inherited label. `Titles` adds translations.
  `Columns` accepts visible index field keys in display order. It does not
  grant access to a field or modify the child form.
- Counts use a scoped query when opening the card. Use `WithCount(false)`
  to omit a count. Flint omits the badge when a caller has a row-specific
  access resolver that cannot be verified by counting alone.
- A parent field such as `stores.name` is optional. Managed summaries display
  up to 50 related rows. The full tab, search and exact filters still cover
  all visible rows. A `BelongsTo` selector remains in `flint.Resource[T].Relations`.
- Existing resources need no migration to opt into tabs when their tables,
  keys and indexes are already present. Rebuild custom clients with the
  matching SDK. The [stores example](../examples/starter/bootstrap/stores.go)
  also demonstrates an independent resource with a read-only reverse tab.
