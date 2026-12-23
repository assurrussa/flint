# DataGrid

For a panel list in one Go handler, start with [RenderGrid](grids.md).
For a table in your own frontend, [try the standalone components](components.md).

A grid can be used on a custom page or as the list of a Flint resource. Both
paths render the same table. A host using the grid alone does not register
CRUD, a panel session, or a default data endpoint.

See [Resource fields and presentation](resource-fields.md) and [Personal workspace](workspace.md) for narrow summary layouts, visible field rules and saved table preferences.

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

Use [`flint.Action` and `flint.FormAction`](resource-actions.md) in `ModelOptions.Actions` for a row
menu command that also appears in the detail view. A command can request
input, require a separate permission and opt into atomic execution for
selected rows. The resource owns the action and its transaction.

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

### Switch between order statuses

In **Demo orders**, choose **Processing** to see orders in progress.
Copy the link to share that query or open it in another tab. The server
applies the recipient's own permissions. **All** clears just the status.

To offer shortcuts for an existing text field, declare it with
`fields.Filterable()` and `fields.Badges(...)`. Choose the badge keys
in the order you want to display them.

```go
definition.Presentation.Grid = &resource.GridPresentation{
    FilterLinks: &resource.GridFilterLinks{
        Key: "status", Values: []string{"draft", "confirmed", "processing", "completed", "cancelled"},
    },
}
```

If you already configured a layout or saved views, set `FilterLinks` on the
existing grid. Replacing the whole grid would discard those settings.

```go
definition.Presentation.Grid.FilterLinks = &resource.GridFilterLinks{
    Key:    "status",
    Values: []string{"draft", "processing", "completed"},
}
```

Both clients reuse the field's translated labels. Each link changes
`filter.status` in the [resource URL](resource-links.md) and starts on
the first page with no records selected. Applied search, other filters,
sort order and page size stay in place. Switching leaves saved views
untouched. **All** removes the key. An explicit `filter.status=` still
matches the empty string.

Use one readable index field. Each listed value needs a different badge
key. Omit `FilterLinks` to keep the regular filter form alone. Rebuild
custom clients to display the shortcuts. The standalone DataGrid has no
dependency on resource filters.

[Order resource](../examples/starter/bootstrap/orders.go) ·
[React desktop](order-status-react.png) · [Vue mobile](order-status-mobile-vue.png)

### Filter a boolean field

In Starter, open **Categories** and select **Protected**. The list shows
categories with deletion protection turned on. **All** clears
`filter.locked` and keeps **Only active** if you selected it.

[React desktop](boolean-filters-react.png) · [Vue mobile](boolean-filters-mobile-vue.png)

Declare the labels once on the [resource field](../examples/starter/bootstrap/app.go).
Both clients use them in the cell, the filter form, the active condition
and the shortcuts.

```go
fields.Boolean("locked", "Deletion protection", fields.Filterable(),
    fields.Badges(map[string]resource.Badge{
        "true":  {Label: "On", Labels: map[string]string{"ru": "Включена"}, Tone: "info"},
        "false": {Label: "Off", Labels: map[string]string{"ru": "Выключена"}, Tone: "neutral"},
    }))
```

Enable shortcuts explicitly on the existing grid. List either or both
keys once, in display order. Each needs a badge with a label and tone.

```go
definition.Presentation.Grid.FilterLinks = &resource.GridFilterLinks{
    Key: "locked", Values: []string{"true", "false"},
}
```

This gives **All / On / Off**. To match the Starter wording, override
just the shortcuts. Missing translations fall back to the field label
for that value in the current language.

```go
definition.Presentation.Grid.FilterLinks.Labels = map[string]map[string]string{
    "true":  {"en": "Protected", "ru": "С защитой"},
    "false": {"en": "Unprotected", "ru": "Без защиты"},
}
```

Use `"true"` and `"false"` in the definition. Existing URLs with `1` or
`0` still select the matching shortcut. A false filter excludes SQL
`NULL`. An empty or invalid value fails validation. Keep the original
boolean value for badges and omit `fields.DisplayUsing`. Editable booleans
keep their checkbox. Without badges the regular filter still offers
**Yes** and **No**.

### Remove one active filter

The buttons below the toolbar show applied conditions even when **Filters**
is closed. When the only condition is a selected shortcut, use **All** to
clear it. With both **Seller** and **Store** applied, remove **Seller** to
search across sellers in the selected store. **Clear search**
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

Opt in with `SoftDelete: true` on a resource whose model declares
`DeletedAt *time.Time` mapped to nullable `deleted_at` (either directly on the
struct or via an embedded `SoftDeletes` struct). `SoftDelete` works with
`RevisionColumn`, `SnapshotConcurrency()` and `LastWriteWins()`. Keep the host
scope about ownership and visibility; Flint filters by the deletion state using
three explicit modes (`filter.deleted`):

- `without` (default, empty) — active records only.
- `with` — both active and trashed records.
- `only` (or legacy `true`) — trashed records only.

Deletion and restoration run inside a transaction with write hooks. Restoring
requires an explicit `resource.Restore` policy decision (and permission when
Access is enabled). To allow permanent removal of already-trashed rows, opt in
explicitly with `ForceDelete: true` (and `BulkForceDelete: true`) on
`flint.Resource[T]` and authorize `flint.OpForceDelete` (`resource.ForceDelete`);
active rows can never be force-deleted directly. Individual trash, restore and
force-delete operations use [the resource connection](resource-forms.md#use-a-separate-database-for-ordinary-forms)
when configured. Otherwise they use the request database.

### Table summaries

Attach `fields.Summarize(...)` (`flint.SummarySum`, `flint.SummaryAvg`,
`flint.SummaryMin`, `flint.SummaryMax`, `flint.SummaryCount`) to readable
numeric or text fields on a resource to render a `<tfoot>` totals row in React
and Vue (and a compact totals card in narrow summary mode):

```go
fields.Decimal("total", "Total", fields.Sortable(),
    fields.Summarize(flint.SummarySum, flint.SummaryAvg))
```

Flint computes all declared aggregates in one SQL query over the active
authorized `Scope` and filters, supporting `int64`, `float64` and
`numeric.Decimal`, and automatically hides summary cells for any field
withheld by `AuthorizeFields(ctx)`. Standalone grids accept precomputed totals
through `flint.Grid.Summaries` (`map[string][]datagrid.SummaryItem`) without SQL coupling.

## Declare CRUD filters

Declare exact filters and typed conditions beside each resource. The model can stay in the Laravel application without importing Flint. An exact filter refers to a readable field by its public key, even when Laravel maps it to a different column.

```go
options.Filters = []crud.Option[Category]{
    crud.WithFilters(crud.Exact[Category]("name")),
    crud.WithFilters(crud.Toggle("active", "Only active", func(
        query *model.Builder[Category], enabled bool,
    ) *model.Builder[Category] {
        return query.WhereEq("enabled", enabled)
    })),
}
```

Existing models can still provide defaults through `FlintFilters() []crud.Filter[Category]`. Use `crud.ExcludeFilters[Category]("name")` when a registration must omit an inherited filter. `Field.Filter` and `FlintFilters()` share the same namespace. Flint applies exclusions to inherited filters before adding resource filters. To replace an inherited key, exclude it and add its replacement. Duplicate effective keys fail application startup.

Use `crud.Scope` for a predicate with a `bool`, `int64`, or `string` input. Flint validates `filter.<key>` parameters before invoking any condition. It applies each condition as a separate `AND` group on top of the application's access scope. The same predicates apply to rows and the result count.

New filters skip empty and absent inputs and accept explicit `false` or `0`. Unchecking a previously enabled toggle omits its parameter. Older exact text filters declared with `Field.Filter` continue to match the empty string when a URL explicitly requests it.

Operators can [remove one applied filter](#remove-one-active-filter).
The host can [set defaults and narrow a list](#defaults-and-context-for-model-lists)
or [change the heading action](resource-actions.md#add-an-action-to-the-list-heading)
based on the effective filters.

The resource list can refresh the current query, preview its readable fields, and delete an authorized row after confirmation. Versioned deletions use the row revision so a concurrent update requires another review.

Choose the [presentation of each resource](resource-fields.md#resource-presentation) in Go. For example, the starter opens product details in a drawer, creates products in a dialog and edits them on a full page with localized tabs.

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
For example, a denied default list returns HTTP 403 even if `panel.Records().Read`
can read that record directly.
Keep mandatory row restrictions in `Scope` and permissions in `Authorize`.
The [list tests](../e2etest/resource_list_scope_test.go) exercise the HTTP and Go APIs
and CSV downloads with two teams.

## Create form suggestions

[Suggest editable defaults on the create form](resource-fields.md#create-form-suggestions).

## Resource acceptance

The [resource map](datagrid-resource-map.md) describes the public API and
its implementation status. Use the [Laravel Go model API](https://laravel.com/go/docs/models)
and the host's policies and lifecycle. Verify the scenarios below with both
a conventional model-backed resource and a specialized resource.

| Scenario | Current boundary | Acceptance |
| --- | --- | --- |
| Declare a resource | A typed model registration describes fields and checks policy/scope. | A short declaration for `Category` yields index, record view, and create/edit/delete UI without duplicating page or form code; hidden fields and denied operations stay hidden. |
| Browse the resource | [RenderGrid](grids.md#search-filter-and-sort-rows) and the resource index share search, sorting, text and choice filters and page sizes. The posts browser suite covers selection, return links and last-page recovery in both clients. The host scopes the standalone query. | Advanced resource filters, saved views and automatic loading remain separate. The portable grid emits events for custom controls. |
| Understand an [empty resource list](datagrid.md#empty-resource-lists) | The resource owns messages, permissions and toolbar actions. | React and Vue distinguish an empty catalog from search, filters, trash, failed refresh and an out-of-range page. A reader without a create grant sees no create link. |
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

Choose `Counted` for numbered pages. `Simple` drops the count but still
skips preceding rows on a deep page. Use `Cursor` to walk a long ordered
list when an exact total and jumping to an arbitrary page are unnecessary;
verify your leading composite index with `flint:doctor --index-prefix`.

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

[Choose a page, modal or drawer for a resource](resource-fields.md#resource-presentation).

### Format the list value of an existing field

[Format an existing column with `DisplayUsing`](resource-fields.md#format-the-list-value-of-an-existing-field).

### Links from a resource field

[Add a link to a readable value](resource-fields.md#links-from-a-resource-field).

### Image and avatar fields

[Show an image from a URL](resource-files.md#image-and-avatar-fields).

### Select and MultiSelect fields

[Show readable labels for stored keys](resource-fields.md#select-and-multiselect-fields).

### Native belongs-to fields

[Select a seller using the product model’s relation](relation-forms.md#native-belongs-to-fields).

### HTML source and visual editing

[Edit HTML as source or in the visual editor](rich-text.md#html-source-and-visual-editing).

### Formatted text

[Store a structured article with `fields.RichText`](rich-text.md#formatted-text).

## File fields

[Save an uploaded file on a Laravel disk](resource-files.md#file-fields).

### Shared upload profiles

[Reuse file rules across resources](resource-files.md#shared-upload-profiles).
