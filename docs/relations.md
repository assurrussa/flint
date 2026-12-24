# Relationships, managers and tree pickers


This chapter covers: [Relation forms](#save-related-records-with-a-form), [Relation manager](#manage-related-records), [Tree picker](#hierarchical-choice-treepicker).


## Save related records with a form

Use `flint.BelongsTo` for one existing record and `flint.BelongsToMany`
for a set of links. The user can change the selection before the parent
exists. **Save** commits the entire form. **Cancel** leaves the links alone.

| What the user edits | Declaration | When changes take effect |
| --- | --- | --- |
| One seller on a product | [`flint.BelongsTo`](#select-a-seller-on-the-product-form) | With the parent form |
| A set of existing product IDs in a join table | `flint.BelongsToMany` | With the parent form |
| A list of predefined string keys in one JSON column | [fields.MultiSelect](fields-and-files.md#select-and-multiselect-fields) | With the parent form |
| Owned rows with their own quantities and order | [flint.Repeater](reactive-and-precognition.md#save-children-with-the-parent) | With the parent form |
| Individual links on an existing record | [flint.Related](#attach-and-detach-existing-records) | Immediately from the tab |

### Declarative relation aggregates

Declare read-only aggregate fields on the model using `model` struct tags so
Flint attaches native Laravel Go `WithCount`, `WithExists`, `WithSum`,
`WithAvg`, `WithMin` and `WithMax` subqueries automatically:

```go
type Order struct {
    ItemsCount int      `model:"count=items"`
    HasPaid    bool     `model:"exists=payments"`
    TotalSpent *float64 `model:"sum=orders.total"`
}
```

Aggregate fields are strictly read-only (cannot set `Editable`, `Sortable`,
`Filterable` or `Searchable`) and honor `AuthorizeFields` /
`AuthorizeRecordFields`.

### Native belongs-to fields

#### Select a seller on the product form

Use `flint.BelongsTo` when a product has one seller and the user chooses
an existing seller while editing the product. Declare the relation once
on the [Laravel Go model](../examples/starter/models/demo_catalog.go).
In the starter, `DemoProduct.SellerID` holds the key and `Seller` is a
`*DemoSeller` with the tag `model:"belongs_to,foreign_key=seller_id"`.

Add the selector to the product's `flint.Resource[models.DemoProduct]`. This is the
[starter declaration](../examples/starter/bootstrap/catalog.go) with the
label translations and list visibility options omitted.

```go
res.Relations = []flint.Relation[models.DemoProduct]{
    flint.BelongsTo[models.DemoProduct]("seller", "Seller account", "seller",
        availableDemoSellers, func(seller models.DemoSeller) string { return seller.Name },
        fields.Editable(), fields.Required(), fields.SearchChoicesBy("name")),
}
```

The first three arguments identify the public field, its label and the
Laravel relation. The foreign key defaults to `seller_id`. If the model
uses another column, set `fields.Column(...)`. The selector follows the
ordinary resource fields. Omit `fields.Editable()` for a read-only field.

The starter has one shared catalog. In a multi-organization application,
filter `availableDemoSellers` using the verified organization in the request
context. Try selecting a seller, saving and reopening the product. Then submit
an ID outside the permitted scope. The server must reject it.
Use [`flint.Related`](relations.md) for a tab that manages links
on an existing record independently of a form submission.

#### Search and validate choices

Use `fields.SearchChoicesBy("name")` to search a large catalog. The option
selects a mapped text column on the related Laravel model.
Flint checks the same create/edit policy and choice predicates before searching.
Search is a literal contains match (case behavior follows the database) and
returns up to 50 matches. In the form, type into the relation field and select
a suggestion by click or with the arrow keys and Enter. Escape closes the
suggestions without changing the selected record. Saving the association
still uses the ordinary write-time validation.

The related model's ID and the foreign key must have the same underlying type,
either `int64` or `string`. The foreign key can be nullable. The related scope
may only add WHERE predicates and must preserve the query shape and connection.
Use an explicit `WhereRaw("1 = 1")`
only for a catalogue fully visible to the caller. Pass a model scope method
through this callback instead of adding `scope=...` to the association tag:
this keeps list visibility and write validation identical. The list uses Laravel's constrained
eager loading: one related query per configured association and page with
matching keys. Form options are limited to 50 authorized rows in ID order,
plus the current choice if it is still authorized. The submitted ID is
checked again inside the write transaction on the resource's context
connection. An unavailable association is not projected, and an update that
omits the field preserves the stored reference. A nullable field can be
cleared explicitly. Use the current React or Vue client for the selector.

### Build a product collection

Try the [Starter walkthrough](../examples/starter/README.md#build-a-product-collection)
in React or Vue. See the [desktop search](starter-collection-react.png) and
[mobile selection](starter-collection-vue.png). The [model](../examples/starter/models/demo_catalog.go)
declares the native relationship and the [migration](../examples/starter/database/migrations/demo_catalog.go)
makes each collection and product pair unique. Use real foreign keys and
make sure the join table accepts inserts with just the two keys.

The [registration](../examples/starter/bootstrap/collections.go) adds a
seller selector and a product selector. The following excerpt omits translations.

```go
products := flint.BelongsToMany[models.DemoCollection](
    "products", "Products", "products", orderProducts,
    func(p models.DemoProduct) string { return p.Name },
    fields.Editable(), fields.SearchChoicesBy("name"),
).MinItems(1).MaxItems(5).
    AllowAttach(canLinkCollectionProduct).
    AllowDetach(canLinkCollectionProduct).
    Build()

options.Relations = append(options.Relations, products)
options.Reactive = append(options.Reactive,
    flint.DependentRelation("products", []string{"seller"}, collectionProducts))
```

The first argument names the form field. The third names a direct
`[]Product` relationship tagged `belongs_to_many` on the model. The two
names may differ. Declare the selector on the parent form. Dependencies
must be scalar fields on that form, such as a seller or campus selector.
Put the base access predicates in the selector's scope
and leave the native relation unfiltered. The dependent callback adds
another group of predicates using the current draft. Both callbacks must
use the supplied builder and leave its connection unchanged.

- Authorize the parent operation and access to the referenced catalog in
  the host. The selector can work without a second CRUD registration.
  Scope all results, including direct searches and initial selections.
- Use `fields.SearchChoicesBy` on a mapped text column for large catalogs.
  Search returns up to 50 candidates. Opening the form also resolves
  selected records outside that page. A change of seller triggers a new
  preview. The user can remove invalid selections before saving.
- Declare both changes explicitly. Missing attach or detach policies
  deny that change. Each callback receives the current context, the
  candidate parent for additions or original parent for removals, and
  the affected related record. A new parent may have no ID yet.
- Bounds default to 0 through 100. Set `MaxItems` from 1 through 1000.
  Use `MinItems` or `fields.Required()` for a nonempty selection.
  Submit distinct string IDs, including decimal strings for numeric keys.
  In Go, pass a `[]string` to `resource.UpdateCommand.Values`.
  Omitting the field preserves the links and rechecks their eligibility.
  An empty array explicitly clears an optional selection.
- Save locks the parent on update, checks the original membership and
  locks selected targets. Flint applies only the difference, then invokes
  `AfterWrite` in the same transaction. A failed callback rolls back the
  parent and links. Removing a link leaves the related record intact.
  A partially visible set cannot be replaced. A writable relation tab
  cannot manage the same relationship on that resource.

A collection with a numeric revision advances once on a links-only change.
A no-op preserves the revision. All writers for a versioned resource must
advance the parent revision when changing its links.

### Create a tag from a selector

Add one creation policy to a searchable `BelongsToMany` selector. The
application owns the catalog model, migrations, access rules and storage.
For a short list of existing records, use `fields.ListChoices()` without a
creation policy. A local search filters the loaded choices. The following
example searches the mapped name column on the server.

```go
selector := flint.BelongsToMany[models.Post](
    "tags", "Tags", "tags", visibleTags,
    func(tag models.Tag) string { return tag.Name },
    fields.Editable(), fields.SearchChoicesBy("name"),
).AllowAttach(canAttachTag).
    AllowDetach(canDetachTag).
    CreateTemporaryUsing(tagDrafts).
    Build()
```

| Builder method | What Enter does | Effect of cancelling |
| --- | --- | --- |
| `CreateOnSaveUsing(creator)` | Keeps the label locally until the post is saved | Nothing is written |
| `CreateOnEnterUsing(creator)` | Creates a permanent catalog entry immediately | The entry remains, without a new link |
| `CreateTemporaryUsing(drafts)` | Stages a private entry with the host | The client requests removal. The host expires abandoned drafts |

An exact match selects the existing record. Only a successful parent
write changes the links. The [creator contract](../tags/tags.go) checks
permission separately from selection. Its `Authorize` method returns the
current data scope. Use a unique key in that scope and return the visible
canonical ID from `Create`, even when another writer created the tag first.
Use the transaction in the supplied context for all writes.

Only temporary mode needs `Keep`, `Take` and `Discard`. Bind each opaque
token to the complete `tags.Key` and a host-defined expiry. A failed parent
transaction rolls back consumption, so the author can correct the form.
Discard is best effort if the browser loses its connection. The Starter
rejects expired tokens immediately and removes expired rows on the next
`Keep`. A host with a fixed retention deadline can schedule earlier cleanup.
The selector rechecks the scoped IDs and the attach and detach policies.
Creation needs a stable scope and a top-level form. Tree and dependent
selectors keep their existing selection-only behavior. On creation-enabled
fields, reserve the `~flint:new:` and `~flint:temp:` prefixes for pending values.

See [My posts](forms.md#choose-and-create-tags) for a host-owned
implementation using the same policy on a standalone form.

### Edit without a revision column

The [training application](../examples/starter/web/testdata/consumer/training.go)
keeps sessions, campuses, instructors and their join table on a second
connection. It uses a snapshot because the existing session table has no
revision column.

```go
res.Concurrency = flint.Concurrency{Snapshot: true}
res.Connection = businessDB
```

Choose one concurrency mode. The snapshot is an opaque token calculated
with the Laravel application key over the resource, ID, editable stored
fields and sorted IDs of the declared collections. Use the same stable
application key on every replica. No snapshot column or panel migration
is required. The [connection rules](resource-forms.md#use-a-separate-database-for-ordinary-forms)
also apply to searches, previews, validation and writes. Set
`flint.Resource[T].Connection` explicitly to use a different database.
A scope alone cannot redirect a snapshot or many-to-many form, even
when the application supplies its own writer.

Keep the original `record.snapshot` while editing. Send it as `snapshot`
on preview and update, including a retry after a validation error. For
direct updates use `resource.UpdateCommand.Snapshot`. A missing or malformed
token fails validation. A stale token produces a record conflict, including
when another user changed only links. The stock clients preserve the draft
and ask the user to reopen the record. Review the latest values before
applying changes again.

This mode compares current contents. It cannot detect a value that changed
and then returned to its original state, or changes outside the declared
fields and memberships. Use a numeric revision when every transition matters.
Snapshot mode covers ordinary edits and [independent scalar sections](resource-forms.md#save-one-section-at-a-time).
For example, the [custom session page](custom-pages.md#save-a-resource-section)
can rename a session after a change to its instructors. A stale full save
still conflicts. Snapshot mode does not enable deletion, inline or bulk
actions, or nested row editors.

### Use the picker on a custom page

Both SDKs export `ChoicePicker`, `ChoiceValue`, `ChoiceSource` and
`FieldChoice`. The [React planner](../examples/starter/web/testdata/consumer/TrainingPlanner.tsx)
and [Vue planner](../examples/starter/web/testdata/consumer/TrainingPlanner.vue)
use the same picker without submitting a Resource form.

```tsx
import { ChoicePicker, type ChoiceValue } from '@assurrussa/flint-react'
import { useState } from 'react'

function Shortlist({ source }: { source: string }) {
  const [ids, setIDs] = useState<ChoiceValue>([])
  return <>
    <label htmlFor="shortlist">Shortlist</label>
    <ChoicePicker id="shortlist" label="Shortlist" multiple maxItems={2}
      source={source} value={ids} onChange={setIDs} />
  </>
}
```

```vue
<script setup lang="ts">
import { ref } from 'vue'
import { ChoicePicker, type ChoiceValue } from '@assurrussa/flint-vue'

defineProps<{ source: string }>()
const ids = ref<ChoiceValue>([])
</script>

<template>
  <label for="shortlist">Shortlist</label>
  <ChoicePicker id="shortlist" label="Shortlist" multiple :max-items="2"
    :source="source" v-model="ids" />
</template>
```

Use a string ID or `null` for one selection and a string array for multiple
selections. Provide a visible label associated with `id`. Pass `choices`
for local options. For remote search, use a same-origin URL accepting `q`
and returning `{"choices":[{"value":"7","label":"Jordan Bell"}]}`, or a
callback `(term, signal) => Promise<FieldChoice[]>`. Recreate the source when
the parent selection changes and pass the abort signal to the request.
Keep the callback stable between renders of the same search context.
Set `searchDisabled` to prevent new selections while allowing users to
remove old links. Set `disabled` to block both operations.
Preload the current labels in `choices` or supply a [resolver for missing IDs](../examples/starter/web/testdata/consumer/instructors.ts).
The host owns authorization, validation and saving on custom pages.

Rebuild custom clients with the SDK from the same Go module before enabling
snapshot or many-to-many forms. Flint checks the `relationForms` capability
at startup. Other resources continue to work with the previous client.

Run `make test-browser-relations` for the Starter and `make test-consumer`
for the packaged SDKs and the training application.

### Editable pivot fields on BelongsToMany

When a join table carries extra attributes (such as `role` or `expires_at` on a
project membership), declare them directly on `flint.BelongsToMany` with
`PivotFields(...)` (or on a relation manager via `flint.Related.PivotFields(...)`):

```go
members := flint.BelongsToMany[Project](
    "members", "Members", "members", availableUsers,
    func(u User) string { return u.Name },
    fields.Editable(), fields.SearchChoicesBy("name"),
).AllowAttach(canLinkMember).AllowDetach(canLinkMember).PivotFields(
    fields.Select("role", "Project role", memberRoles, fields.Editable(), fields.Required()),
    fields.Date("expires_at", "Access until", fields.Editable(), fields.Nullable()),
).Build()
```

Pivot fields respect `AuthorizeFields` and `AuthorizeRecordFields` using
composite keys (`members.role`, `members.expires_at`), participate in signed
concurrency snapshots, advance numeric revisions on pivot-only edits, and record
diffs in audit history.

### QuickCreate modal on BelongsTo

Allow staff to create a missing related record without leaving an unsaved parent
form by chaining `WithQuickCreate(targetResourceKey, fieldKeys...)` on
`flint.BelongsTo` (or `fields.QuickCreate(...)` on options):

```go
seller := flint.BelongsTo[Product](
    "seller", "Seller", "seller", availableSellers,
    func(s Seller) string { return s.Name },
    fields.Editable(), fields.Required(),
).WithQuickCreate("sellers", "name", "email")
```

The server checks `resource.Create` on the target resource and hides the
`+ Create` button automatically when the actor lacks permission or when
read-only `RolePreview` is active. Submitting the modal runs the target
resource's normal `AuthorizeFields`, `ValidateCreate` and database transaction,
then selects the newly created record in the parent form without losing unsaved
edits.

### Polymorphic selector (`flint.MorphToSelect`)

When a model carries a polymorphic pair such as `CommentableType` / `CommentableID`
tagged `model:"morph_to,..."`, expose an editable composite type + record picker
with `flint.MorphToSelect[T]` and `flint.MorphOption[R]`:

```go
commentable := flint.MorphToSelect[Comment](
    "commentable", "Target", "commentable",
    []flint.MorphTarget{
        flint.MorphOption[Post]("post", "Post", visiblePosts, func(p Post) string { return p.Title }),
        flint.MorphOption[Video]("video", "Video", visibleVideos, func(v Video) string { return v.Title }),
    },
    fields.Editable(), fields.Required(),
)
```

Every `MorphOption` scope must add an explicit predicate (for example tenant
filtering or `q.Where("id", ">", 0)`). On reads Flint formats the target with
a type badge; on create/update it verifies inside the resource transaction on
the same `Connection` that `(morph_type, morph_id)` belongs to the declared
`targets` allowlist and passes the target model's `scope`.


## Manage related records

Add a collection tab to an existing Flint resource with `flint.Related`. A
seller can have a **Products** tab for creating and editing products. A product
can have a **Stores** tab for choosing stores that already exist. Both use
the built-in DataGrid and the host's Laravel models. The embedded React and
Vue clients need no application frontend code.

The seller's **Orders** tab opens a [reactive order form](reactive-and-precognition.md).
The seller is fixed by the tab. The order and all its items save together
while the seller's unsaved edits stay in the outer form.

Try the [starter catalogue](../examples/starter/README.md#try-native-model-relationships)
or follow the [resource installation guide](installation.md#add-products-to-the-same-panel)
to add Flint to an existing application.

Run `make test-browser-relations` from the repository root to exercise the
seller and store flows in both clients with temporary starter databases.

![Seller with an unsaved name and the Products tab open in Vue](starter-seller-products-vue.png)

### Add a read-only tab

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

### Create and edit children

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

### Attach and detach existing records

For a selection that should wait for the parent save, use a
[relation form](relations.md). Each relationship has one write path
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

### Permissions and transactions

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

### Presentation and limits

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


## Hierarchical Choice (`TreePicker`)

Flint supports lazy hierarchical relation pickers for both `BelongsTo` and `BelongsToMany` relations using `fields.Tree(parentColumn, opts...)`.

### Go Declaration

```go
flint.BelongsTo[Category, Category](
    "parent", "Parent category", "parent",
    visibleCategories,
    func(c Category) string { return c.Name },
    fields.Editable(),
    fields.Tree("parent_id",
        fields.TreeOrderBy("sort_order"),
        fields.TreeSearchColumn("name"),
        fields.TreeMaxDepth(16),
    ),
)

flint.BelongsToMany[Team, Department](
    "departments", "Departments", "departments",
    visibleDepartments,
    func(d Department) string { return d.Name },
    fields.Editable(),
    fields.Tree("parent_id",
        fields.TreeLeafOnly(),
        fields.TreeOrderBy("sort_order"),
        fields.TreeSearchColumn("name"),
    ),
).AllowAttach(canAttach).AllowDetach(canDetach).Build()
```

### Security and Data Invariants

- **Scope isolation**: Every root, child, `hasChildren`, search, and ancestor-path query runs inside the relation's `Scope`. Requesting `?parent=<hidden>` returns `404 Not Found` and never leaks hidden descendants.
- **Cycle protection**: Ancestor traversal and self-referential `BelongsTo` updates enforce `MaxDepth` (default 16, max 32) and a visited set; selecting self or a descendant returns `422`.
- **`TreeLeafOnly()`**: Enforced both in the UI and inside the write transaction (`LockForUpdate`).
- **Explicit IDs**: Visual `indeterminate` state on a multi-select branch never auto-adds unselected or hidden children on save.
- **RolePreview**: Tree lookup routes are hidden and return `404`/`403` in read-only role preview.

### UI SDK v2

`<TreePicker>` is exported from `@assurrussa/flint-react` and `@assurrussa/flint-vue`, and `createTreePicker` (plus `buildVisibleTreeRows` and `selectedTreeIds`) from `@assurrussa/flint-react/controllers` and `@assurrussa/flint-vue/controllers`, with full WAI-ARIA `tree` keyboard navigation (`ArrowUp`/`ArrowDown`/`ArrowLeft`/`ArrowRight`, `Home`/`End`, `Enter`/`Space`, `Escape`).

For custom sources set `selectable: false` and an optional localized
`disabledReason` on a node. React and Vue render the reason as plain text.
An unavailable branch can still expand. Check submitted IDs on the server
and keep the calculation of automatic selections in the application.
