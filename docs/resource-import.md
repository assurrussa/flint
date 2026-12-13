# Preview a CSV or XLSX import

In the [independent starter](../examples/starter/README.md#run-the-example),
sign in as an owner and open **Demo products → Import**. The preview checks
the file against the current catalogue. It leaves products, related records,
revisions, history and the audit log unchanged. There is no save step.

## Try the seeded catalogue

Save this as UTF-8 `products.csv` and choose it in the dialog.

```csv
name,sku,price,seller
Signal Lamp,DEMO-LAMP,250001,Northwind Works
Pocket light,0012,900,Northwind Works
Desk Mat,NEW-MAT,12000,Northwind Works
Standing light,0024,-1,Northwind Works
```

With the original seed data, row 2 predicts **Update**, row 3 **Create**,
row 4 **Conflict** and row 5 **Invalid**. Desk Mat already owns that name
and has no SKU. The starter requires all four values, an exact seller name
and an integer price from 0 to 1,000,000,000 kopecks. SKUs are case-sensitive.
The preview checks the trimmed input and the exact spelling from the file,
so an older SKU with surrounding spaces can still match. If both spellings
identify different products, the row is a conflict. File duplicates use the
trimmed SKU. In XLSX, store SKUs as text to keep leading zeroes.

React and Vue suggest columns by matching public field keys and localized
labels, ignoring case and surrounding header spaces. For example, rename
`name` to `Item title` to try manual mapping. Select **Item title** under
**Product** and choose **Preview**. Each field needs a different column.
Ambiguous matches stay open for selection. Extra columns are ignored.

Changing a mapping clears the previous results. Each preview sends the
original file again. Closing the dialog discards the selection. The server
keeps no import file between requests.

![Vue preview with manual column mapping and two row errors](starter-import-vue.png)

Run `make test-browser-imports` from the repository root to try both
clients with disposable starter databases.

## Enable a model resource

Set `Import` on the existing `flint.ModelOptions` before registration.
The [starter declaration](../examples/starter/bootstrap/catalog.go) uses
the default formats and limits.

```go
options.Import = flint.Import[models.DemoProduct]().
    Fields("name", "sku", "price", "seller").
    MatchField("sku", "detail.sku").
    ResolveBy("seller", "demo-sellers", "name").
    MatchBy("seller", "sku").
    Unique("name").
    MaxLength(255, "name", "sku").
    AllowCreate().AllowUpdate()
```

- `Fields` declares required inputs in display order. Use text, textarea,
  integer, boolean (`true` or `false`), single-select or belongs-to fields
  writable for each enabled operation. Include every required create field
  when enabling creation. Resources with reactive fields or repeaters are
  unsupported. Invalid declarations fail at registration.
- `ResolveBy` is required for each belongs-to field. It looks up an exact
  text value in a visible list field of the registered target resource.
  Both the relation scope and the related resource's list access apply.
  Missing, inaccessible and ambiguous sellers produce a field error. To use
  a relationship in `MatchBy`, show the relationship or its lookup column
  on the source list without a custom formatter.
- `MaxLength` limits the character count of text inputs. The product name
  and SKU match the 255-character columns declared by the starter.
- `MatchField` names a `has_one` text projection for matching only.
  Here `sku` reads `detail.sku` without making the relationship editable.
- `MatchBy` uses the resolved seller and SKU together. No match predicts
  creation and one active match predicts an update. Enable `AllowCreate`,
  `AllowUpdate` or both. Multiple matches, a match in the trash or a
  repeated key in the file cause a conflict on every affected row.
  Flint never falls back to matching by product name.
- `Unique` checks each listed scalar field separately against the file and
  visible records, including those in the trash. SQLite, PostgreSQL and
  MySQL also compare distinct text spellings in the file using the target
  column's collation. For example, a case-insensitive name column flags
  both `Torch` and `TORCH` even if neither exists in the catalogue.
  This comparison uses JSON table functions and window functions on those
  databases. Other drivers check exact decoded values within the file.
  Use visible, unformatted list columns for scalar match and uniqueness checks.

The declaration creates no database constraint. The starter stores the SKU in
`demo_product_details` and the seller in `demo_products`. This preview
cannot reserve their combination or guarantee a later write.

With [Access](access.md), the actor needs list and import grants on the
resource and list access to each lookup resource. The host's
`ModelOptions.Authorize` must allow `resource.List` and `resource.Import`
with a nil record. Use `.Authorize(func(context.Context) error)` on the
import builder for an additional policy. This policy is required without
Access. Each row must pass the configured create or update policy, scope
checks, form rules and model validation. Like the edit form, an update
checks editing rules only for changed values. A match with no changes still
counts as an update. A denied seller looks the same as a missing seller.
If the access service fails, the whole preview fails without returning
partial results. Keep these callbacks free of side effects.
Role preview blocks import. Omitting `Import` leaves the button,
permission and route unregistered.

## Call the preview from Go

Use `flint.WithPrincipal` with the registered application's context and
an already verified principal. Hosts with an HTTP-only admission policy
need `Config.AuthorizePrincipal` for direct Go calls.
Import `github.com/assurrussa/laravel-go-excel` as `excel`. The caller owns
the `io.ReaderAt` and supplies its actual byte length.

```go
func previewProducts(ctx context.Context, panel *flint.Panel, src io.ReaderAt, size int64) (flint.ImportPreview, error) {
    return panel.PreviewImport(ctx, "demo-products", flint.ImportRequest{
        Reader: src, Size: size, Format: excel.CSV,
    })
}
```

A nil `Mapping` requests automatic suggestions. If `Ready` is false, inspect
`Headers`, `Sample`, `Fields` and `Mapping`. Submit the same source with a
complete one-based mapping such as
`map[string]int{"name": 1, "sku": 2, "price": 3, "seller": 4}`.
`Ready` indicates complete mapping. Inspect `Conflicts`, `Invalid` and
`Errors` for row problems even when the Go error is nil.

The embedded clients use the server-provided `importPreviewUrl` under the
configured panel prefix. POST `multipart/form-data` to
`/{resource}/import/preview` with the current CSRF token, one `file`,
`format` (`csv` or `xlsx`) and optionally `mapping` as a JSON object string.
The list's filters and selection do not affect the lookup.

## File limits and results

- Use comma-separated UTF-8 CSV or a single-sheet XLSX with unique nonempty
  headers and at least one data row. CSV counts logical records, so a
  quoted multiline value occupies one row. XLSX keeps worksheet row numbers
  including gaps. Both count the header as row 1.
- Defaults are 5,000 data rows, 5 MiB and 64 columns. Use
  `.Limits(rows, bytes)` to adjust the first two limits and
  `.Formats(excel.CSV)` to restrict formats. Host request limits still
  apply. Flint also caps expanded XLSX data at 32 MiB, shared strings XML
  at 8 MiB and decoded data cell values at 16 MiB.
- With complete mapping, totals cover the whole file. The preview shows
  the first 50 rows and separately returns the first 100 errors, with
  source row numbers, public fields where available, codes and messages.
  **Only rows with issues** filters the displayed sample.
- An invalid file or mapping (`flint.ErrInvalidImport`, HTTP 422) or a
  limit violation (`flint.ErrImportLimit`, HTTP 413) discards partial
  results. Handle `flint.ErrOperationUnavailable` for an unregistered
  operation and `resource.ErrForbidden` for denied access.

Applying an import is future work. A write must recheck access, matches
and revisions, enforce database uniqueness and commit with history and
audit in the same transaction.
