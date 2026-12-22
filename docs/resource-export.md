# Export a resource to CSV or XLSX

In the independent starter, open **Demo orders** as an owner, filter by
status or fulfillment and sort by total. Choose **Export → CSV** or
**Export → XLSX**. Both clients keep the current list open. The file
includes every matching order across pages in list order, even when you
start on page two. Selecting rows for a bulk action does not change it.

To keep working while a file is generated, use [background operations](background-operations.md).
The same filters, column order and selection limits apply. Each download
checks whether the visible rows and their exported values still match.

![Export all 27 matching orders from page two in Vue](starter-export-vue.png)

The four default columns are `id`, `status`, `fulfillment` and `total`. Status and
fulfillment are stored codes. The total is an integer in kopecks. Order
addresses, comments and line items stay out of the file.

## Choose records and columns

Choose **Export → Select records** to start an empty selection. Tick rows
on any page. The header checkbox affects the current page or, with **Load
more**, the rows loaded so far. You can select up to 500 records, or fewer
if the resource has a lower row limit. A selection that would exceed the
limit leaves the previous selection intact.

- Paging, changing page size and sorting keep the selection. Files follow
  the current list order, regardless of the order in which you ticked rows.
- Changing search, filters or trash view clears the selection. The list
  keeps IDs in memory for this visit. Leaving the list or reloading the
  document clears them. In the independent starter, browser Back and Forward
  reload the document to revalidate the session.
- **Clear selection** removes the ticks. **Exit** returns to the ordinary
  list. Neither action writes to the records.
- Downloading keeps the ticks so you can export another format. If only 11
  of 12 orders still match and are accessible, the file contains 11 orders
  and the list reports one skipped record. If none remain, refresh the
  selection. No file is downloaded.

Use **Export → Configure columns** for all matching records or **Columns**
in selection mode. Tick the columns to include and move them up or down.
**As in table** copies the visible, allowed columns in their current order,
including pinned columns. **Defaults** restores the host's declaration.
Apply at least one column. These choices leave the grid layout and saved
views unchanged.

![Export two orders and two columns in React on a narrow screen](starter-export-selection-react.png)

<details lang="ru">
<summary>Как выгрузить в XLSX заказы со всех страниц с текущими фильтрами</summary>

Примените фильтры в списке заказов и выберите **Экспорт → XLSX**.
Если открыли режим выбора записей, сначала нажмите **Выйти**.
В файл попадут все доступные заказы в текущем порядке. Например,
если фильтрам соответствуют 27 заказов, а на второй странице видны
семь, в файле будет 27 строк данных и заголовок.

Для ресурса включите формат `excel.XLSX` в `flint.Export[Order]()`.
При вызове из Go передайте фильтры в `ExportRequest.Filters` и оставьте
`RecordIDs` равным `nil`. Пустой срез идентификаторов вызовет ошибку.
При каждом вызове `panel.Records().Export` сервер заново проверяет права
на список и экспорт и применяет ограничения приложения.

</details>

## Enable the operation

Import `github.com/assurrussa/laravel-go-excel` as `excel` and configure the
existing `flint.ModelOptions[Order]` before registering the resource.

```go
options.Export = flint.Export[Order]().
    Fields("id", "status", "fulfillment", "total").
    Formats(excel.CSV, excel.XLSX).
    Authorize(canExportOrders).
    Limits(100_000, 32 << 20)
```

The [starter declaration](../examples/starter/bootstrap/orders.go)
uses the default limits and the built-in Access policy. Omitting the
export declaration leaves the permission, button and route unregistered.

- Declare at least one format and one column. Use unique public keys of
  readable scalar list fields. Files, relations, repeaters, custom
  formatters, rich text and hidden list fields cannot be exported.
  The declaration defines the available headers and their default order.
  Invalid declarations fail at registration.
- The existing list policy, host query scope, search, filters, trash
  selection and sort apply on every request. Ties use the primary key.
  The database query runs when the download is requested. Changes
  committed since the last page load can affect which rows match.
- The resource's `ModelOptions.Authorize` must allow both `resource.List`
  and `resource.Export`. Each receives a nil record. Neither a role grant
  nor the export builder's policy can override a denial.
- With Access, assign `resource.demo-orders.list` and
  `resource.demo-orders.export` for the starter. Preserve its seller and
  product list permissions. The optional `Authorize(func(context.Context)
  error)` adds a host policy. Without Access it is required to permit a
  download. Return `resource.ErrForbidden` to deny one.
- For a resource with `AccessScopes` and `AccessScopeQuery`, also set
  `.Scope(func(context.Context) (string, error))` on the export builder.
  Resolve one trusted exact scope such as `org/north`, even for an empty
  selection. The server checks both permissions for that scope, restricts
  the SQL query and verifies the first scope of every returned row.
  Resolve `AccessScopes` from the loaded model. A nested query on the
  cursor's transaction fails with `db.ErrCursorOpen`. This also applies
  when the host scope selects a tenant database with `On`.
- Flint binds a browser selection to the resource, panel, applied filters,
  resolved principal and explicit export scope. If the host switches tenants
  solely inside a query callback, or changes a user without resolving a
  principal, reload the list document on that switch. Flint cannot detect
  an identity or partition that only the host knows about.
- By default each synchronous file is limited to 100,000 data rows and
  32 MiB encoded. Both arguments to `Limits` must be positive. A limit
  error rejects the whole file. Narrow the filters or select fewer records
  and retry. Exporting all matches of an empty result yields a header-only file.

## Call the same operation from Go

Pass the registered application's context with a verified Flint principal.
Use the resource key as registered in the panel. Close the file on every
path after a successful call.

```go
func writeOrders(ctx context.Context, panel *flint.Panel, dst io.Writer) error {
    file, err := panel.Records().Export(ctx, "demo-orders", flint.ExportRequest{
        Format:    excel.XLSX,
        RecordIDs: []string{"17", "42", "105"},
        Fields:    []string{"total", "status", "id"},
        Filters:   map[string]string{"status": "completed"},
        Sort:      resource.Sort{Key: "total", Direction: resource.Descending},
    })
    if err != nil {
        return err
    }
    _, err = io.Copy(dst, file)
    return errors.Join(err, file.Close())
}
```

Omit `RecordIDs` to export all matches. Omit `Fields` for all declared
columns. Each slice can be set independently. Use unique canonical string IDs
and public field keys. Explicit empty slices, duplicates and invalid values
return `resource.ErrInvalidQuery`. Exceeding the selection cap returns
`flint.ErrExportLimit`. An explicit selection with no accessible matches
returns `flint.ErrExportSelectionEmpty`.

The file provides `Name`, `ContentType`, `Size` in bytes, `Rows` excluding
the header and `Skipped` for unavailable selections. A missing ID, a row
outside the authorized query and a row that no longer matches the filter
all count as skipped. Only the count is reported. Losing list or export
permission, a policy failure or a row outside the exact scope returned by
the SQL adapter rejects the entire download.

Handle `flint.ErrOperationUnavailable`, `resource.ErrForbidden`,
`resource.ErrInvalidQuery` and `flint.ErrExportLimit` according to your
transport. With a journal, call outside an existing transaction to avoid
`flint.ErrExportTransaction`. A caller must not be able to roll back the
event after gaining access to the bytes.

## Browser requests

Both clients POST a URL-encoded form to `exportUrl` under the configured
panel prefix with CSRF protection and a `format` from `exportFormats`.
Only filters and sort travel in the query. The authorized list also supplies
`exportFields`, `exportMaxSelected` and an opaque `exportContext`.

- For all matching rows, the browser submits a native form. An optional
  `fields` control contains a JSON array of ordered public keys.
- For selected rows, send `mode=selected`, the current `exportContext` and
  `ids` as a JSON array of strings. The optional `fields` control works the
  same way. The client reads `X-Flint-Export-Rows` and
  `X-Flint-Export-Skipped` and buffers the file as a Blob for download.
  HTTP 409 signals a changed selection context or no accessible matches.

Both clients disable downloads during list navigation. Downloads check SQL
admission and data against the writer, using the current published Access
decision for the request. Role preview blocks this operation.
The server finishes a private temporary file before sending the response,
releases the database cursor, then streams the file to the browser.
Request completion removes it. Allow temporary disk space for concurrent
downloads. The application owns the system's temporary directory cleanup
after a process crash.

## What the journal records

Without a journal, resource permissions and file generation work normally.
With a journal, a host using only `Config.Authorize` must also configure
`ResolvePrincipal` to identify the actor. Without an identified actor the
panel hides the button and rejects direct downloads with HTTP 403.
When a journal is configured, Flint records one `resource.export` event
per operation with actor, resource, scope, source, outcome, format and
mode (`all` or `selected`). Explicit selections include the requested count.
Success records the generated row count, skipped count and column count.
An entirely unavailable selection records a failure. Success means the
file was prepared, even if a client later disconnects. A failed journal
write prevents delivery. No record versions, individual rows or filter
values are copied into the event.

The audit page requires `audit.view`, the journal's own policy and current
list and export permission for the same resource and original scope.
The order history remains unchanged.

## Reading and importing files

[Laravel Go Excel](https://github.com/assurrussa/laravel-go-excel) also
offers `excel.Read` and per-cell validation for standalone applications.
A site, API or worker can supply an iterator or use `laravel.Rows` with
an authorized model query. The standalone package has no panel policies.

The starter [imports products](resource-import.md) and exports orders.
Map columns, preview the entire file and confirm a clean import to save
all changes together. Both operations run synchronously.

## Export from a host-owned list without CRUD

A standalone DataGrid does not register a Flint resource. Its host can call
`Panel.Records().ExportRows(ctx, source, format)` from its own authenticated route. No
routes, navigation entries, grid controls, or CRUD permissions are installed.
The server-controlled `flint.StandaloneExport` declares a stable audit and
filename key, ordered headers, permitted CSV/XLSX formats, and explicit
`Authorize` and `Rows` callbacks.

Validate filters and sort with the same code the list uses, then apply the
same authorization, scope, order, and row projection in the export. Ignore
pagination only for the resulting download. `Authorize` must check both
access to the host's list and permission to export. Its optional scope is
passed to `Rows` and recorded for audit; Flint does not use the value to
grant access. `Rows` returns a context-bound iterator of `excel.Row` values
with one value per declared header. Open and close iterator-owned resources
inside iteration and stop when the consumer stops. Flint invokes the row
source only after the codec accepts the header. Keep format allowlists, labels, source
identity, filtering, and projection on the server. Do not query again while
formatting each row of a database cursor.

The request must carry a verified Flint identity and the registered
application's context. Configure `Config.Authorize` or Access-based
admission. Role preview cannot export. No cursor is opened for a
denied request. Defaults are 100,000 data rows and 32 MiB encoded; set both
`MaxRows` and `MaxBytes` together for a host-specific limit. Flint completes
generation in a private temporary file before returning it, so a cursor error,
limit, or journal failure cannot deliver a partial download. The host's
download route sets `Cache-Control: private, no-store`, maps errors without
exposing internal details, and closes the file even if it is not delivered.
A configured journal records `standalone.export`; these events are available
through the host's journal, not through the stock Resource AuditLog view.

This entry point exports all matching rows only. Record selection, column
selection and background generation remain features of Resource exports.
CSV uses a comma by default. A host can opt in to another separator
(such as a semicolon for a local spreadsheet convention) per download:

```go
file, err := panel.Records().ExportRows(ctx, source, excel.CSV, excel.FormatOptions{CSVDelimiter: ';'})
```

Use zero options for XLSX. A nonzero delimiter on XLSX or an unsupported
delimiter returns `excel.ErrInvalid` before the row source opens. The separator
changes neither decimal formatting nor which records are included. Stock
Resource exports still use a comma.
