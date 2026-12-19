# Laravel Go application with a Flint resource

Unlike the [standalone DataGrid demo](../datagrid-crud), this app installs
**Flint** and uses its built-in DataGrid and CRUD forms. It contains no custom
table, frontend build, or HTTP handlers for products.

| File | Owns |
| --- | --- |
| [models/product.go](models/product.go) | Plain Laravel Go model. No Flint imports, column UI definitions or access rules. |
| [database/migrations](database/migrations) | The host's table and revision column. The scaffold came from Laravel's `make:migration create_products_table`. |
| [admin/products.go](admin/products.go) | The model's Flint resource: list and form fields, sortable columns, active filter, scope and operation policy. |
| [main.go](main.go) | Host app, SQLite and native commands. Explicitly installs Flint and its CRUD module. |

## Build and run

From the repository root:

```sh
cd examples/laravel-resource
go build -o resource-example .
export APP_KEY="$(./resource-example key:generate --show)"
./resource-example migrate
./resource-example db:seed categories
./resource-example flint:admin:create editor@example.test
./resource-example serve
```

Create your own password when prompted, then open
the host page at `http://127.0.0.1:8010` and follow **Open Products in Flint**.
Create two products with different prices and mark one active. Sort by price
and try **Search by name** with part of a product name, alongside the **Active** filter. Its choices are **Any**, **Yes**, and **No**. Active products can be edited but not deleted; the
rule applies to the delete route, not just the button. For an inactive product,
open **Row actions** (the three dots) and choose **Move to trash**. Enable
**Deleted only** and use **Restore** in the same menu to bring it back. There is no permanent-delete action. If the
example was already initialized, rerun `migrate` to add nullable `deleted_at`
and a nullable category reference without replacing your database.

The SQLite file is local to this directory. Keep the same `APP_KEY` if you
reuse the database, and keep it out of source control. Use
`FLINT_CLIENT=vue ./resource-example serve` for Vue or the default React.
`RESOURCE_EXAMPLE_PORT` changes the port (default 8010). The sample serves
only the literal loopback host. Its policy admits any signed-in panel admin to
this single-tenant catalogue; use your application's policy and scope outside
the example.

## Add another model

Use `./resource-example make:migration create_suppliers_table` for the table
scaffold, then edit the columns and define a plain Go struct under `models/`.
Declare the resource under `admin/` with `flint.Model`, add it to the existing
`flint.CRUD(...)` call, rebuild and run `migrate`. There is no separate
Flint resource generator in this example. The native Laravel commands manage
the application; the Flint declaration describes its admin screen.

### Try the pagination controls

Products uses numbered pagination with sizes 5, 10, 25 and 50. Add more
than five products and select five rows per page to try it. Set
`RESOURCE_EXAMPLE_PAGINATION` before starting the example to try:

- `links` (default): numbers and an exact count.
- `simple`: previous/next without a count query.
- `cursor`: previous/next without a count or an offset.
- `load-more`: appends the next cursor page when you press **Load more**.
- `infinite`: appends next cursor pages at the bottom using native Inertia scroll
  (`AutoLoad: true` with the same `LoadMore` style). The button remains available.

All modes preserve the current filter, ordering and page size while navigating.
Changing a filter, sort or size starts again at the first page.

### Image and avatar columns

Run the migrations, then create or edit a product with `/demo-product.svg` as
its Image URL. The same stored URL is shown as a thumbnail and a round avatar.
The avatar is a read-only declaration: only Image URL appears in the form.
Images load lazily; an empty or failed image displays a placeholder. Click
either image in the list or record details to open a larger, uncropped view.
**Actual size** switches from fitting the window to the original image size.

### Row actions and bulk trash or restore

Products shows the database ID as a read-only column. Set
`OverflowActions: []resource.RowAction{resource.RowDelete}` to put only Delete
(or Move to trash) in the three-dot menu. Add `resource.RowView`,
`resource.RowEdit` or `resource.RowRestore` to move those there too.
An explicit empty slice keeps all actions inline; nil keeps the legacy
`CompactActions` behavior. This setting does not grant permissions.
`BulkRestore` enables selection only on the current trash page of a
soft-delete resource. It is disabled in Load more mode, where several pages
share one table. Select one or more rows, or use the header checkbox to
select all eligible rows on this page, then click **Restore selected**.
Changing the page, sort, or filters clears the selection. A soft-delete
resource can also opt into `BulkTrash` for the same page-scoped selection
and a confirmation before moving live rows to trash.

The server rechecks scope, the relevant action permission and the version of each
explicitly selected record. If one record is stale, unavailable or denied,
the whole batch rolls back. It uses the same versioned model update and
Laravel lifecycle as the single-row action. There is no physical bulk delete
or operation on all filtered pages.

### Bulk activation

On the normal Products list, tick rows or select the eligible rows on the
current page, then click **Activate selected**. It applies a fixed value to
the editable `active` field through the same versioned model update as the
edit form. The server checks scope, update permission and revision for each
row. A rejected row rolls back the whole batch. The control is absent in
Load More and infinite modes, which accumulate several pages.

Configure the action in the Resource declaration:

```go
BulkUpdates: []flint.BulkUpdate{{
    Key: "activate", Label: "Activate selected",
    Values: map[string]any{"active": true},
}},
```

Page selection is a UI affordance; server authorization is per submitted record.
The browser only sends selected IDs and revisions. The field and value stay
on the server. This does not enable mass deletion.

### Product categories

The optional `db:seed categories` command adds two choices. Create or edit a
product and choose one under **Category**. The list and row details display
its name, not the foreign key. Choose **No selection** to clear it. An
unavailable category is not shown and changing another field does not clear
the stored relation.

The Laravel model owns `CategoryID` and `Category *Category` with
`model:"belongs_to"`. The [resource](admin/products.go) describes the
selector and supplies the related model's visibility predicates and label.
The same scope drives batched list loading, offered choices and the
transactional check when assigning a category.

### Product photo upload

After updating the example, run `go run . migrate` from this directory.
Open **Products**, create a product, and select a JPEG, PNG, or WebP file
up to 2 MiB in **Product photo**. The existing **Image URL** field is a
separate demonstration of displaying a URL, not an upload.

The photo field stores a disk-relative key in `photo_key`. Flint's link
checks the current product's visibility before Laravel streams the file.
The stock field does not expose a bucket key or require a public bucket.
To use a named local or S3-compatible Laravel disk in an application,
set `Disk` in the field declaration to the disk configured by that app.
For the public site, reuse the stored key with the same Laravel disk.
Serve public assets via that disk's public URL, and authorize private reads
before using a temporary URL or returning `web.DiskFile`/`web.DiskDownload`
from a Laravel handler. Do not reuse admin URLs as public URLs.

Replacing the photo does not delete the previous object. A failed or
ambiguous write never deletes a potentially referenced object. Hosts should
apply their own retention policy; do not expire all objects under the field
prefix because current records live there too. This example uses ordinary
multipart uploads; it does not enable TUS or require GoUploads.
