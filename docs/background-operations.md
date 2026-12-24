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
before calling `flint.Model`. The [export](actions-and-data.md) and
[import](actions-and-data.md) declarations keep their existing limits and policies.

```go
orders.Export = operations.Export[Order]().
    Fields("id", "status", "fulfillment", "total").
    Formats(excel.CSV, excel.XLSX).
    Authorize(canExportOrders).
    AllowQueue()

products.Import.AllowQueue() // Uses the existing import mapping and permissions.

modules := append(flint.StandardModules(), catalogModule,
    operations.Module(operations.Config{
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
  [channel guide](background-operations.md) to configure verified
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
op, err := panel.Operations().QueueExport(ctx, "demo-orders", operations.QueueExportRequest{
    IdempotencyKey: requestID,
    Request: operations.ExportRequest{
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
    operations.QueueImportPreviewRequest{IdempotencyKey: uploadID, Request: source})
```

Supply the same `operations.ImportRequest` as for a synchronous preview. Wait for
`ready` and call `Operations().ReadImportPreview(ctx, preview.ID)`. The result may still
need a mapping or corrections. To reuse the private source, queue a new
preview with a new key, `PreviewID: preview.ID` and just `Request.Mapping`.
This supersedes the previous confirmation.

Present the checked plan and obtain an explicit decision. Only after
acceptance and with `CanApply` true, submit the following command.

```go
apply, err := panel.Operations().QueueImportApply(ctx, preview.ID,
    operations.QueueImportApplyRequest{IdempotencyKey: decisionID, Confirmed: true})
```

The worker must start writing within **15 minutes** of the valid preview.
Time waiting in the queue and acquiring row locks counts. An expired or
changed plan requires a new preview and decision. Each application rechecks
the complete source, matching records, relationships and revisions under
the [existing transactional contract](actions-and-data.md#confirmation-and-retries).
Use `Operations().ReadImportReport(ctx, apply.ID)` to read the receipt for up to 24 hours
after commit, subject to current access and the private source being available.
Replaying a command or recovering a result never renews this deadline.

![Report for a confirmed product import in Vue](starter-operations-report-vue.png)

## Applying on another database

Use the [business connection and migrations](actions-and-data.md#use-a-business-database)
with the existing product fields, host authorization, scope and revision checks.

```go
products.Connection = catalogDB
products.History = history.For[Product]().Fields("sku", "price").TrackActions()
products.Import = operations.Import[Product]().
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

1. Apply the panel migrations and run `operations.ImportMigrations(prefix)` and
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


## Personal notification center

Use the bell for events that someone needs to revisit, such as a new review
or a failed integration. Use the SDK's `notify()` for temporary feedback.
Saving a form, showing a toast or completing a job creates no inbox entry
on its own. The application chooses the event, text and recipient.

### Install

Add the module to your [panel](custom-pages.md) and run `go run . migrate`
in the host application. Keep the same application and table prefix in
HTTP and worker processes.

```go
panel := flint.New(config,
    flint.Sidebar(), flint.Breadcrumbs(),
    inbox.Module(inbox.Options{
        ResolveReference: reviewLink,
    }),
    reviewsPage(), reviewDetailPage(),
)
```

Use `inbox.Module()` for the defaults. The embedded React and
Vue clients include the bell and `Flint/Notifications`. [Rebuild a custom
client](sdk.md#prepare-and-build) before enabling
the module. Startup checks its manifest. The migration creates the
prefixed `inbox` and `inbox_heads` tables. Removing the module removes its
routes, header control and delivery channel while retaining the saved rows.
Personal notifications are unavailable during role preview.

### Deliver an event

Use the **recipient's** verified context. Inside an admitted panel handler,
`r.Context()` identifies the current viewer. For another recipient, start
with the host's Laravel application context, verify the account on the
server, and bind it with `flint.WithPrincipal(app.Context(ctx), principal)`.
Never trust a submitted recipient or tenant ID. Direct delivery outside
HTTP requires a transport-independent admission policy, such as
`Config.Authorize` or independent accounts with Flint Access.

```go
msg := inbox.Message{
    IdempotencyKey: "review.created.478",
    Kind:           "review.created",
    Title:          "New review",
    Message:        "A review is waiting for moderation.",
    Destination:    "reviews",
    Reference:      "478",
}
if err := panel.Inbox().Notify(ctx, msg); err != nil {
    return err
}
```

Use plain text safe for this recipient to keep in history. The title is
required and limited to 255 UTF-8 bytes. The message may contain up to
16,384 bytes. Give each event a stable key of at most 255 bytes and a kind
such as `review.created`. Repeating the same event preserves its original
read state. Changing the content under the same key returns
`flint.ErrInboxConflict`.

Flint scopes the delivery key to the principal's namespace, subject and
optional application partition. The tables store a hash of this identity
and a message ID derived from that hash and the event key. If the same
account can switch organizations, set `NotificationCenterOptions.Scope`
to an [OperationScope](background-operations.md#identity-and-data-scope).
`Current` must return a trusted, nonempty partition. `Restore` must recheck
membership, restore that partition for the worker and preserve the Laravel
application and panel database. Choose stable keys across restarts.

`Inbox().Notify` uses the native [Laravel Go notification channel](https://laravel.com/go/docs/notifications)
named `flint.NotificationInbox`. On the panel database, pass the transaction
context to deliver atomically with a write. See the
[moderation handler](../examples/starter/web/testdata/consumer/reviews.go).
With a [separate resource connection](resource-forms.md#use-a-separate-database-for-ordinary-forms),
delivery and queueing inside the business write hook return
`resource.ErrForbidden`. Deliver after commit using the original panel
application context. Cross-database delivery guarantees belong to the host.
When using built-in Access inside a transaction, the panel reads the access
catalogue through that transaction. Pass the original panel connection to
the delivery methods and preserve it in custom scope adapters.

For deferred delivery, call `panel.Inbox().Queue(ctx, msg)` in place of
`Inbox().Notify`. Configure the host's Laravel queue, apply its migrations and run
`go run . queue:work` with the same module, policies and scope adapter. A
worker rechecks admission and the original partition before storing the
message. A request-only policy cannot authorize queued delivery.

### Link to authorized content

Omit both `Destination` and `Reference` for an informational entry. Use a
registered navigation ID such as `reviews` to open its authorized page.
To link to a particular record, also supply a reference and resolve it
on the server each time a list is requested. In this example `findReview`
loads only records in the viewer's current scope.

```go
func reviewLink(r *web.Request, destination, reference string) string {
    if destination != "reviews" || canModerate(r) != nil {
        return ""
    }
    row, err := findReview(r, reference)
    if err != nil {
        return ""
    }
    return flint.PanelURL(r, "/reviews/"+strconv.FormatInt(row.ID, 10))
}
```

Flint checks the registered destination first and accepts only a local
panel path from the resolver. An inaccessible destination or a missing
record leaves the historical text visible without a link. Authorize
direct visits independently. Keep sensitive record contents out of the
message because the recipient can retain it after losing record access.

### Read and refresh

Open the bell to load the latest five messages. Open **All notifications**
to browse `/notifications` under the configured panel base. Choose **All**
or **Unread**, page through the history, and mark one or all entries read.
Opening the bell leaves messages unread. **Mark all as read** applies through
the newest entry of the loaded list, including earlier pages. Arrivals
after that boundary stay unread even if the counter has already changed.

![Read and unread notifications on a phone in Vue](custom-inbox-mobile-vue.png)

The shared `notificationCenter` prop contains the unread count, polling
interval and panel URLs. The clients fetch history separately. They update
the count on visits, when opening the bell, on returning to a visible tab
and every 30 seconds while visible. Set `IntervalSeconds` to a pointer to
a value from 0 to 86400. Zero disables the timer.

Keep the query parameters on the supplied URLs. The server checks an
opaque inbox identifier when the client refreshes the count or requests a
list. After a change of account or organization in another tab, the next
request clears the stale lists and prompts the user to reload. Each request
still derives ownership from the authenticated principal and application scope.

```go
off := 0
center := inbox.Module(inbox.Options{IntervalSeconds: &off})
```

Call `refreshNotificationCenter()` from either SDK after a related action
or in your own subscription callback. It requests the current count and
preserves the open list's read boundary. No socket connection is required.

### Preferences and My operations

`Inbox().Notify` and `Inbox().Queue` explicitly select the inbox. To let an
administrator choose the channel, add `flint.NotificationInbox` to the
event's allowed channels in [notification preferences](background-operations.md).
In `VerifiedContacts`, obtain `panel.Inbox().Contact(ctx)` for the verified
recipient and include it under that key. Follow the resolved choice,
including a disabled event.

[My operations](background-operations.md) owns job state, downloads, actions
and its own unread status. To announce an important result, use
`OperationsConfig.Notify`. When the chosen channel is the inbox, return
`inbox.Message{IdempotencyKey: notice.IdempotencyKey, Kind: notice.Event,
Title: "Export ready", Destination: "flint.operations", Reference: notice.Operation.ID}.Messages(nil)`
from the message builder. In the resolver, check the current export policy
and `panel.Operations().Read(r.Context(), id)` before linking to
`flint.PanelURL(r, "/operations") + "#" + op.ID`. The
[integration test](../e2etest/background_notifications_test.go) demonstrates both
read states and revocation.


## Personal notification preferences

This optional module applies only to events a host opts in to for **Flint panel accounts**. It does not intercept Laravel calls, create a sender, install NotifyHub or Telegram, change mail templates, or affect notifications to other application users. Login, account recovery, MFA and proof of ownership of an email address are separate flows.

Install the [notification center](background-operations.md) to offer a persistent
panel inbox as a channel. Preferences and personal history can be enabled
independently.

### Install and choose defaults

Pass `inbox.Preferences(prefs)` alongside `flint.Settings()` to `flint.New`; include `profile.Module(...)` for the host account menu (independent sign-in adds its own profile). Without `inbox.Preferences(...)`, Flint adds no settings link, table, routes, or test button. Run the host's normal `go run . migrate` after opting in. SQLite, PostgreSQL and MySQL use the same migration; the installation's table prefix applies.

```go
prefs := inbox.PreferencesConfig{
    Kinds: []inbox.Kind{
        {ID: "report.ready", Title: "Report ready", Titles: map[string]string{"ru": "Отчёт готов"},
            Channels: []string{"mail", "telegram"}, Default: "telegram"},
        {ID: "invoice.issued", Title: "Invoice issued", Channels: []string{"mail"},
            Default: "mail", Required: true},
    },
    VerifiedContacts: contactsFor, // project function, see below
}
panel := flint.New(flint.Config{
    ClientFS:  flintreact.FS(),
    Authorize: policies.PanelPrincipal,
}, inbox.Preferences(prefs), flint.Settings(), profile.Module(profileOptions))
```

`contactsFor(ctx, principal)` returns `(map[string]inbox.Contact, error)`. Load **only** currently verified destinations for that exact account; omit a channel if the provider is not registered or there is no verified contact. Return an error if the lookup fails. The form never takes or displays an address or chat ID. Illustrative entries:

```go
// After checking ownership/verification in the host:
contacts["mail"] = inbox.Contact{Name: "mail", Value: mail.Addr(account.VerifiedEmail)}
contacts["telegram"] = inbox.Contact{Name: "telegram", Value: account.VerifiedChatID}
```

The map keys are **preferences**. `Name` is the registered Laravel channel; `Value` must match the route type that the channel declared. Laravel supplies `mail`; Telegram needs a host-installed native channel. To use the optional NotifyHub adapter for Telegram, use `Name: notifyhub.Name` and `Value: notifyhub.Route{TelegramChatID: ...}`, and build **only** the Telegram part of a `notifyhub.Message`. For native email use `mail.Message` or the host's mailable normally. A future SMS integration can add `sms` to selected events once the provider and verified route are configured. Do not send NotifyHub payloads to a Telegram driver of another type.

### Use a host-owned settings page

Set `NotificationPreferencesConfig.Headless: true` to keep preference storage and `Panel.Inbox().ResolvePreference` without the built-in routes, settings section, or test button. `Settings()` is not required; combining headless with `TelegramTest` is a configuration error. Migration names and existing choices are unchanged when switching between the two modes.

A host-owned form can call `panel.Inbox().SetPreference(ctx, id, choice)` with the verified **acting account** bound to the panel application context. The host must enforce its own browser authentication and CSRF; never copy a recipient identity from the form. Use `flint.NotificationDefault` to clear an override, `flint.NotificationOff` only for optional events, or an allowed logical channel with a verified contact. Changing a choice does not send a message. Send through Laravel as before.

### Send an ordinary event

1. Trusted application code selects the **recipient**, not necessarily the actor who triggered the event. Bind the verified recipient principal on the panel application's normal Laravel/database context. Never bind a recipient from a browser-supplied field unchecked. The direct resolver uses the panel's ordinary Go admission contract: configure `Config.Authorize` or `access.Module(...)`.
2. Resolve the event, construct **one** native payload appropriate to the resulting logical channel, then call the usual `notification.Send` or `notification.Queue`. There is no automatic fallback to a different person or channel and no global interception or rerouting.
3. Resolve anew before each new send/enqueue. A previously queued Laravel job already contains its route; changing a preference or revoking a contact does **not** rewrite that job.

```go
ctx = flint.WithPrincipal(ctx, trustedRecipient)
target, err := panel.Inbox().ResolvePreference(ctx, "report.ready")
if err != nil {
    return err // ErrNotificationKind, ErrNotificationNoRoute, admission or storage error
}
if target.Disabled {
    return nil // an optional event explicitly opted out
}
return notification.Queue(ctx, ReportReady{Channel: target.Channel}, target.Routes)
```

`ReportReady` implements `Messages(notification.Routes) (notification.Messages, error)`. Return `notification.Messages{Mail: yourMailable}` for native mail; for Telegram return `notification.Messages{Channels: []any{yourRegisteredTelegramPayload}}`. The framework selects the registered delivery implementation by payload type. Keep native channel name, payload and route type consistent; use Laravel's fakes to assert the intended dispatch. Replacing a Telegram integration changes the host binding/payload, not the preferences or event call sites.

### Send a background operation notice

**My operations** works with no mailer or Telegram provider. To send a separate
notice, register the events you want in `inbox.Preferences(...)` and provide
`OperationsConfig.Notify` when installing `BackgroundOperations`. The available
events are `export.ready`, `export.failed`, `import.preview.ready`,
`import.preview.failed`, `import.apply.ready` and `import.apply.failed`.
A ready preview may still contain validation errors. Applying changes requires
the owner's confirmation.

This example uses Laravel mail and the optional [NotifyHub Telegram
channel](../integrations/notifyhub/README.md). Install the channel on the worker, and have
`contactsFor` return a verified `mail.Address` for mail and a Telegram-only
`notifyhub.Route` under `notifyhub.Name` for Telegram. Set `siteOrigin` to the
trusted application origin without a trailing slash.

```go
prefs.Kinds = append(prefs.Kinds,
    inbox.Kind{ID: "export.ready", Title: "Export ready",
        Channels: []string{"mail", "telegram"}, Default: "mail"},
    inbox.Kind{ID: "export.failed", Title: "Export failed",
        Channels: []string{"mail", "telegram"}, Default: "mail"},
)
operations := operations.Module(operations.Config{
    Connection: "database", Disk: "local",
    Notify: func(_ context.Context, n operations.Notice) (notification.Messages, error) {
        subject := "Export ready"
        if n.Event == "export.failed" {
            subject = "Export failed"
        }
        text := subject + ". Open My operations at " + siteOrigin + n.URL
        switch n.Channel {
        case inbox.Mail:
            return notification.Messages{Mail: mail.Message{Subject: subject, Text: text}}, nil
        case inbox.Telegram:
            return notification.Messages{Channels: []any{notifyhub.Message{
                Event: n.Event, IdempotencyKey: n.IdempotencyKey,
                ExpiresAt: n.Operation.ExpiresAt, TelegramText: text,
            }}}, nil
        default:
            return notification.Messages{}, inbox.ErrNoRoute
        }
    },
})
```

Use `prefs` and `operations` in the same panel. Migrate the application and run
its normal `queue:work` command on the configured connection and queue. A terminal
operation records the delivery request in the same transaction. The queued job
carries only the operation ID. Before each attempt Flint restores the owner,
checks current access, resolves preferences and verified contacts again, then
calls `notification.Send` with one payload. Revocation or opting out stops
delivery. The link opens the panel, where downloading requires authorization.

The worker retries failed deliveries up to five attempts in total. Delivery
failure leaves the operation and its result intact. Forward the stable
`IdempotencyKey` to providers that support it. A crash after provider acceptance
can produce duplicate messages on channels such as ordinary SMTP.

Run `go test -count=1 ./e2etest -run '^TestOperationNotice'` to exercise a local
database queue, fake transports, changed preferences and revoked access.

### What a member sees

**Profile → Settings → Notifications** (or the Settings navigation): each event offers **Project default**, verified allowed channels, and **Off** for optional events. Save applies to that event and signed-in account only. Project default removes the stored override, so updated defaults apply without data rewrites. Two tabs changing different events do not overwrite each other; for the same event the last successful write wins. If an explicit channel becomes disallowed or a contact is revoked, resolution returns `ErrNotificationNoRoute` instead of silently picking another. An event changed from optional to required no longer honors an old Off selection. The database contains a principal key, event ID and selected channel only.

**Optional Telegram check.** Preferences work with any host-configured native channel; the bundled test adapter is intentionally narrower. Install the application's [NotifyHub channel](../integrations/notifyhub/README.md), set `TelegramTest: notifyhub.TelegramProbe{}`, and return a Telegram-only `notifyhub.Route{TelegramChatID: verifiedID}` for the signed-in account. Without both the registered channel and an exact verified Telegram-only route, the button is hidden (a mixed email/Telegram route is rejected, not converted). With no test adapter configured, even the test endpoint is absent.

Submitting calls the existing native `notification.Send` with fixed text and an internally generated idempotency key. Neither the browser nor the configuration supplies a test payload. The built-in adapter requires a nonempty acknowledgement from the actual NotifyHub transport before the form reports success; this is **not** confirmation that Telegram displayed the message. A host integrating another channel can explicitly implement `TelegramSelfTest` under the same single-destination, fixed-message, acknowledged-delivery contract. The Laravel rate limiter allows one attempt per minute per installation/account; configure a shared cache when running multiple replicas (an in-memory cache limits each process independently). The real starter does not enable this probe; the browser fixture uses a stub transport.

### Verify locally (no real messages)

- `go test -v -run TestNotificationPref ./e2etest` exercises denied/allowed choices, isolation, revoked contacts, required/optional policy, Laravel Send/Queue and throttled synthetic delivery.
- Set `FLINT_TEST_PREFS_POSTGRES_URL` / `FLINT_TEST_PREFS_MYSQL_URL` to **disposable** databases before running `go test -count=1 -v -run TestNotificationPreferenceStorage ./e2etest`. Absent external databases are explicitly skipped.
- With the starter's npm dependencies and Playwright Chromium installed, run `cd examples/starter && ./web/test-notification-preferences.sh` for the React and Vue profile flows. Neither starts a Telegram bot or a mail transport.

Notifications opens inside the Flint Inertia panel and submits the existing validated URL-encoded forms. Custom clients must include `Flint/Settings/Notifications`; rebuild with the current SDK. Headless usage requires no notification page.

#### Test native delivery without a provider

For a database-backed Laravel queue, register a migration with
`Run: queue.CreateTables`, migrate that database, and run a worker for the
same queue name the application dispatches to. Mounting Flint does not start
a worker for the host's business notifications. This is separate from the
independent admin login's security outbox.

See [the host integration test](../e2etest/native_communications_test.go) for an
application that mounts Flint at `/admin`, sends email through a host mailer
and queues a notification for email, SMS and a host-defined Telegram channel.
Run `go test -count=1 -v ./e2etest -run '^TestFlintLeavesNativeCommunicationsToTheHost$'`
to exercise the database queue and worker using temporary SQLite storage and
local test transports only. No NotifyHub registration or credentials are needed.


## Laravel Go services in Flint

### Invitation recovery

Run `flint:invitations:recover --isolated` to skip a second isolated run for the
same Flint table prefix. Use `--isolated=12` if automation needs a distinct
exit code for a skipped run. Laravel releases the lock on return and applies
its default one-hour expiry if the process dies.

For coordination across processes, use a shared lock store such as Redis or
the database cache with the same cache prefix. Memory locks are local to one
application instance. Plain invocations run independently. The scheduler
keeps its existing `WithoutOverlapping` guard. Invitation state and workflow
reconciliation still handle retries and late deliveries.
`TestInvitationRecoveryIsolation` exercises overlap and lock release.

### Resource queries and transactions

- A filtered `WithWhere` eager load keeps a parent visible when its related
  record is hidden. A host scope can explicitly require a matching record
  with `WithRequiredWhere`. `TestNativeRelationProjectionPreservesScopedPreload`
  covers both cases.
- In `TestResourceConnectionWrites`, the write hook captures a
  `db.TransactionObserver` from the business connection. The test reads its
  outcome after the request returns, including rollback on hook failure.
  Production callbacks that require a commit continue to use `db.AfterCommit`.

### Authentication and jobs

- Host login and logout already emit Laravel's typed authentication events.
  `TestIndependentAdminAndHostSessions` checks that independent administrator
  sign-in and sign-out leave those event counts unchanged.
- The administrator commands require an explicit email or a verified
  namespace and subject. A `console.Search` prompt would require an account
  directory that the host may never expose.
- Background operations can redispatch a job after an interrupted handoff.
  The database claim decides which worker can proceed. A queue uniqueness
  lock could suppress that recovery attempt, so these jobs keep their
  existing retry and claim logic.

### Integration audit

Initial audit baseline `1009a76b`, upgraded to Laravel Go `v0.5.0` for Flint `v1.0.0`
(including native `go.laravel.com/lang` JSON translations and `go.laravel.com/ai`
prompt/agent adapters while keeping the boundaries below). Plain module names in the first
column refer to `internal/modules/`. Full-stack E2E tests live under `e2etest/`; unit and contract tests remain in the root package. Code paths and test files are relative
to the repository root. The numbers in parentheses identify the stages
in the upgrade order below. Regression evidence includes the tests added
after the baseline.

| Module or source | Laravel service | Reason to keep the boundary or change | Regression evidence |
| --- | --- | --- | --- |
| Root `panel.go`, `internal/panelregistry`, `internal/panelweb` | packages, routing, web, Inertia | Compose enabled routes under one prefix and validate client pages before serving | module_test.go, panel_run_test.go, middleware_test.go |
| Root `auth_adapter.go`, `testdata/first-login/host` | auth guard, model, writer | Site owns staff admission and session. Use typed queries (2), native reset (3) and social identity (5) | make test-first-login, examples/starter/independent_login_test.go |
| access, `internal/rbacsql`, `internal/rbacredis` | transactions, Redis, event | Keep generation, owner protection and request snapshot across independent policy checks | e2etest/access_replica_test.go, e2etest/access_dormant_test.go |
| rolepreview | web, Inertia | Narrow one snapshot, never impersonate or dispatch arbitrary GETs | role_preview_boundary_test.go, e2etest/role_preview_test.go |
| adminauth, `internal/adminauth` | session, cookie, hash, crypt | Keep a separate principal, path-scoped session and versioned proofs (3–6). A reset keyed only by user ID could affect the other guard | internal/adminauth/reset_isolation_test.go, internal/adminauth/clock_test.go, e2etest/admin_mfa_browser_test.go |
| `internal/adminauth/verification.go`, `internal/modules/adminauth/verification.go` | mail, migrations, transactions | Bind confirmation to the current address and enforce the creation policy across account restoration and policy changes (4) | internal/adminauth/verification_test.go, e2etest/admin_account_recovery_test.go, e2etest/admin_trash_auth_test.go |
| `authhub`, `oidc`, `internal/modules/adminauth/sso.go` | database, encrypted state | Preserve provider proof, revalidation and multi-tab SSO (5) | e2etest/admin_sso_browser_test.go, e2etest/admin_sso_providers_test.go, make test-sso |
| `sociallogin`, `internal/modules/adminauth/social.go` | auth/social, session | Laravel manages OAuth state and PKCE. The site and panel separately check the trusted source, stable subject and MFA (5) | sociallogin/login_test.go, e2etest/admin_social_test.go, examples/starter/bootstrap/independent_test.go, make test-first-login |
| `internal/invitations`, `workflows/admininvite` | queue, schedule, workflow | The transaction accepting a live invitation decides membership and address proof (4). A wake cannot grant access | e2etest/admin_invitations_test.go, e2etest/admin_invitation_resend_test.go |
| profile, staffprofiles | web, event, date | Keep identity-specific editable fields and denylist | e2etest/admin_profile_editor_test.go, e2etest/staff_profiles_access_test.go |
| settings, modelfields | Inertia | Present only configured sections and model metadata | e2etest/settings_test.go, e2etest/model_fields_test.go |
| dashboard, sidebar, breadcrumbs, version | web, Inertia | Resolve permitted widgets, badges and return paths on the server and display the installed version | e2etest/dashboard_widgets_test.go, navigation_badges_test.go, page_navigation_test.go, internal/buildversion/version_test.go, module_test.go |
| search | routing, model | Preserve record policy and apply the resource list scope to recent records | [Navigation and policy](../internal/modules/search/record_navigation_test.go), [recent records](../examples/starter/record_navigation_test.go) |
| personaltheme, locale, projectappearance, workspace | db, schema | Keep per-principal settings separate from project appearance across opt-out and reactivation | examples/starter/modules_test.go, locale_options_test.go, examples/starter/appearance_test.go, e2etest/workspace_test.go |
| crud, `internal/laravelmodel`, `resource`, `form` | model, validation, storage, event | Keep scopes, live rules on the business connection, row authorization and after-commit events (6) | e2etest/resource_connection_test.go, internal/modules/crud/precognition_test.go, e2etest/events_test.go, internal/laravelmodel |
| `datagrid`, `datagrid/laravel`, standalone forms | optional model source, pagination | Preserve independent renderers and host submission | datagrid/laravel, standalone_test.go, make test-datagrid |
| auditlog, `internal/history` | db, transactions | Combine authorized audit sources and preserve versioned snapshots | e2etest/audit_sources_test.go, e2etest/resource_connection_history_test.go |
| operations, `internal/importing`, `internal/exporting` | queue, private disk, crypt, notification | Keep attempt fence, writer claim and fresh policy on retries (6) | e2etest/background_restart_test.go, e2etest/background_import_restart_test.go, e2etest/background_access_test.go |
| inbox, notifprefs, `notifyhub` | notification, mail, rate | Resolve personal channel choices independently of transports | e2etest/inbox_test.go, e2etest/notification_preferences_test.go, notifyhub |
| `authmail`, `otp` | mail, crypt, schema | Transport and challenge ownership remain independent of the site guard | e2etest/auth_mail_laravel_test.go, otp |
| monitor, workflowmonitor | queue, workflow journal | Read counts without run bodies, hide aggregate under opaque policy (6) | e2etest/queue_monitor_test.go, e2etest/workflow_summary_test.go |
| mcp, `integrations/mcp` | console, web, crypt, rate | Filter tools, bind keys and require explicit proposal approval | e2etest/mcp_remote_policy_test.go, e2etest/mcp_proposal_test.go |
| `integrations/analytics` | schedule, queue, cache, crypt, date | Separate GA4 grants from login. Use the same application clock and site time zone on the connection and report pages (6) | [TestConnectionSharesReportClock](../integrations/analytics/connections_internal_test.go) in `make test`, browser flows in `make test-analytics` |
| `integrations/gouploads`, `integrations/mediaresizer` | storage, schema, HTTP services | Resumable spool and processor remain optional. Check resource and field again at completion | integrations/gouploads/module_test.go, integrations/mediaresizer/processor_test.go, make test-starter-video |
| `realtime`, `internal/modules/adminauth/realtime.go` | broadcast, routing | Recheck the session and linked identity outside the page handler (4–5) | e2etest/admin_realtime_test.go, e2etest/admin_social_test.go, e2etest/realtime_access_test.go |
| `inspector`, `telemetry`, `locks`, `internal/featuregate` | db, queue, Redis, feature | Keep redaction, optional tracing, lease ownership and rollout policy | e2etest/inspector_test.go, telemetry, locks, e2etest/feature_flags_test.go |
| `internal/commands`, `internal/modules/adminauth/bootstrap.go` | console, migrations | Host verifies explicit bootstrap targets. Independent creation records the active requirement (4) | panel_commands_test.go, e2etest/admin_bootstrap_test.go, internal/rbacsql/admin_setup_test.go, make test-first-login |

#### Upgrade order and state transitions

1. High priority (2–3). Add flags to the site's User alongside its columns.
   A revoked employee must fail on the next request. Keep recovery stores
   separate. A new email code supersedes the old one. A queued reset
   keeps its proof across retries. A failed write rolls back consumption
   and concurrent code and link submissions have one winner.
2. High priority (4). Apply additive migrations in the default off mode.
   Upgrade every account writer before enabling verification. Existing
   accounts keep their unverified status. Record the creation requirement
   separately. Only a successful proof for the current address, a confirmed
   replacement or acceptance of its invitation verifies it. Restore and
   mode changes preserve the recorded state.
3. High priority (5), after (4). Explicitly register social providers.
   Bind a stable subject to a trusted source after reauthentication. A new
   attempt replaces the previous one for that provider. Cancellation,
   stale state, missing proof and revoked links cannot confer access.
   Keep existing SSO routes and bindings.
4. Compatibility (6). Exercise retry, commit and visibility boundaries
   before changing code. A rehash must compare the original credentials
   and active version. Align proof expiry and reporting with the application
   clock. No queue payload, table rename or bulk password rewrite is needed.

For opt-out, restart against the same tables without the module. Check
direct routes and worker admission, then enable again and read the saved
state. See TestInboxRestartAndDisable, TestOperationWorkersRejectDisabledModule,
TestNotificationPreferencesDisabled and the removed-resource phase of
`make test-first-login`. Removing a module never runs a down migration.
