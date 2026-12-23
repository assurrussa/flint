# Record history and audit log

A Laravel Go application can keep its journal with or without a panel. A
product price changed by an API, a queue worker and Flint can appear in the
same timeline. The business service owns the write, including who may make
it. Flint reads the journal under the current viewer's permissions.

## Try the starter

Use the independent starter with Access and the demo catalogue enabled.
Run the starter migrations. As an owner, create a product, edit its price
twice and open **View → History**. Compare the first two versions. Preview
the first one and restore only **Price**. The name stays unchanged. A new
event records the restoration and the earlier versions remain available.

![Compare product versions in React](starter-history-react.png)

Open **Audit log**, filter by resource `demo-products` and enter the product ID.
The list shows event headers. Open a record to review its permitted values.

![Filtered audit log in Vue](starter-audit-vue.png)

In **Demo orders**, change an item's quantity and save. The total and positions
belong to the same version. Confirm the order and reopen it. The history
remains readable. Confirmed orders cannot be edited or restored.

## Connect one journal

Flint depends on [Laravel Go Audit v0.1.0](https://github.com/assurrussa/laravel-go-audit/releases/tag/v0.1.0).
Go downloads it with the other dependencies. The journal requires Laravel Go
v0.4.0 or later so it can reject a transaction after commit or rollback.
To use the same version in a separate application, run the following command
in its Go module.

```sh
go get github.com/assurrussa/laravel-go-audit@v0.1.0
```

The [standalone example](https://github.com/assurrussa/laravel-go-audit/blob/v0.1.0/examples/standalone/main.go)
shows the migrations, writes and authorized reads on SQLite.

The host creates an `audit.Journal` once. Register its migrations on the same
database as the audited records. Set its table prefix before first use. The
default tables are `audit_events` and `audit_versions`. They are independent
of the Flint authentication audit, table prefix and workflow journal.

```go
journal := audit.New(audit.Config{
    ResolveActor: resolveActor,
    Authorize:    authorizeEvent,
})

app.Migrations = append(app.Migrations, journal.Migrations()...)
panelConfig.Journal = journal
```

Here `app` is the host's `laravel.Options`. The application supplies
`resolveActor(context.Context) (audit.Actor, error)` for its own services.
Use a trusted namespace and subject. Flint supplies its verified principal
for its own operations. The same ID in two namespaces names two actors.

`authorizeEvent(context.Context, audit.Entry) error` evaluates a header.
Check both the original organization and current subject visibility. Return
`audit.ErrForbidden` to omit an event. Any other error fails the read.
Omitting the policy makes the journal write-only. Direct access to the
journal runs this host policy independently of any Flint permissions.

## Track a resource

Keep the resource's existing scope, authorization, revision column and
validators. Add the history declaration to its `flint.ModelOptions[Product]`.

```go
options.History = flint.History[Product]().
    Fields("name", "price").
    TrackActions().
    AuthorizeView(canReadHistory).
    AllowRestore().
    AuthorizeRestore(canRestore)
```

Both extra policies take `(context.Context, Product) error`. Return
`resource.ErrForbidden` on denial. Viewing history also requires current
list and row access. Updates require the usual update and edit policies.
Without `AuthorizeView` Flint records events without exposing the tab.

- `History[Product]()` records operations only. `Fields` selects readable
  public scalar keys. Omit private notes, tokens, passwords and file fields.
  `Mask("phone")` replaces a tracked value before persistence. Each snapshot
  remembers its masked keys even if the active policy later changes.
  Updates that change only untracked or masked values keep an event header
  without a duplicate snapshot.
  Two aliases of the same column must agree on masking. Fields with custom
  display callbacks or custom scalar serializers cannot be tracked directly.
- `TrackActions()` records the server action key. Each changed row in a bulk
  operation has its own event with the same group ID. The submitted action
  form stays out of the journal.
- `TrackViews()` asks the embedded client to report opening a detail view.
  This optional event requires an authorized POST. It records the opening
  of the detail dialog. List requests create no view events.
- `Repeaters("items")` includes the group's readable scalar detail fields,
  stable row IDs and positions. Review the group's fields before enabling it.
  Current rows require the child read policy. To display deleted rows, supply
  `AuthorizeArchivedRow(ctx, parent, group, id)`. Related display projections
  and fields with custom formatters are excluded. See the
  [order registration](../examples/starter/bootstrap/orders.go).
- Relation Manager creates and edits use the target resource's declaration.
  Attaching and detaching emit parent events without changing its revision.
- With scoped Access, the first exact scope identifies each event. Otherwise
  use `Scope(func(context.Context, Product) (string, error))` for a partitioned
  service. Use the same `kind/id` values in the application. A scope move
  omits the previous scope's values from the new event.
- Use `TransactionalWriters()` only when custom writers use the supplied
  transaction and return all errors. A failed write, journal failure or
  outer rollback rolls back both operations. The final snapshot follows
  the transactional `AfterWrite` hook. Unchanged patches skip the write.

## Record changes outside Flint

The independent package needs no Flint import. Use the same subject key and
ID for a given resource. `Track` uses Laravel column names. When a public
field key differs, use an explicit, allowlisted `audit.Entry` projection
with `Journal.Append` to align the keys.

```go
products := audit.Track[Product]("products").Fields("name", "price")
err := db.Transaction(ctx, func(tx context.Context) error {
    before, err := loadProductForUpdate(tx, id)
    if err != nil {
        return err
    }
    after, err := changePrice(tx, before, price)
    if err != nil {
        return err
    }
    return products.Record(tx, journal, before, after)
})
```

The host functions must lock the original row, keep the original values,
check permissions, advance the revision and return the final stored state.
Use `Create` and `Delete` at insertion and physical deletion to separate
records that reuse an ID. Instrument each application write once. Direct
SQL, unrelated ORM calls and background media publication do not automatically
pass through Flint. A revision may therefore have no captured snapshot.

For an export or a business event, call
`journal.Log(ctx, audit.Event("product.exported").Subject("products", id).Source(audit.CLI))`.
Record denials explicitly outside a rolled-back transaction. Use
`journal.History(ctx, audit.Subject("products", id), audit.Limit(20))`
to read captured changes. The [cross-application test](../e2etest/history_test.go)
shows both directions.

## Business databases and selective recording

When `ModelOptions.Connection` selects a business database, run the same
`journal.Migrations()` there. Each write appends its event and snapshot in
the business transaction. A journal error rolls back that write. Flint reads
versions, compares them, logs views and restores records on the same pool.
Resource permissions and the history view and restore policies use the
application connection. The journal's own `audit.Config.Authorize` receives
the journal database context. Bind application dependencies explicitly if
that callback needs another database.

```go
options.Connection = catalog
options.History = flint.History[Product]().
    ConnectionName("catalog").
    Fields("price", "name").
    AuthorizeView(canReadHistory).
    When(func(ctx context.Context, kind, action string) bool {
        return kind != audit.Updated || action != "normalize"
    })
```

`ConnectionName` supplies a diagnostic label only. The fallback for an
explicit pool is `resource-<key>`. Use a short key such as `catalog` and
keep credentials out of labels. Without `Config.Journal`, built-in history
is disabled and requires no audit tables.

By default every eligible operation is recorded. `When` receives the
server-side operation kind and action key (empty for an ordinary edit).
Returning false skips both event and snapshot for updates, relation link
changes or opted-in views. It does not remove those values from future
snapshots. Use `Fields` and `Mask` to control what may ever be stored.
Creation, deletion, trash, recovery and version restore remain recorded
to preserve lifecycle boundaries. MCP proposals require unconditional
history on the application database. Synchronous [imports](resource-import.md#use-a-business-database)
keep their receipts and history on the resource writer. Queued writes
require the application pool.

## External history source

When a resource's audit trail already lives in an external service, an archive,
or a host-managed store, attach a read-only
`flint.HistorySource` without configuring `Config.Journal`:

```go
options.History = flint.History[Invoice]().
    Fields("status", "amount").
    Mask("tax_id").
    AuthorizeView(canReadInvoiceHistory).
    ExternalSource(invoiceHistorySource)
```

- **Read-only by default**: Flint never writes panel mutations to an external
  source and rejects `TrackViews()` and `TrackActions()`. `AuthorizeView` is
  mandatory.
- **Strict allowlist, masking, scope and bounds**: Flint strips every field key
  not listed in `Fields(...)`, redacts both resource-level and event-level
  `Masked` keys, drops events whose `Scope` does not match the current record
  scope, caps pages at 50 events, caps snapshots at 64 KiB per event, and
  validates opaque UTF-8 string cursors (max 256 bytes).
- **Optional comparison and restore**: implement `flint.HistoryVersionFinder`
  to enable version comparison (`CompareURL` is omitted otherwise). Combining
  `AllowRestore()` with `ExternalSource` requires `HistoryVersionFinder`,
  `AuthorizeRestore`, a `RevisionColumn`, and `ExternalHistoryEntry.CompleteSnapshot == true`;
  partial or delta events (`CompleteSnapshot == false`) are always rejected on
  preview and restore.
- **Multi-DB compatibility**. `ExternalSource` also works with an explicit
  resource connection. It owns its own reads. The built-in journal's
  `When` and `ConnectionName` options do not apply to external sources.

## Read, compare and restore

The browser loads the history tab on demand. Go callers can use
`Panel.History().Read` starting with an empty cursor (`""`). The next cursor and event
IDs are decimal strings on the wire. `History().Compare` accepts two
event IDs in the same current lifetime. The record revision is a separate
concurrency token.

Applications can track different subsets of a record. Comparing two
snapshots shows only compatible values present in both, including explicit
nulls. A missing field in a partial snapshot does not mean it was cleared.
Masking in either snapshot excludes that field or collection from comparison.

`History().PreviewRestore` returns eligible differences and the current revision.
`History().Restore` takes a `flint.RestoreVersionCommand` with the source
event ID in `Version`, the preview's `Revision` and selected `Fields`. The
server resolves values again, verifies the source under the row lock, and
uses the normal update operation. A stale preview returns a conflict. Refresh
and review the changes again. The client never automatically retries.

Restores carry the action key `restore_version`. Both the timeline and audit
log show the source revision when it is visible on the same page. A filtered,
expired or inaccessible source leaves the restore visible without that
revision. The journal retains the reference in `source_event_id` metadata.

Only eligible scalar fields can be restored. Computed values, action-owned
status, files, relations, repeaters, masked values and service columns cannot
be restored directly. The normal form rules still apply. For example a
change to delivery can require an address that was deliberately never stored.

[Mobile restore preview in Vue](starter-history-restore-mobile.png)

## Audit access and maintenance

Include `flint.AuditLog()` in `flint.New` alongside `flint.Access(...)`. Assign `audit.view` globally or for the permitted scope.
Both the page under the configured panel base and `Panel.History().AuditEvents`
apply those grants, the journal policy and the subject's current history
access before pagination. Removed and inaccessible subjects are hidden.
The log omits arbitrary metadata and snapshot payloads. Date filters include
both selected UTC calendar days. The Go filter's `Until` is exclusive.

An enabled [collection export](resource-export.md#what-the-journal-records)
writes one `resource.export` event without a record ID. Its header shows the
format and, on success, the number of data rows. When selected records have
become unavailable, the header also shows how many were skipped. Individual
IDs, filter values and cell contents stay out of the event. Visibility requires the
original audit scope and current list and export access. Exporting leaves
record versions and revision numbers unchanged.

A confirmed [import](resource-import.md) records one creation or update
event per changed record, all with the same group ID. With `TrackActions()`,
the action is `import`. The starter tracks product name and price. A match
with no changes keeps its revision and adds no event. A journal failure
rolls back the entire file, and retrieving a committed report adds no events.

The starter uses `catalog.history.view` and `catalog.history.restore` for its
resource policies. Set `FLINT_DEMO_AUDIT=false` to disable this integration.
Product imports then offer preview only. Omitting the panel journal and log
module keeps stored data intact.

Retention is disabled by default. A trusted maintenance command can set
`audit.Config.Retention` and call `journal.Prune(ctx, batch)` until the count
is zero. Each call removes up to 500 expired events with their snapshots in
one transaction. Pruning permanently removes those versions from comparison
and restoration. No worker or scheduler starts automatically.

### Select a journal database

`flint.AuditLog()` keeps the application database as its only source.
To read a different pool, replace that module with a named list.

```go
flint.AuditLogFrom(
    flint.AuditSource{Key: "app", Label: "Application"},
    flint.AuditSource{
        Key: "catalog", Label: "Catalog", Connection: businessDB,
        Authorize: canReviewCatalog,
    },
)
```

All sources use the panel's journal configuration. The optional source
policy receives the application context. Return `resource.ErrForbidden`
to hide a source. The existing Access grant, scope, subject visibility
and journal policy also apply. The selector appears only when at least
two sources are visible. A direct link to a hidden or unknown key fails.
The first permitted source is the default. Use `AuditFilter.Database`
to pick a database and `AuditFilter.Source` to filter by event channel.
A page and its continuation cursor always refer to one database.

Run `flint:doctor` after applying the journal migrations through Laravel
on every tracked resource database. Diagnostics report the resource and
logical connection name. Ordinary CRUD without a journal needs no audit
tables. Disabling the log page leaves configured record history available.

## Group version inserts during bulk writes

The default journal appends each event immediately. After measuring your
workload, opt in on an individual resource whose callbacks can tolerate
deferred history within a transaction.

```go
options.History = flint.History[Product]().
    Fields("sku", "price").
    TrackActions().
    BatchVersions()
```

Imports, batch edits and fixed-value bulk updates collect projected entries
in the current transaction. Flint flushes a bounded group through
`Journal.AppendMany` and writes the final group before returning success.
The caller still owns the entire transaction. A failure in any group rolls
back the changes and journal together. Each changed record keeps its own
event, actor, revision and lifecycle. Header-only entries stay header-only.
The shared group ID links events for browsing. Receipts protect imports against replay.

Ordinary edits, reads and version restores keep their original behavior.
Leave batching off if hooks read earlier events or update the same subjects
through nested operations before a group is flushed. A hook must still use
the supplied transaction. No extra audit migration or background projector
is required. Measure your workload before enabling `BatchVersions()` on
high-throughput import or batch-edit tables.
