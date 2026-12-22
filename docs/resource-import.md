# Preview and apply a CSV or XLSX import

In the [independent starter](../examples/starter/README.md#run-the-example),
sign in as an owner and open **Demo products → Import**. The preview checks
the file against the current catalogue. It leaves products, related records,
revisions, history and the audit log unchanged. Once all rows pass,
**Apply import** lets you confirm the whole file in React or Vue.

With [background operations](background-operations.md#preview-and-confirm-an-import),
reopen the preview in **My operations**. Confirming it queues a separate job.
The worker must start writing within the original 15-minute window.
Use [import telemetry](observability.md#application-telemetry) to measure
file reads, batch checks and committed rows in the worker.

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
The starter trims surrounding whitespace from SKUs before matching and
checking for duplicates. In XLSX, store SKUs as text to keep leading zeroes.

React and Vue suggest columns by matching public field keys and localized
labels, ignoring case and surrounding header spaces. For example, rename
`name` to `Item title` to try manual mapping. Select **Item title** under
**Product** and choose **Preview**. Each field needs a different column.
Ambiguous matches stay open for selection. Extra columns are ignored.

To try a successful run, remove rows 4 and 5, select the revised file and
choose **Apply import**. Check the totals and confirm. The report shows
one updated product and one created product. Closing the report refreshes
the current list with its filters intact.

Changing the file or mapping clears the previous confirmation. Preview and
apply each send the original file. The server keeps no file between requests.
Closing the dialog discards the selection and confirmation.

![Vue preview with manual column mapping and two row errors](starter-import-vue.png)

Run `make test-browser-imports` from the repository root to try both
clients with disposable starter databases.

<details lang="ru">
<summary>Как проверить импорт до записи в базу</summary>

Для ресурса с `flint.Import` откройте предварительный просмотр CSV или XLSX. Исправьте
ошибки строк и подтвердите импорт. При сбое между записью в бизнес-базу и выдачей
результата повторный запуск штатной задачи сверяется с квитанцией операции.

</details>

## Upgrade the starter catalogue

Pause catalogue writes from all processes and back up the database. The
`demo_product_details` table becomes a read-only view for `detail.sku`.
Its technical `id` now equals `product_id`. Migrate any external references
to old detail IDs before upgrading. The migration stops if another table
has a foreign key to the old table or if it has custom columns. Move those
relationships and values before retrying.
Check for custom unique indexes on `demo_products(seller_id, sku)` as well.
The migration stops on an existing custom index, including a partial index
that would leave keys in the trash unprotected.

Run `go run . migrate` from `examples/starter` before starting the updated
application. The [SKU migrations](../examples/starter/database/migrations/demo_product_sku.go)
check all legacy details, including products in the trash. If a detail
has no product, an invalid or blank SKU, or a duplicate seller and SKU
after trimming, correct the records identified by the error and rerun
the migration. The steps support restarting after interrupted MySQL DDL.

The migration copies and verifies the trimmed SKUs in `demo_products.sku`.
Products without details retain a null SKU. A case-sensitive unique index
on `(seller_id, sku)` reserves keys even in the trash. Write SKUs through
the product model.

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

// Add these only when the resource and journal are ready for writes.
options.Import.CreateMatchField("sku", "sku").AllowApply()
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
  For writable imports, pair each such projection with `CreateMatchField`.
  It initializes the underlying directly mapped `*string` column when
  creating a record. Keep this column out of the resource's ordinary fields.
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

`AllowCreate` and `AllowUpdate` alone enable predictions only. To enable
`AllowApply`, configure a revision column, [resource history](resource-history.md)
and `Config.Journal` on the same database. Custom writers must use the supplied
transaction and declare `TransactionalWriters()` on history. The host must
enforce match and unique keys with database constraints. Run migrations
after enabling writes. On the default connection Flint registers one receipt
table per panel using its configured table prefix. Setting `FLINT_DEMO_AUDIT=false` leaves the
starter with preview only.

With [Access](access.md), the actor needs list and import grants on the
resource and list access to each lookup resource. The host's
`ModelOptions.Authorize` must allow `resource.List` and `resource.Import`
with a nil record. Use `.Authorize(func(context.Context) error)` on the
import builder for an additional policy. This policy is required without
Access. Each row must pass the configured create or update policy, scope
checks, form rules and model validation. Like the edit form, an update
checks editing rules only for changed values. A match with no changes still
counts as an update in preview. A denied seller looks the same as a missing seller.
Go and HTTP import requests read admission from the panel writer and
catalogue data from the resource writer, including during preview.
If the access service fails, the whole preview fails without returning
partial results. Keep these callbacks free of side effects.
Role preview blocks import. Omitting `Import` leaves the button,
permission and routes unregistered.

## Use a business database

Set `Connection` on the existing model options. The same CSV/XLSX forms,
mapping and Go calls work on the selected writer. A preview-only resource
requires no additional tables. For confirmed writes, register the journal and
receipt migrations on the business database before serving requests.

```go
// Use the same prefix as Config.TablePrefix or FLINT_TABLE_PREFIX.
// An empty string selects the default "flint_" prefix.
migrations := append(journal.Migrations(), flint.ImportMigrations("backoffice_")...)
migrator := db.Migrator{DB: catalogDB, Migrations: migrations}
if _, err := migrator.Migrate(catalogDB.Context(ctx)); err != nil {
    return err
}
options.Connection = catalogDB
options.History = flint.History[Product]().Fields("sku", "price").TrackActions()
options.Import = flint.Import[Product]().
    Fields("sku", "price").MatchBy("sku").Unique("sku").
    AllowCreate().AllowUpdate().AllowApply()
```

Use the existing list, import and write grants or the explicit policy above.
The example assumes an editable SKU, a unique database constraint and a
revision column. Keep `Config.Journal` configured. Register the migrations
once per database and prefix. A panel with only explicitly connected imports
does not install an unused receipt table in its application database.

- The panel owns login, permissions and import policy checks. Match queries,
  validation, writes, hooks, history and receipts use the resource writer.
  `ResolveBy` targets must declare the same writer pool. A scope cannot
  redirect the operation to another database.
- The prefixed `import_results` table holds replay data. The prefixed
  `import_store` table holds a stable identifier for this installation.
  Repeating the migration preserves it. Keep both and the new
  `import_executions` table with the catalogue during backup and restore. A newly initialized store rejects a confirmation
  issued for another store even when the catalogues have identical rows.
  For a new installation from a schema-only dump with an empty `import_store`,
  run each returned migration's idempotent `Run` on the new writer to seed it.
  When an operation scope is configured, the partition must resolve at preview
  and remain the same at apply, including when retrying a committed request.
- Apply joins only a transaction on the selected writer. A foreign
  transaction is rejected. There is no atomic commit across two databases.
  To confirm a background preview, enable the
  [operations module](background-operations.md#applying-on-another-database)
  and call `options.Import.AllowQueue()` before `flint.Model`. This works with
  `AllowApply()` on an explicit connection. The original preview deadline
  applies while waiting for a worker and while acquiring locks.

Run `flint:doctor --json` after deployment. Each `import.<resource>` check
inspects the receipt columns and the installation identity on the resource
writer, even when migrations were recorded earlier. The command never creates
tables, repairs data or prints the identity. For a previously initialized
database with a lost identity, recover it from the corresponding backup.
Preview-only resources are excluded.

See the [two-database tests](../resource_connection_import_test.go) for a
working example with isolated staff access, rollback and replay.

## Preview and apply from Go

Use `flint.WithPrincipal` with the registered application's context and
an already verified principal. Configure `Config.Authorize` or `flint.Access(...)`
for panel admission.
Import `github.com/assurrussa/laravel-go-excel` as `excel`. The caller owns
the `io.ReaderAt` and supplies its actual byte length. Keep the source
unchanged across both calls.

```go
func previewProducts(
    ctx context.Context, panel *flint.Panel, src io.ReaderAt, size int64,
) (flint.ImportPreview, error) {
    return panel.Records().PreviewImport(ctx, "demo-products", flint.ImportRequest{
        Reader: src, Size: size, Format: excel.CSV,
    })
}

// Call only after the user approves this specific preview.
func applyProducts(
    ctx context.Context, panel *flint.Panel, src io.ReaderAt, size int64, approved flint.ImportPreview,
) (flint.ImportReport, error) {
    return panel.Records().ApplyImport(ctx, "demo-products", flint.ImportApplyRequest{
        Request: flint.ImportRequest{
            Reader: src, Size: size, Format: excel.CSV, Mapping: approved.Mapping,
        },
        Confirmation: approved.Confirmation,
    })
}
```

A nil `Mapping` requests automatic suggestions. If `Ready` is false, inspect
`Headers`, `Sample`, `Fields` and `Mapping`. Submit the same source with a
complete one-based mapping such as
`map[string]int{"name": 1, "sku": 2, "price": 3, "seller": 4}`.
`Ready` indicates complete mapping. Inspect `Conflicts`, `Invalid` and
`Errors` for row problems even when the Go error is nil. Offer to apply
only when `Confirmation` is nonempty.

The embedded clients use `importPreviewUrl` and, when enabled, `importApplyUrl`
under the configured panel prefix. POST `multipart/form-data` to
`/{resource}/import/preview` with one `file`, `format` (`csv` or `xlsx`) and
optionally `mapping` as a JSON object string. POST the same file and format,
the preview's `mapping` and signed `confirmation` to `/{resource}/import/apply`.
Send the current CSRF token in the `X-CSRF-Token` header for both requests.
List filters and selection do not affect the lookup.

## Confirmation and retries

A clean preview gives the same principal **15 minutes** to start an import.
The signature binds the panel, resource, file bytes, format, mapping and
the full set of operations, resolved keys, matched records, their current
imported fields and revisions. If another writer changes one of those fields
without increasing the revision, the confirmation still becomes stale.
Flint rechecks permissions, validates the file again and verifies the matches
under lock. After all transactional hooks have run, Flint checks the stored
record IDs, matching keys, imported values, permissions and revisions again.
The records, revisions, journal and receipt commit together.
A failure rolls back the whole file.

If the response is lost, choose **Retry** or resend the identical request
with the same confirmation. A committed import returns the original report
for **24 hours**, subject to current access and matching keys. The receipt
stores the report and internal record IDs for reauthorization. Each successful
new import removes up to 100 expired receipts.

An expired or mismatched confirmation, changed record or seller lookup,
or a concurrent uniqueness conflict can return `flint.ErrImportStale`
(HTTP 409). Preview again and review the current result before confirming.
Flint never silently changes a planned creation into an update.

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
- A successful `ImportReport` lists every source row in order as `created`,
  `updated` or `unchanged`. Unchanged rows retain their revision and add no
  journal event. An apply error can include a report with zero writes,
  statuses `conflict`, `invalid` or `not_applied` and up to 100 errors.
  When errors are present, `errorCount` counts all of them.
- An invalid file or mapping (`flint.ErrInvalidImport`, HTTP 422) or a
  limit violation (`flint.ErrImportLimit`, HTTP 413) discards partial
  results. Handle `flint.ErrOperationUnavailable` for an unregistered
  operation and `resource.ErrForbidden` for denied access.

See the [paginated CSV report in React](starter-import-report-react.png)
and the [mobile XLSX report in Vue](starter-import-report-vue.png).
