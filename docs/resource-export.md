# Export a resource to CSV or XLSX

In the independent starter, open **Demo orders** as an owner, filter by
status or fulfillment and sort by total. Choose **Export → CSV** or
**Export → XLSX**. Both clients keep the current list open. The file
includes every matching order across pages in list order, even when you
start on page two. Selecting rows for a bulk action does not change it.

![Export all 27 matching orders from page two in Vue](starter-export-vue.png)

The four columns are `id`, `status`, `fulfillment` and `total`. Status and
fulfillment are stored codes. The total is an integer in kopecks. Order
addresses, comments and line items stay out of the file.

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
  The order of the declaration determines the headers and their order.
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
- By default each synchronous file is limited to 100,000 data rows and
  32 MiB encoded. Both arguments to `Limits` must be positive. A limit
  error rejects the whole file. The browser returns to the filtered list
  with a warning. Narrow the filters and retry. A selection
  with no matches yields a header-only file.

## Call the same operation from Go

Pass the registered application's context with a verified Flint principal.
Use the resource key as registered in the panel. Close the file on every
path after a successful call.

```go
func writeOrders(ctx context.Context, panel *flint.Panel, dst io.Writer) error {
    file, err := panel.ExportRecords(ctx, "demo-orders", flint.ExportRequest{
        Format:  excel.XLSX,
        Filters: map[string]string{"status": "completed"},
        Sort:    resource.Sort{Key: "total", Direction: resource.Descending},
    })
    if err != nil {
        return err
    }
    _, err = io.Copy(dst, file)
    return errors.Join(err, file.Close())
}
```

The file provides `Name`, `ContentType`, `Size` in bytes and `Rows` excluding
the header. Handle `flint.ErrOperationUnavailable`, `resource.ErrForbidden`,
`resource.ErrInvalidQuery` and `flint.ErrExportLimit` according to your
transport. With a journal, call outside an existing transaction to avoid
`flint.ErrExportTransaction`. A caller must not be able to roll back the
event after gaining access to the bytes.

The embedded clients use a native POST to the server-provided
`exportUrl` under the configured panel prefix, with the current CSRF
token and one format from `exportFormats`. Only validated filters and
sort order travel in the query. While a new list selection loads, both
clients disable export to prevent downloading the previous selection.
Role preview blocks this operation.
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
per operation with actor, resource, scope, source, outcome and format.
Success records the generated row count, including zero. It means the
file was prepared, even if a client later disconnects. A failed journal
write prevents delivery. No record versions, individual rows or filter
values are copied into the event.

The audit page requires `audit.view`, the journal's own policy and current
list and export permission for the same resource and original scope.
The order history remains unchanged.

## Reading files and future imports

[Laravel Go Excel](https://github.com/assurrussa/laravel-go-excel) also
offers `excel.Read` and per-cell validation for standalone applications.
A site, API or worker can supply an iterator or use `laravel.Rows` with
an authorized model query. The standalone package has no panel policies.

Flint currently downloads the complete filtered selection. Selecting
columns or individual records, importing products with a mapping preview
and confirmation, and queued processing with progress and retention are
future steps. A product import must first resolve the seller and the
uniqueness of `detail.sku`, which lives in the product detail table.
Use the existing create and update policies, validation, revision checks
and transactional history when implementing the write.
