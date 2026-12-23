# Background exports and imports

Use **My operations** to follow a job, reopen an import preview, review the
result of a confirmed import or download a private export. Closing the tab
leaves accepted commands in the database. Both embedded clients display an
unread count and poll while jobs are active. Hidden tabs pause polling.
Use **Remove from history** on a finished operation to hide it from your list.
This does not cancel work, undo an import, delete a result, or extend its
retention. Existing installations must apply the migration before serving the
updated operations page.

In the [starter](../examples/starter/README.md), run the application migrations,
start the web process, then run `go run . queue:work` in a second terminal
with the same settings. Open **Demo orders → Export** and queue a CSV or XLSX,
or choose **Preview in background** before selecting a file in **Demo products**.
The starter uses `FLINT_BACKGROUND_OPERATIONS=auto` for its editable catalogue
and database queue. Set it to `false` to keep only synchronous operations.

![Two completed order exports in My operations in React](starter-operations-react.png)

## Add to a Laravel Go application

Declare the module once. Add `AllowQueue()` to the relevant resource declarations
before calling `flint.Model`. The [export](resource-export.md) and
[import](resource-import.md) declarations keep their existing limits and policies.

```go
orders.Export = flint.Export[Order]().
    Fields("id", "status", "fulfillment", "total").
    Formats(excel.CSV, excel.XLSX).
    Authorize(canExportOrders).
    AllowQueue()

products.Import.AllowQueue() // Uses the existing import mapping and permissions.

modules := append(flint.StandardModules(), catalogModule,
    flint.BackgroundOperations(flint.OperationsConfig{
        Connection: "database",
        Disk:       "local",
        Retention:  24 * time.Hour,
    }),
)
panel := flint.New(config, modules...)
options.Packages = append(options.Packages, panel)
```

Here `catalogModule` registers the resulting models. An application using
`flint.CRUD(...)` directly can add the same operations module to its own
module list. A writable import additionally needs `AllowApply()`, history,
a revision column and a journal on the resource writer. When the panel
and resource share a writer pool, the operation, receipt, journal and
requested delivery commit together. For a [different writer](#applying-on-another-database)
Flint publishes the result after the catalogue transaction commits.

- Install the application's Laravel queue tables and run the normal migration
  command. Flint registers its own prefixed tables for operations, private
  objects and external delivery. The module reserves the path `/operations`
  under the panel base. Rebuild custom clients with the SDK containing
  `Flint/Operations`.
- Configure the same application key, table prefix, module, resources, queue
  and private disk in all processes. The optional `Queue` field selects a
  named queue. Run a matching [Laravel worker](https://github.com/laravel/go-framework/blob/v0.5.0/docs/queues.md#running-the-worker).
  The module rejects the synchronous and discard drivers.
- Share the private disk across processes. The local disk in the Dokploy
  example mounts `storage/app/private/flint-operations` into both containers.
  A host using object storage must enforce private bucket access. Disks with
  a public file URL configured on S3 or Laravel Cloud are rejected. Keep the
  original disk and key available until all outstanding results expire.
- Personal notifications work with no provider. Follow the
  [channel guide](notification-preferences.md) to configure verified
  delivery through Laravel Notifications. A channel failure only retries
  delivery.

## Identity and data scope

Use independent Flint accounts with Access or a verified host principal
with a transport-independent admission policy. For host identities validate the active
account in `Config.Authorize`. A queued command never extends a session.
Role preview cannot launch jobs or open private results.

When the application selects an organization outside the identity, implement
`OperationsConfig.Scope`. Its `Current(ctx, principal)` returns the trusted
nonempty partition key for the current request. Its
`Restore(ctx, principal, partition)` verifies current membership on the
primary database and returns the application context with the original
partition bound for the host's policies and queries. Both methods return
errors when the partition cannot be established. A host using multiple
partitions must configure this adapter even when local record IDs overlap.
The adapter must preserve the panel database and application context.
It cannot authorize an otherwise forbidden resource or replace an export's
exact resource scope.

For CLI commands, bind the verified principal and host context explicitly.
Keep one command key across retries of the same user action.

```go
ctx = flint.WithPrincipal(app.Context(ctx), principal)
op, err := panel.Operations().QueueExport(ctx, "demo-orders", flint.QueueExportRequest{
    IdempotencyKey: requestID,
    Request: flint.ExportRequest{
        Format:    excel.XLSX,
        RecordIDs: []string{"17", "42"},
        Fields:    []string{"total", "status", "id"},
    },
})
if err != nil {
    return err
}
```

Pass `op.ID` to `Operations().Read`. Use `Operations().List(ctx, flint.OperationQuery{})`
to read the newest 25 operations and `After: page.Next` for the next page.
The maximum page size is 100. Call `Operations().MarkRead` to acknowledge a result.
The states are `queued`, `running`, `ready`, `failed` and `expired`.
`Processed` counts work in the current attempt. A nil `Total` means that
the total is unknown. A selected export can finish with fewer rows than
requested. `Skipped` gives the difference without identifying hidden rows.

Call `Operations().OpenExport(ctx, op.ID)` to retrieve a ready export and close the returned
stream after copying it. Closing the stream permits subsequent downloads.
The file reflects the writer query at execution time. Each open rechecks
permissions, scope, ordered row IDs and projected values, even when the ID
column was omitted. This costs a second query and a file integrity check.
If the projection changed, `ErrExportStale` requires a fresh export. A failed
or expired operation never releases bytes.

### Revoke export access with an open list

With the built-in Access store, revoking the export grant can leave an
export button visible on a page opened earlier. A new queued export from
that page and a second download of an existing file both return HTTP 403.
A pending job fails with `forbidden` before it processes a row. These checks
use the current grant even while an application instance is waiting for
the role change notification. A list-only grant still permits the list.

## Preview and confirm an import

```go
preview, err := panel.Operations().QueueImportPreview(ctx, "demo-products",
    flint.QueueImportPreviewRequest{IdempotencyKey: uploadID, Request: source})
```

Supply the same `flint.ImportRequest` as for a synchronous preview. Wait for
`ready` and call `Operations().ReadImportPreview(ctx, preview.ID)`. The result may still
need a mapping or corrections. To reuse the private source, queue a new
preview with a new key, `PreviewID: preview.ID` and just `Request.Mapping`.
This supersedes the previous confirmation.

Present the checked plan and obtain an explicit decision. Only after
acceptance and with `CanApply` true, submit the following command.

```go
apply, err := panel.Operations().QueueImportApply(ctx, preview.ID,
    flint.QueueImportApplyRequest{IdempotencyKey: decisionID, Confirmed: true})
```

The worker must start writing within **15 minutes** of the valid preview.
Time waiting in the queue and acquiring row locks counts. An expired or
changed plan requires a new preview and decision. Each application rechecks
the complete source, matching records, relationships and revisions under
the [existing transactional contract](resource-import.md#confirmation-and-retries).
Use `Operations().ReadImportReport(ctx, apply.ID)` to read the receipt for up to 24 hours
after commit, subject to current access and the private source being available.
Replaying a command or recovering a result never renews this deadline.

![Report for a confirmed product import in Vue](starter-operations-report-vue.png)

## Applying on another database

Use the [business connection and migrations](resource-import.md#use-a-business-database)
with the existing product fields, host authorization, scope and revision checks.

```go
products.Connection = catalogDB
products.History = flint.History[Product]().Fields("sku", "price").TrackActions()
products.Import = flint.Import[Product]().
    Fields("sku", "price").MatchBy("sku").Unique("sku").
    AllowCreate().AllowUpdate().AllowApply().AllowQueue().
    Authorize(canImportProducts)
```

The model connection selects the data store. `OperationsConfig.Connection`
selects the Laravel queue. An explicit connection to the panel pool still
uses one transaction. With separate pools the worker follows these steps.

1. Reserve a single successor for the preview and persist its opaque link
   to the original store in the panel. Only the operation ID enters Laravel's queue.
2. Serialize each attempt on that store's execution row. Restore the current
   actor and partition before any new import. Recheck the signed input, plan,
   permissions, relationships and revisions. Commit all changed rows, audit,
   versions, receipt and execution outcome in one catalogue transaction.
3. Publish that outcome and schedule authorized notification delivery in a
   separate panel transaction. Only the current lease can publish. Acknowledge
   publication on the original writer. Workers retry lost acknowledgements.

An interrupted worker checks the outcome before reading the private file or
consuming a write attempt. A final refusal must acquire the same lock as the
writer. If the writer already committed, that decision wins. A timeout alone
cannot establish a rollback. Make external effects in application callbacks
idempotent or persist a delivery request in the business transaction.

| Status and code | Meaning |
| --- | --- |
| `running` with `reconciling` | Wait for automatic recovery. Do not submit a second file. |
| `ready` with `applied_report_unavailable` | Changes committed. The report source is missing or invalid. |
| `expired` with `applied_report_expired` | Changes committed. The original report deadline passed. |

The worker and the HTTP report endpoint verify the same host partition.
An unresolved or conflicting partition denies access. When an authorized
reader discovers a missing or damaged source after publication, the endpoint
returns HTTP 410. Closing the dialog refreshes the list and removes the report
link. A temporary storage outage leaves the report available for retry.

[Desktop in React](starter-import-outcomes-react.png) · [Phone in Vue](starter-import-outcomes-mobile-vue.png)

The technical outcome holds no source, record IDs or confirmation proof.
It survives receipt expiry and is eligible for pruning seven days after
acknowledgement. The panel retains the technical link until acknowledgement.
An unavailable or changed business store pauses reconciliation. Restore the
original connection and installation identity before retrying. Never point
unresolved commands at a replacement catalogue.

### Deployment order

1. Apply the panel migrations and run `flint.ImportMigrations(prefix)` and
   journal migrations on each catalogue. Retain the original table prefix.
2. Upgrade the web process, SDK clients and **all workers** before enabling
   queued writes on a separate pool. Restart workers. Run `flint:doctor --json`
   to check local and business schemas and look for old pending results.
3. Enable the combination on one resource first. To roll back, stop accepting
   new submissions while compatible workers drain and acknowledge existing
   ones. Keep the original registration, keys, storage and connections available.

## Recovery and retention

The application persists the command before handing its ID to Laravel. An
identical retry returns its original ID. Reusing a key with different input
returns `ErrOperationConflict`. Send an `Idempotency-Key` header and the normal
CSRF credentials for browser submissions. The embedded clients use the
server-provided URLs and expect HTTP 202. Do not send account or disk names.

Each worker runs bounded maintenance on startup and every minute. Database
claims coordinate concurrent workers. Interrupted jobs can restart from the
beginning with a new attempt and a separate temporary object. The current
attempt alone can publish a result. A transient error permits up to three
execution attempts. Reconciliation retries have a separate capped backoff. The audit records the final export outcome once when a
journal is installed.

Keep the worker's temporary directory private. On Unix the export scratch
file is unlinked before writing, so a terminated worker releases it on exit.
On Windows configure temporary directory cleanup for interrupted processes.

Exports and preview results expire after 24 hours by default, independently
of physical cleanup. Summaries and command keys remain for seven days or the
configured result lifetime, whichever is longer. A worker also prunes expired
import receipts in batches, even when no new files are imported.

A stopped worker delays physical cleanup and recovery. After restart, monitor
the queue, application logs and storage capacity. Disabling the module removes
access and stops maintenance without dropping its tables. Drain pending work
and allow private objects to be cleaned up before permanently removing the module.
