# DataGrid

For a panel list in one Go handler, start with [RenderGrid](grids.md).
For a table in your own frontend, [try the standalone components](components.md).

A grid can be used on a custom page or as the list of a Flint resource. Both
paths render the same table. A host using the grid alone does not register
CRUD, a panel session, or a default data endpoint.

See [optional summaries](ux-upgrade.md#an-optional-summary-for-orders) for the narrow layout, visible field rules, Workspace persistence and standalone SDK examples.

## The three boundaries

- `datagrid` is a Go package with a request, a paged source and row action
  metadata. It imports only the standard library. It can be moved independently.
- `datagrid/laravel` is the optional adapter for Laravel Go models. For other
  data (an API, an aggregate, or a static list), implement `datagrid.Source[T]`
  directly. Neither Go package imports Flint's panel or resource code.
- The React and Vue renderers in `ui/src/datagrid` take the same shape of
  columns, projected rows and optional page/sort state. They do not own HTTP,
  authorization, a router, or an application layout. The host implements
  loading and command handlers. The renderers include standalone styles.

The SDK exposes each renderer at `@assurrussa/flint-react/datagrid` or
`@assurrussa/flint-vue/datagrid`. These are SDK entry points today; no new
distribution or dependency on Flint at runtime is required by the components.

## CRUD or just the model-backed list

For full CRUD, keep using `flint.Model` with a typed `flint.Resource[T]`
and pass its registration to `flint.CRUD`. The fields, scopes, validators,
and write hooks stay on the server. The resource list uses the DataGrid
renderers automatically.

For a standalone list using a model, construct an optional adapter:

```go
load, err := gridmodel.Model(gridmodel.Options[models.Category]{
    Key: "id",
    Scope: func(ctx context.Context, q *model.Builder[models.Category]) (*model.Builder[models.Category], error) {
        // Resolve and authorize the tenant from trusted host state first.
        tenantID, err := requireTenant(ctx)
        if err != nil {
            return nil, err
        }
        return q.WhereEq("tenant_id", tenantID), nil
    },
    SearchColumns: []string{"display_name"},
    SortColumns: map[string]string{"name": "display_name"},
})
```

Here `gridmodel` is an import alias for
`github.com/assurrussa/flint/datagrid/laravel`. Handle registration errors,
then call `load(ctx, datagrid.Query{Page: 1, PageSize: 25})` in a protected
handler. The adapter scopes first, applies an allowlisted filter and sort,
and counts before pagination. The key serves as a stable tie-breaker. A scope
that adds no predicates is rejected. It may use `q.On(tenantDB)` to select the
database: both the count and the page read use that connection. Define filters
in the scope, not ordering, limits, joins or unions. The query loads no
relationships from this callback. For an explicitly authorized unscoped
list, return `gridmodel.AllRows(q)` from the scope callback.
Search follows Laravel Go's LIKE matching and the database’s case-folding
rules. Mapped columns are validated when creating the adapter. Do not serialize ORM records
directly: project only approved display fields and use a string row ID.

Try the [standalone CRUD example](../examples/datagrid-crud) for search, filtering, sorting, row actions, native Laravel model events, and a Trash workflow without installing Flint.
For the same model-to-table flow inside Flint, try the [Laravel resource example](../examples/laravel-resource). It uses the built-in grid and forms, with no custom frontend.

## Row actions

Declare `datagrid.Action[T]` with a key, display label, and `Visible`
callback. For example, your server checks edit against the current account
and the loaded row. `datagrid.ResolveActions` evaluates the callback once
per requested row/action and returns only the permitted presentation metadata.
A nil callback or a denied check never publishes the button. If authorization
fails with an error, do not publish partial results. The mutation handler
must re-check policy, record scope, and any revision or CSRF requirements.
A visible button is not a grant.

See the independent React and Vue examples in
[ui/testdata/datagrid](../ui/testdata/datagrid). Check both with
`make test-datagrid` after installing the UI and starter browser dependencies.

### Model-backed resource actions

Use [`flint.Action` and `flint.FormAction`](resource-actions.md) for a row
menu command that also appears in the detail view. A command can request
input, require a separate permission and opt into atomic execution for
selected rows. The resource owns the action and its transaction.

For an existing row-only update, keep `resource.Action[T]` in `Actions`.
The React and Vue row menus show the commands the server permits for that
record. A click sends the current revision to the server-provided URL. Flint
locks the scoped record and checks both update and action permissions again.
The server computes the changes and runs the ordinary model update, including
validation and the transactional write hook. An action cannot grant access to
edit the underlying fields.

Set `ModelOptions[T].ValidateCreate` and `ValidateUpdate` to apply Laravel Go
validation rules to the proposed model. The update hook sees the saved values
of omitted fields. See the [publish example](datagrid-resource-map.md#validate-a-resource-and-add-a-row-action).

Use `fields.HideOnIndex()` and `fields.HideOnDetail()` to omit a field from
the table or the record view independently. These views share the same row
data. Restrict disclosure with the field's read permission.

### Table layout

Choose **Customize view** on a resource list to change density, freeze the
header, hide columns, pin them to either edge or arrange them with drag and
drop or the move buttons. Enter a width in CSS pixels or drag a header divider.
The divider supports Left/Right, Shift for larger steps, and Delete or a
double-click to return to automatic sizing. Widths range from 64 to 960 pixels.
**Reset layout** restores the resource declaration. A table can inherit the
interface density or use its own compact, standard or spacious setting.

An optional `resource.GridPresentation` on `resource.Presentation.Grid`
defines the initial layout by public field key. This example pins the name and
hides the description until the administrator enables it.

```go
definition.Presentation.Grid = &resource.GridPresentation{
    Layout: resource.GridLayout{
        Density: "compact", StickyHeader: true,
        Columns: []resource.GridColumn{
            {Key: "name", Pin: "left", Width: 240},
            {Key: "description", Hidden: true},
        },
    },
}
```

Unlisted fields follow in declaration order. Only readable index fields are
available. A hidden column remains available for display through the settings
panel, whereas a field excluded by `HideOnIndex` cannot be added there.
Stale field keys are ignored and at least one available column stays visible.
Pinning pauses when the remaining viewport would be too narrow to scroll.
The fixed header scrolls inside the grid's own bounded viewport.

Both standalone SDK entries export `GridLayoutEditor`, `GridLayout`,
`normalizeGridLayout` and `visibleGridColumns`. Pass the same `columns`,
`layout` and `onLayoutChange` props to the editor and the grid.
The host owns the state and persistence. See the [React example](../ui/testdata/datagrid/react.tsx)
and [Vue example](../ui/testdata/datagrid/Example.vue).

### Bulk actions on a page

Versioned resources can opt into `BulkTrash`, `BulkRestore` and named
`BulkUpdates` with fixed field values supplied by the application. Select
records on the current page to see the total and how many are eligible for each
action. Confirming submits only those IDs and revisions. The server checks
permissions and revisions again and applies the batch atomically, up to 100
records. Moving to a different page clears the selection.

For a shared form or per-record computation, use
[`AllowBulk`](resource-actions.md#apply-one-action-to-a-selection) on a record action.

### Selecting records for export

On a resource with [export enabled](resource-export.md#choose-records-and-columns),
**Export → Select records** switches the list to an independent selection
that spans pages and survives sorting. The header checkbox affects the current
page or all rows loaded so far with **Load more**. Changing the filters clears
the selection. A reader with export permission can select rows without an
edit grant or a record revision. **Exit** returns to the usual list controls.
The standalone grid has no dependency on resource export or authorization.

### Resource list sorting

Add `fields.Sortable()` to a readable field in a model resource. For example,
`fields.Text("name", "Name", fields.Column("display_name"), fields.Sortable())`
uses the public key in the URL (`?sort=name` or `?sort=-name`), not the column name.
The database orders the scoped, filtered rows before pagination, using the
primary key to break ties. Text and null ordering follow the selected database.
With no sort selected, the existing order stays unchanged. Both clients keep
the current sort when changing filters or pages.

### Empty resource lists

Use `GridPresentation.EmptyState` to tell readers what belongs in an empty
list. The [starter catalog](../examples/starter/bootstrap/catalog.go) sets
this field alongside its existing views. For a resource with no grid settings
yet, set it before calling `flint.Model`.

```go
definition.Presentation.Grid = &resource.GridPresentation{
    EmptyState: &resource.GridEmptyState{
        Text: "No products to show yet",
        Translations: map[string]string{
            "ru": "Пока нет доступных товаров",
        },
    },
}
```

Flint checks that `Text` is nonblank when the panel boots. React and Vue show
the translation for the current language, falling back to `Text`. Omitting
`EmptyState` keeps the built-in “No records available yet.” message. Use
plain text suitable for every reader of the resource. The configuration
travels with the resource description even when rows are visible.

The message describes the first page of records visible to the current
reader. A saved view that only changes sorting or layout can still show it.
Flint uses the applied query and existing pagination data without counting
records outside the reader's scope.

| What the reader sees | What they can do |
| --- | --- |
| An empty unfiltered list | Use **New record** if the server offers it in the heading. |
| No search results | **Clear search** keeps the filters, including the trash selection. |
| No matches for the applied filters | Remove a single condition under the toolbar or use **Reset filters** to keep the search and exit the trash. |
| Empty trash | **Reset filters** returns to active records. |
| An empty page beyond the results | **Back to results** returns to the last counted page. Cursor lists offer **First page**. Simple lists offer **Previous** and a shortcut to the first page for larger jumps. |

The list keeps previously loaded rows during scrolling. A failed refresh
shows the error and lets the reader retry. The standalone DataGrid continues
to display the `emptyLabel` supplied by its host.

[Search results in React](starter-resource-search-react.png) ·
[Empty catalog in Vue on mobile](starter-resource-empty-mobile-vue.png)

**Upgrading** — convert positional literals such as
`resource.GridPresentation{layout, views}` to
`resource.GridPresentation{Layout: layout, Views: views}`. Existing keyed
literals continue to work. Rebuild custom clients with the updated SDK to
display the new messages. Older clients ignore the optional field, and
updated clients use the built-in text with older servers.

### Remove one active filter

The buttons below the toolbar show the conditions applied to the current
results, even when **Filters** is closed. For example, remove **Seller**
to search across sellers while keeping the selected store. **Clear search**
and **Reset filters** still operate separately. Changes in the form only
take effect when submitted.

A link can explicitly ask for a false toggle (`filter.active=0`) or an
empty exact text match (`filter.name=`). Applying another filter preserves
these conditions even though the checkbox or text input looks empty. Use
the condition's remove button to drop it.

Removing a condition starts on the first page and clears the row selection.
It keeps the applied search, remaining filters, sort, page size and column
layout. Saved views stay unchanged. Use the browser's Back button to return
to the previous results. With the keyboard, press Enter or Space to remove a
condition. Focus moves to a nearby condition, or to **Filters** after the
last removal.

The embedded React and Vue clients use the existing public filter labels,
translated badge values and boolean choices. No additional query is needed.
Rebuild a custom client with the matching SDK to use the new controls.
See the [React list](starter-active-filters-react.png) and the
[Vue mobile list](starter-active-filters-vue.png) in the Starter.

### Automatic scrolling in Resources

Use the native Laravel strategies `Counted` (`Paginate`), `Simple`
(`SimplePaginate`) or `Cursor` (`CursorPaginate`). Numbered links require
`Counted`. Set `Pagination{Style: datagrid.LoadMore, AutoLoad: true}` with
your chosen strategy to append pages automatically using Inertia. Leaving
`AutoLoad` unset keeps the **Load more** button as the only trigger. Both
variants render server navigation and do not offer page-wide bulk selection
on the accumulated list.

### Resource trash

Opt in with `SoftDelete: true` on a versioned resource whose model directly
declares `DeletedAt *time.Time` mapped to nullable `deleted_at`. Create the
column with a native Laravel migration. Keep the host scope about ownership
and visibility; Flint itself filters by the deletion state. Deletion and
restoration use native Laravel model updates, increment the revision and both
run the existing write hooks. Restoring requires an explicit `resource.Restore`
policy decision (and its own permission when Access is enabled). There is no
permanent-delete endpoint for an opted-in resource. Individual trash and
restore operations use [the resource connection](resource-forms.md#use-a-separate-database-for-ordinary-forms)
when configured. Otherwise they use the request database. Selecting a different
database inside `Scope` alone cannot redirect a native write.

## List search and relation filters

Mark a readable mapped text field with `fields.Searchable()` to include it
in the toolbar search. For example, on a product resource:

```go
fields.Text("name", "Product", fields.Searchable())
fields.Text("stores.name", "Stores", fields.Searchable(), fields.Filterable())
```

The list matches any marked field before counting and pagination. An exact
`Filterable()` relation filter matches any related row, and combines with
toolbar search and other supplied filters. Flint delegates the relationship
predicate to Laravel Go. To-many matches never duplicate a parent row.
With a [relation manager](relation-manager.md), a field such as `stores.name`
also respects the target resource's list policy and query scope. Its summary
shows up to 50 rows followed by an ellipsis if more exist. Search and
filters cover the entire visible collection. Matching related text follows the database's native
`LIKE` collation and wildcard behavior.

Search opts in the stored value, not a formatted label. Do not opt in a
column whose values are restricted only by a formatter or a display-only
`WithWhere` callback: neither is a search policy. Use model relationship
scopes when the restriction applies to the relationship itself. For
page-specific restrictions, use `crud.Search` instead of field-based
`Searchable()` and add the required conditions in a typed Laravel
`HasWhere` callback. A regular `crud.Scope` can likewise define a named
filter with additional conditions.

## Defaults and context for model lists

Reuse [Laravel model scopes as filters](native-scopes.md) with typed arguments.
[Resource links](resource-links.md) carry the selected filters, sort and page to the same list under the current panel prefix.

`ModelOptions.DefaultFilters` sets server-side fallbacks for registered
filters. For example, open a catalogue in city 1 and show only active
products until the operator searches for a particular product.

```go
// Declare city as an integer field and name with fields.Searchable().
options.Filters = []crud.Option[Product]{crud.WithFilters(crud.Exact[Product]("city"))}
options.DefaultFilters = map[string]string{"city": "1"}
options.ListScope = func(ctx context.Context, filters map[string]string) (crud.Predicate[Product], error) {
    if filters[resource.Search] != "" {
        return nil, nil
    }
    return func(q *model.Builder[Product]) *model.Builder[Product] {
        return q.WhereEq("active", true)
    }, nil
}
```

Flint validates defaults at startup and incoming filter values before calling
`ListScope`. The callback and the [heading action](resource-actions.md#add-an-action-to-the-list-heading)
each receive a private copy of the effective values. A submitted value overrides
its fallback. An empty named filter restores its fallback. An exact local
`Filterable()` text field still matches the empty string. Built-in search trims
whitespace and custom search preserves it. Soft-delete selection stays separate.

The toolbar, removable conditions and URLs represent the user's selection.
Resetting the filters returns to the server defaults. Use the resource title
or a heading hint to explain a default that may surprise operators.

The extra predicates are grouped with AND after the host scope. Lists, default
counts, navigation searches, external list projections and exports use the same
constraints. Direct record lookups, recent record IDs and relation managers
keep their own query context. A record found with a different city filter
can still be read if its access policy allows it. The browser's `/view`
route opens that record over the index, so the list query must also succeed.
For example, a denied default list returns HTTP 403 even if `ReadRecord`
can read that record directly.
Keep mandatory row restrictions in `Scope` and permissions in `Authorize`.
The [list tests](../resource_list_scope_test.go) exercise the HTTP and Go APIs
and CSV downloads with two teams.

## Create form suggestions

Use `fields.Initial` to suggest an editable value when someone opens a new
record. The [starter category](../examples/starter/bootstrap/app.go) starts
with [**Enabled** checked](starter-category-create-react.png).

```go
fields.Boolean("enabled", "Enabled", fields.Editable(), fields.Initial(true))
fields.Select("size", "Size", sizes, fields.Editable(), fields.Initial("M"))
fields.MultiSelect("sizes", "Available sizes", sizes, fields.Editable(),
    fields.Initial([]string{"S", "M"}))
```

Text and Textarea accept strings, Boolean accepts booleans, and Integer
accepts signed integers that fit the mapped column. Select takes a declared
choice key and MultiSelect takes a slice of distinct keys. Flint checks the
declaration when it registers the resource. Only fields writable on create
can specify suggestions. Uploads, RichText and custom scalar decoders are
unsupported.

The form submits its displayed values, including a user's explicit `false`,
`0` or cleared selection. An untouched suggestion does not mark the form as
modified. Opening an edit form still reads the stored record. A direct create
request that omits a field retains the application's usual validation and
write behavior.

For a native relation, use `fields.InitialFromFilter("post-id")` on the
`flint.BelongsTo` declaration. The [starter attachment resource](../examples/starter/bootstrap/message_attachments.go)
declares an integer `post-id` filter. Opening **Attach a file** from a filtered
list [preselects the post](starter-attachment-create-vue.png). The named filter must
exist and match the relation key's type. Only the declared filter supplies
a candidate. The same scoped query supplies the choices and, when necessary,
fetches the selected post beyond the first 50. An unavailable post is left
unselected. The writer checks the chosen relation again on save.

## Resource acceptance

The [resource map](datagrid-resource-map.md) describes the public API and
its implementation status. Use the [Laravel Go model API](https://laravel.com/go/docs/models)
and the host's policies and lifecycle. Verify the scenarios below with both
a conventional model-backed resource and a specialized resource.

| Scenario | Current boundary | Acceptance |
| --- | --- | --- |
| Declare a resource | A typed model registration describes fields and checks policy/scope. | A short declaration for `Category` yields index, record view, and create/edit/delete UI without duplicating page or form code; hidden fields and denied operations stay hidden. |
| Browse the resource | [RenderGrid](grids.md#search-filter-and-sort-rows) and the resource index share search, sorting, text and choice filters and page sizes. The posts browser suite covers selection, return links and last-page recovery in both clients. The host scopes the standalone query. | Advanced resource filters, saved views and automatic loading remain separate. The portable grid emits events for custom controls. |
| Understand an [empty resource list](#empty-resource-lists) | The resource owns messages, permissions and toolbar actions. | React and Vue distinguish an empty catalog from search, filters, trash, failed refresh and an out-of-range page. A reader without a create grant sees no create link. |
| Change a model | Create forms support explicit initial values and scoped relation suggestions. Writes use typed Laravel validation, transactional hooks and optimistic concurrency. | Suggestions can be changed or cleared. Direct writes retain their omission semantics. A stale edit cannot silently overwrite a newer record. |
| Show per-row commands | A standalone grid resolves actions from callbacks. Versioned resources using the native writer support [typed actions](resource-actions.md) in a row, detail view and selection. | Both embedded clients hide denied actions and explain disabled transitions. The starter exercises a shared cancellation form and rollback after a conflict. |
| Use relationships | `flint.BelongsTo` supports native Laravel Go associations with `int64` or `string` IDs. [Form selectors](relation-forms.md) save a set of links with the parent. [Collection tabs](relation-manager.md) save changes independently. | In the starter, edit a seller's products, attach stores to a product and follow the reverse collection on the store. Both clients keep parent edits while a child form is open. |
| Use the grid alone | Standalone React and Vue examples run without Flint's shell or CRUD routes. A Laravel-model source is optional. | The same renderer works with a model or another source without registering a resource. Its Go core is removable without the panel or ORM. |

The optional [Workspace module](workspace.md#product-lists) persists personal
layouts and named views. Bulk commands use the declared resource actions.
The standalone renderer takes layout data and emits changes to its host.
It has no dependency on the workspace store or panel routes.

## Pagination

Flint resources opt in through `Pagination: datagrid.Pagination{Style: datagrid.Links,
Sizes: []int{10, 25, 50}, DefaultSize: 25}`. The zero config retains the original
counted, 25-row Previous/Next list; it does not add a size selector.
Styles are `PreviousNext`, `Links` (requires `Counted`), and `LoadMore`.
Strategies are `Counted` (default), `Simple` (offset without a total),
and `Cursor` (keyset without offset or total). A cursor resource uses
non-null, direct sortable columns and a unique primary-key tie-break.
Laravel cursors encode order keys; do not configure a sensitive value as a cursor
sort key. Cursor traversal is not a snapshot of concurrent database writes.

The standalone Laravel adapter takes the same strategies via `datagrid.Query`.
Pass a host-approved relative `PageURL` with the allowed filters and sorting;
Laravel builds the numbered links, previous/next links, and cursor targets.
The React and Vue DataGrid accept render-ready links and size choices in the
optional `pager` prop; other data sources can provide the same shape. The
existing `pagination` / `onPage` pair remains for older standalone consumers.

Flint renders the links returned by the server. `LoadMore` uses manual,
forward-only Inertia `Scroll` with the original list URL preserved; refreshing
returns the first loaded page at that URL. It does not require a custom append
header. Use matching server and frontend SDK versions for the new modes.

### Returning from a resource form

The built-in React and Vue clients keep search, filters, sorting, page size
and the current page or cursor when opening a create or edit form. Save,
delete, Cancel and the resource breadcrumb load the current data for that
selection. A validation error or revision conflict keeps the selection on
the form. If the last row disappears, the client follows the paginator's
reset link once. `LoadMore` returns to the visible list URL without replaying
appended batches or restoring the scroll position.

The server rebuilds the return link for the same resource under the panel
prefix. A form opened directly without list parameters returns to the base
list. An unreadable write result still leads to the panel home. A host that
supplies its own create link can carry the same list query on that link.

Rebuild custom clients with the matching SDK to use the optional
`ListProps.formQuery`, `FormProps.backUrl` and `FormProps.initialValues`.
Keep the base resource and upload URLs stable. The built-in editor adds
the selection only to a form submission.

## Resource presentation

See [resource form layouts](resource-forms.md) for operation-specific tabs
and sections, conditional fields, inline editing and creating a copy.

Set `Presentation` on a `flint.Resource[T]` to choose how its actions open.
With no configuration, View opens a modal and Create and Edit open full pages.
View also supports `resource.Drawer`. Create and Edit each accept
`resource.FullPage`, `resource.Modal` or `resource.Drawer`.

For long notes or article bodies, opt in to loading a live record's detail
when it opens. Declare a version column and keep the heavy fields off the
index. All writers must advance that version on every change.

```go
Concurrency: resource.Concurrency{RevisionColumn: "revision"},
Fields: []flint.Field{
    fields.Text("name", "Name"),
    fields.Textarea("note", "Note", fields.HideOnIndex()),
},
Presentation: resource.Presentation{LazyDetail: true},
```

The web list omits detail-only values and links. **View** fetches a fresh
projection on each opening, including direct views and custom detail slots.
The server reads from the resource writer, reapplies the scope and policies,
and checks the viewer and revision against the list. An obsolete snapshot
requires refreshing the list. Transient failures offer a retry. Attachments
and repeaters retain their own loading rules. The trash list, standalone
grid and public Go list API retain their normal behavior. The model query
still reads and formats the full row. This reduces transferred HTML and JSON. Keep the default eager detail for small records.
Fields also required for editing or bulk actions may be present as separate
inputs. Use field read permissions for confidentiality.

Rebuild older custom clients before enabling this option. Try it with
`FLINT_DEMO_LAZY_ORDERS=true` on the independent Starter.
See the [retry state on React](starter-order-retry-react.png) and
[loaded order on Vue](starter-order-detail-vue.png).
To compare sizes and local handler times for 25 records with 4 KiB notes,
run `go test -count=1 -v ./internal/modules/crud -run TestDetailPayload`.

See the starter's [product drawer](starter-product-drawer-react.png),
[creation dialog](starter-product-create-vue.png) and
[full-page editor](starter-product-edit-react.png). The photo in these
examples was uploaded through the form. The seed data has no product images.

The [starter catalog](../examples/starter/bootstrap/catalog.go) groups the
product fields separately from the seller picker. For a resource with a
text field, an image upload and a `BelongsTo` picker, the configuration can
look like this.

```go
products.Presentation = resource.Presentation{
    View: resource.Drawer, Create: resource.Modal, Edit: resource.FullPage,
    TitleField: "name", PreviewField: "photo",
    Tabs: []resource.FormTab{
        {Key: "product", Title: "Product", Titles: map[string]string{"ru": "Товар"},
            Fields: []string{"name", "photo"}},
        {Key: "relations", Title: "Relations", Titles: map[string]string{"ru": "Связи"},
            Fields: []string{"seller"}},
    },
}
```

Tab names and groups belong to the host. Each key must be unique and each
tab needs a title and at least one declared field. Unknown or repeated fields
fail registration. Use public field keys, including the key of an editable
relationship. Omit optional fields from this declaration when the host disables
them. A title must refer to readable text and a preview to a readable image
upload, both visible in the record detail.

React and Vue group the controls available for the current operation. Unassigned
controls appear first under General. Empty groups disappear, and a single group
needs no tab bar. Switching tabs preserves the draft and file selections. Save
validates the whole form and brings the first invalid field into view. Tabs
use the existing relationship operations and write policy.

Opening a modal or drawer from the list visits the normal form URL. Following
that URL directly or reloading it opens a full page. On small screens dialogs
fill the viewport. Closing a changed form prompts before discarding the draft.
Save, delete and cancel use the same [return link](#returning-from-a-resource-form)
as a full page. Rebuild custom React and Vue clients with the matching SDK to
use the optional `ResourcePresentation`, `FormSurface` and `FormTab` types.

## Image and avatar fields

Use `fields.Image("image_url", "Product image", fields.Editable())` or
`fields.Avatar("avatar_url", "Avatar")` for a readable string URL. Set
`fields.Column(...)` to point the declaration at a differently named model
column. Both are presentation options: editable fields accept the URL as text.
Uploads, resizing and storage drivers are not part of this feature.

Standalone renderers accept `image: 'image'` or `image: 'avatar'` on a column,
with optional `imageAlt`. The browser loads a same-origin absolute path or an
HTTPS URL, lazily and without a referrer. A missing or failed URL gets a
placeholder. Hosts should restrict which HTTPS origins their users may supply
where required by their privacy policy.

### Native belongs-to fields

Declare the native association on the Laravel model. In Flint, declare it
once in `ModelOptions.Relations`:

```go
flint.BelongsTo[Product]("category", "Category", "category",
    visibleCategories, categoryLabel, fields.Editable())
```

Add `fields.SearchChoicesBy("name")` to an existing editable `flint.BelongsTo`
field when its choices are numerous. The option declares one mapped text
column on the related Laravel model, not another association or a new scope.
Flint checks the same create/edit policy and choice predicates before searching.
Search is a literal contains match (case behavior follows the database) and
returns up to 50 matches. In the form, type into the relation field and select
a suggestion by click or with the arrow keys and Enter. Escape closes the
suggestions without changing the selected record. Saving the association
still uses the ordinary write-time validation.


The strings are the public field key, the display label and Laravel's
association name. The foreign key defaults to `category_id`; use
`fields.Column(...)` if Laravel maps it to another column. The field is
appended after the ordinary resource fields. Omit `fields.Editable()` for
a read-only field. See the [product example](../examples/laravel-resource).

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

Use the default selector for a small reference catalogue. For a larger catalogue,
enable `SearchChoicesBy` so users can find authorized records beyond the initial
50 choices. Configure list sorting and filtering separately from the form selector.

### Format the list value of an existing field

Use `fields.DisplayUsing` on a readable field. For example, the product
model can provide an ordinary Go method that combines its name and its loaded
category. Configure the same field that the form already uses:

```go
fields.Text("name", "Name", fields.Editable(), fields.Sortable(),
    fields.DisplayUsing(Product.NameWithCategory))
```

Flint calls the method with the model after Laravel has loaded the page and
its configured relationships. It does not initiate another load. The method
should handle a nil relation, which may be missing or outside the allowed
scope. The returned string replaces the displayed value in the list. For an
image or avatar, return an image URL. The form, writes, sorting and filtering
still use the original mapped column.

For example, a boolean field can show a label in the list and still use a
checkbox in the form:

```go
fields.Boolean("active", "Active", fields.Editable(), fields.Filterable(),
    fields.DisplayUsing(func(product Product) string {
        if product.Active {
            return "Published"
        }
        return "Draft"
    }))
```

### Select and MultiSelect fields

Declare the choices once on a resource field, in the order they should appear:

```go
sizes := []resource.Choice{
    {Value: "S", Label: "Small"},
    {Value: "M", Label: "Medium"},
    {Value: "L", Label: "Large"},
}
fields.Select("size", "Default size", sizes, fields.Editable())
fields.MultiSelect("sizes", "Available sizes", sizes, fields.Editable())
```

Use a string for Select and Laravel's `db.JSON[[]string]` backed by a JSON
column for MultiSelect. Use pointer fields for nullable columns. The table
shows labels; the form and model use the stored keys. An empty selection
saves an empty array for an optional MultiSelect. Submitted values must be
configured keys and cannot contain duplicates. A retired key already in
storage remains readable and is preserved when the field is omitted from an
update; to change the selection, remove retired keys before saving. Choice
filtering is unavailable for these field types. Use [BelongsToMany](relation-forms.md) for a join table. Inline editing supports single-select fields. Use matching Flint server and client SDK versions.

### HTML source and visual editing

See [HTML source in React](starter-html-source-react.png) and
[the visual editor in Vue](starter-html-visual-vue.png). Both clients offer both modes.

Use `fields.HTML("html_annotation", "HTML annotation", fields.Editable())`
for a string or nullable string containing HTML. The React and Vue clients
start in source mode. The visual editor supports paragraphs, line breaks,
bold, italic, underline, flat ordered and unordered lists, and clearing
formatting. It accepts plain text from the clipboard. Switching modes without
editing preserves the original string. Undoing the full edit restores
the original value, including the distinction between a missing field,
`null` and an empty string. Equivalent nesting of bold, italic and underline
is accepted. A visual edit serializes the result as HTML and can normalize
whitespace, tag aliases and list structure.

If the visual editor cannot represent the markup, such as a table or a
paragraph with attributes, a full HTML document or unbalanced tags, it keeps the source open and explains why.
Source mode remains available for the full document. Read-only views show
escaped text. The field provides no HTML sanitization policy. Validate
submissions on the server and enforce the host's HTML policy before
rendering saved content on another page.

Custom pages can import `HtmlEditor` from `@assurrussa/flint-vue` or
`@assurrussa/flint-react`. Pass `id`, `label`, `value` and a `change`
callback (Vue event `@change`). A nullable input can emit `null` on undo.
Rebuild custom bundles with the matching SDK before enabling this field.

The starter's Demo messages form stores HTML and RichText independently.
It limits the HTML annotation to 128 KiB (131,072 UTF-8 bytes) on create
and update. Run the starter migrations to widen existing MySQL and MariaDB
columns to nullable `MEDIUMTEXT`. Other hosts choose a limit and column
type appropriate to their content.

### Formatted text

`fields.RichText("body", "Message", fields.Editable(), fields.Required())`
binds the form editor to a Laravel model's `string` (or nullable `*string`)
column. Use a text column. The field stores a Tiptap JSON document, not HTML.
The compact toolbar is the default: bold, italic, H2, flat bullet/numbered
lists and undo/redo. Use `fields.WithRichTextPreset(resource.RichTextArticle)`
for an H2–H6 heading selector, block quotes, tables and code blocks, as in
the starter's Demo messages. Choose the initial rows and columns when inserting a table, then
open the table controls from a cell to add or remove rows and columns.
Tables are rectangular, with no merged cells, and share the document limits
below. Code blocks preserve plain text, including indentation
and line breaks; scripts are never executed. Use Ctrl+Enter (Cmd+Enter on Mac)
to continue below a code block or table. Both presets
show live word and character counts, using visible text rather than JSON or
image labels. The preset only changes the toolbar; the shared editor preserves
supported saved content if the preset changes. Paste inserts plain text. Links,
arbitrary attributes and media URLs are not accepted. The server validates the structure and limits it to 32 KiB and
1,000 nodes, including marks. An empty document does not satisfy `Required`.

The grid and its quick-view dialog show an escaped plain-text excerpt
(up to 120 characters), never the editor document. For filtering or searching a
message, declare a separate text field such as its subject.

For a saved record, connect an editable RichText field to your existing
attachment resource:

```go
fields.RichText("body", "Message", fields.Editable(),
    fields.WithRichTextAttachmentResource(resource.RichTextAttachmentUpload{
        Resource: "post-attachments", ParentField: "post",
        FileField: "file", IDPrefix: "attachment-",
    }))
```

The attachment resource declares its Laravel belongs-to field and its usual
multipart file field. Define disk, MIME types and size on that field once.
The relation must point to the editor's model. The attachment resource's
normal list and create policies apply. The inline form supplies the parent
and file; give any other required fields a server-side default. Flint reuses
Laravel upload handling. The picker reads recent media through the attachment
resource's relation, scope and per-row read policy. Saved references use
their stable IDs even after they leave the recent list. To also include
host-provided media, add `fields.WithRichTextImages(source)` using IDs outside
the attachment prefix. Existing custom pickers can continue to supply their
own list and lookup through `fields.WithRichTextAttachments(binding, source, lookup)`.

For resumable MP4 uploads, set the attachment file's `InlineVideoProfile` to
the name of an installed TUS video profile. The same attachment binding then
serves both multipart photos and resumable videos. Set `BackgroundCreate`
on the binding when the host's create policy and hook support a verified
operator outside an HTTP request. Otherwise the operator confirms a completed
upload in the picker. Attaching a file and inserting it into the text are
separate actions. Saving the post commits the selected placement.

The same attachment binding powers the record's read-only **View** dialog,
without an extra host setting. It loads the related files only
when opened, using the declared Laravel relation and the current read
policies of both resources. Readers do not need edit access. Photos and
videos can be previewed while the record is open. Clicking a photo opens
the image viewer over the record. Set `OpenDetailImagesInNewTab: true` on the
attachment binding if photos should open via their authorized file link in a
new tab. Other files are downloads. The editor's own media lookup still
requires edit access.

Flint checks document structure and verifies each submitted image/video ID and
its kind against the record. The browser gets private panel URLs, not disk
names or object keys. Removing a placement does not detach the file. A newly
uploaded attachment belongs to the saved record; save the document to persist
its placement.

#The image dialog lets authors drag or resize the frame, select a fixed aspect
ratio or crop freely, and use arrow keys to adjust a focused frame or corner.
**Insert original** leaves the file untouched. Crop output uses the selected
pixels and an allowed browser encoding. If a frame is too large to encode
safely in the browser, choose a smaller frame or insert the full original.
Uploading still uses the attachment resource's disk, policies and validation.

## File fields

`fields.File` is an opt-in Flint Resource field, not a standalone
DataGrid transport. Declare it against a mapped string or nullable string
model column. Laravel's normal multipart parser enforces application request
limits; each field further restricts size and the MIME type detected from
the uploaded bytes. Files are stored under newly generated disk-relative
keys. A record's normal write policy and revision checks still apply, and
a JSON client cannot substitute a storage key for a file upload.
Rebuild a custom React or Vue client with the matching Flint SDK before
enabling file fields. Older SDKs do not have the upload control.

```go
fields.File("photo", "Product photo", resource.Upload{
    Directory: "product-photos",
    Preview:   resource.Image,
    MaxBytes:  2 << 20,
    MediaTypes: []string{"image/jpeg", "image/png", "image/webp"},
}, fields.Column("photo_key"))
```

The disk defaults to Laravel's configured default; set `Disk` to select a
named disk. `Preview` can also be `video` or `audio`; omit it for a download
link. This does not transcode media: preview requires a format supported by
the browser. Existing files are delivered through a record-authorized route
with range support. For public sites use Laravel's own disk API with the site's
permission rules. Saved objects follow the host's retention policy.

Use `Preview: resource.PreviewMedia` on a mixed file field to show the format
in the list and open supported raster images and videos. Images also receive
the standard thumbnail and enlargement control. The original file URL remains
available for download. Flint reads the file size through the same authorized
route when a record is opened, without a disk request for each list row.

Multipart is the default. To enable resumable upload for a field on an
existing row, opt in to `resource.TUS` and supply a host provider. See the
[optional GoUploads bridge](../integrations/gouploads/README.md).
The [unified starter](../examples/starter/VIDEO.md) runs both modes
in one Products form. Choose multipart for ordinary images, audio or
documents, and configure TUS on specific fields that need resumption.
With TUS, a pending worker response stays **Finalizing file** while the edit
form is open. Status checks become less frequent; elapsed time alone does not
mean failure. **Uploaded, not yet attached** means the worker has finalized the
object. Only saving the record attaches it. **Do not attach** clears the pending
selection without changing a saved file or deleting the uploaded object.
Leaving the form without saving also leaves the record unchanged.

On an existing revision-checked record, choose **Remove file** on an optional
file field and save. You can undo the change before saving. This detaches the
reference and stops serving that file through the record URL; it does not
delete the stored bytes. A Resource form mutation expresses removal with
`null` in `values` for that field, never combined with a new upload for the same
field. A stale revision must be resolved through the usual edit flow.

#### Shared upload profiles

The host can name reusable upload settings in `flint.Config.UploadProfiles`.
Laravel still owns the disks; omit `Disk` to use Laravel's default.

```go
cfg := flint.Config{
    UploadProfiles: map[string]resource.Upload{
        "image": {
            Preview: resource.Image, MaxBytes: 2 << 20,
            MediaTypes: []string{"image/jpeg", "image/png", "image/webp"},
        },
    },
}
```

Select the profile in a resource, and declare the common directory once:

```go
products := flint.Resource[Product]{
    Key: "products", Title: "Products", UploadDirectory: "product-photos",
    Fields: []flint.Field{
        fields.FileFromProfile("photo", "Product photo", "image", fields.Column("photo_key")),
    },
    // Other resource settings omitted.
}
```

`UploadDirectory` applies when a file field or its named profile does not
choose a directory. Use `fields.ConfigureUpload` to change `u.Directory` on
a profiled field only when it needs a different prefix. The override runs
last and changes neither the profile nor other fields. Setting
`u.Directory = ""` in the callback uses the disk root for multipart; TUS
requires a non-empty final-object prefix.

When adopting a profile on a field that already has files, keep the
effective disk and directory unchanged. Reads check the current disk and
directory, so moving to another prefix or disk requires migrating the
existing objects and updating their saved keys if those keys change.

Profiles and overrides are resolved at panel startup. Unknown names or
invalid effective settings fail registration. `fields.File` still supports
a completely inline declaration. To share TUS settings, give a separate
profile `Mode: resource.TUS` and the application's `Resumable` provider;
the effective configuration must include a final-object directory. TUS fields
remain edit-only. If a new record needs a large upload, the host can create
and authorize a draft row, then use its ordinary resource edit form. Flint
does not create, publish, or clean up drafts automatically.

### Links from a resource field

Use `fields.LinkUsing` to turn an existing scalar label into a link on the
resource list and in the stock record preview. Return a site-relative path only
after the host has authorized the destination; an empty path leaves the label
as text. When linking to a read-only record, opt the target resource into
`DirectView` and link to its `/{id}/view` document. The document rechecks the
target resource's normal read policy and scope. Use the request's panel base
for links that also appear in role preview.

For a field such as a company's website, explicitly choose
`fields.ExternalLinkUsing` instead. It accepts absolute HTTPS URLs only,
without credentials. Invalid or empty values stay plain text. An opted-in
link works on both the list and the stock preview, preserves its query and
fragment, and navigates in the same tab without sending the panel referrer.
`LinkUsing` remains same-origin; existing declarations do not change. The
host decides whether the reader may see the destination.

A mixed upload field can opt into `ShowSizeOnIndex` to display the original
object's size. This reads storage metadata for visible files on the current
page, so enable it deliberately for remote disks. Missing metadata does not
block the list or replace an unknown size with zero.
