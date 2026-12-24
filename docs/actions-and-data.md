# Actions, batch editing, import, export and history


This chapter covers: [Resource actions](#record-actions), [Command editor](#confirm-a-server-command), [Batch edit](#batch-editing-batchedit), [Resource import](#preview-and-apply-a-csv-or-xlsx-import), [Resource export](#export-a-resource-to-csv-or-xlsx), [Resource history](#record-history-and-audit-log).


## Record actions

Give staff a named operation on a saved record, such as confirming an order
or archiving a post. The same Go declaration serves the row menu and the
record viewer in React and Vue. Add `AllowBulk()` to offer it on a selection.

The [starter order actions](../examples/starter/bootstrap/order_actions.go)
show the full lifecycle. Run the pending starter migrations to add the
status and cancellation fields. Existing orders start as drafts. The
embedded clients include the controls. If you maintain a custom client,
rebuild it with the updated Flint SDK.

### Add an action

Use a model with an integer revision column and the native Laravel Go
writer. In this example the application supplies `Scope` and
`Authorize` on `res`, along with a `canPublish` policy that accepts
`(context.Context, Article)` and returns an error.

```go
res := flint.Resource[Article]{
    Key:         "articles",
    Title:       "Articles",
    Concurrency: flint.Concurrency{RevisionColumn: "revision"},
    Fields: []flint.Field{
        fields.Text("title", "Title", fields.Editable()),
        fields.Text("status", "Status"),
    },
    Scope:     scopeArticles,
    Authorize: authorizeArticles,
    Actions: []flint.RecordAction[Article]{
        flint.Action[Article]("publish", "Publish").
            Icon("check").Confirm("Publish the selected articles?").
            Authorize(canPublish).
            Available(func(_ context.Context, article Article) string {
                if article.Status != "draft" {
                    return "Only drafts can be published."
                }
                return ""
            }).
            Writes("status").AllowBulk().
            Handle(func(context.Context, Article) (map[string]any, error) {
                return map[string]any{"status": "published"}, nil
            }),
    },
}
articles := flint.Model(res)
```

`Writes` lists **public field keys** the handler may change. Here the status
is read-only in ordinary forms. The browser supplies the expected revision
and any action inputs. The handler computes the changes on the server.

- `Authorize` is required. Return `resource.ErrForbidden` to hide an action
  and deny a direct call. Resource visibility, update permission and the
  host policy still apply. Role preview is read-only.
- `Permission("orders.cancel")` adds a separate [role permission](access.md).
  Flint registers the key. This option requires `AccessConfig`.
- `Available` returns a public reason to disable an authorized action.
  Return an empty string to enable it. Keep this check inexpensive. It runs
  when rendering the list and again under the write lock.
- Set `flint.Resource[T].AuthorizeEdit` to further restrict ordinary updates
  and existing row or bulk updates. This lets staff process a confirmed
  order while keeping the order editor locked. Check deletion separately
  in the resource's `Authorize` policy.

Use `fields.Badges` to display a translated state with a tone. See the
[text statuses on orders](../examples/starter/bootstrap/orders.go) and
[boolean values on categories](datagrid-advanced.md#filter-a-boolean-field).
Unrecognized text values appear as plain text.

#### Keep one command in the row

Add `.Primary()` to one action builder to offer
the command directly in each authorized row. For example, the
[posts tutorial](posts-tutorial.md#publish-a-draft) can register
`flint.CRUD(posts(publishPost().Primary()))`. Other commands stay in
**Row actions**. With a confirmation, publishing takes two steps instead
of three. The same POST still needs the displayed revision and the current
permission. Giving two commands primary placement fails registration.

Leave the call out to keep the original menu. Rebuild a custom client with
the matching SDK to use this placement. Older clients keep the menu action.

### Request input

Use a separate struct for the action form. Inputs are writable by default.
The following action assumes the resource declares the scalar output
fields and the host supplies `canCancel` and `cancelAvailability`.

```go
type CancelInput struct {
    Reason  string
    Comment string
}

other := resource.Equal("reason", "other")
cancel := flint.FormAction[Order, CancelInput]("cancel", "Cancel order").
    Danger().Confirm("Cancel the selected orders?").
    Permission("orders.cancel").Authorize(canCancel).Available(cancelAvailability).
    Fields(
        fields.Select("reason", "Reason", []resource.Choice{
            {Value: "customer", Label: "Customer request"},
            {Value: "other", Label: "Other"},
        }, fields.Required()),
        fields.Textarea("comment", "Comment"),
    ).
    Rules(map[string]resource.FieldRules{
        "comment": {VisibleWhen: other, RequiredWhen: other},
    }).
    Writes("status", "cancel_reason", "cancel_comment").AllowBulk().
    Handle(func(_ context.Context, _ Order, in CancelInput) (map[string]any, error) {
        patch := map[string]any{"status": "cancelled", "cancel_reason": in.Reason}
        if in.Reason == "other" {
            patch["cancel_comment"] = in.Comment
        }
        return patch, nil
    })
res.Actions = append(res.Actions, cancel)
```

Use text, textarea, integer, decimal, float, date, datetime, color, Boolean,
tags, key-value, JSON repeater, static select, multiselect, async choice
(`.ChoiceLoader(field, fn)` on the action builder) and inline file
(`fields.ActionFile(key, label, maxBytes, mediaTypes, options...)` decoded
into `flint.ActionFileValue`) controls in action modals.
The same [conditional rules](resource-forms.md) run on the client and the
server. Hidden or inactive input is omitted and rejected if submitted
directly. A handler can return a `*resource.ValidationError` keyed by input
or `_form`. Use `flint.ActionLocale(ctx)` in the handler to localize domain
errors. A validation failure keeps the dialog and entered values open.

### Side-effect actions (`.Effect`)

When an action sends email, generates a PDF download, redirects to another
panel screen, or queues background work without mutating scalar columns of the
model, declare it with `flint.EffectAction[T]` or `flint.FormEffectAction[T, Input]`
(or chain `.Effect(...)` on an action builder):

```go
type SendReceiptInput struct {
    Recipient string
    DueDate   string
}

sendReceipt := flint.FormEffectAction[Order, SendReceiptInput]("send-receipt", "Send receipt").
    Authorize(canSendReceipt).
    Fields(
        fields.Text("recipient", "Recipient email", fields.Required()),
        fields.Date("due_date", "Due date"),
    ).
    Effect(func(ctx context.Context, order Order, in SendReceiptInput) (flint.ActionEffect, error) {
        pdf, err := invoices.RenderPDF(ctx, order, in.DueDate)
        if err != nil {
            return flint.ActionEffect{}, err
        }
        return flint.ActionEffect{
            Download: &flint.ActionDownload{
                Filename:    fmt.Sprintf("order-%d.pdf", order.ID),
                ContentType: "application/pdf",
                Data:        pdf,
            },
        }, nil
    })
```

`flint.ActionEffect` supports four explicit, browser-safe results: `Notice`
(toast notification), `RedirectURL` (validated local panel/host path only),
`Download` (inline bytes or safe download URL), and `OperationID` (queued
background job ID). Security invariants for `.Effect(...)`:

- **Blocked in `RolePreview`:** effect actions are omitted from read-only
  role preview descriptors and rejected with HTTP 403 on direct POST.
- **Dry-run isolation in MCP:** effect actions carry `SideEffectOnly: true`;
  MCP never invokes the effect callback during proposal preview and executes it
  only after explicit human approval under a fresh revision check.

Localize actions with `Labels`, prompts with `ConfirmLabels`, state reasons
with `DisabledLabels` and static options with `ChoiceLabels`. The
[starter](../examples/starter/bootstrap/order_actions.go) uses all four.

![A shared cancellation form on a phone in Vue](starter-order-cancel-vue.png)

### Apply one action to a selection

Select up to 100 rows on the current page. The confirmation shows how many
qualify, lists the affected IDs and lets staff expand the reasons for
skipped records they can see. If seven of ten qualify, the client submits exactly those seven IDs
and revisions with one shared form. The server locks the selection in a
consistent order, checks it before running handlers and verifies each record
again before writing. A stale revision, failed check, invalid change or
failed write hook rolls back the whole submitted set. Refreshing the data
after a conflict never resubmits the action.

![Seven of ten selected orders can be confirmed in React](starter-order-actions-react.png)

After a write or a conflict, Flint refreshes the list and any open record
that remains visible. When the revision changes, the viewer reloads its
items so staff can review the current order before confirming it again.
Load-more lists support single-record commands and restart at the first
batch after a refresh. Bulk actions require page selection.

### Use an action on a custom page

Register `Action` or `FormAction` on the resource once. On each page load and
refresh, pass the displayed IDs and revisions to `flint.DescribeAction`. Here
`loadVisibleTickets` applies the host's filters and returns the visible rows
with their corresponding `[]resource.RevisionedID`. The [working example](../examples/starter/web/testdata/consumer/action_desks.go)
uses `flint.From(r).Records().List` to load the page.

```go
func ticketDeskData(r *web.Request) (any, error) {
    rows, refs, err := loadVisibleTickets(r)
    if err != nil {
        return nil, err
    }
    move, err := flint.DescribeAction(r, "tickets", "move", refs)
    if err != nil {
        return nil, err
    }
    return map[string]any{"rows": rows, "move": move}, nil
}
```

Use this loader in an authorized [Flint page](custom-pages.md) and its
read endpoint. Keep both behind the panel's request checks. The page
controls what it displays. The descriptor describes only the action.

- Supply up to 100 unique IDs and their nonnegative integer revisions as
  strings. Flint looks up the page in one scoped query, preserves the input
  order and checks list access, update rights and the action policy.
  `AuthorizeEdit` still governs ordinary edits separately.
- Hidden rows are omitted. An authorized but unavailable row can carry a
  translated reason. A stale row keeps the submitted revision and has no
  action URL. A nil descriptor without an error hides the button, including
  in role preview. Propagate errors from the loader.
- The descriptor contains the action metadata, allowed targets and
  server-generated URLs. The button uses the existing POST routes. The
  server authorizes and checks every submitted row again inside the write
  transaction. The client fixes the set the operator reviewed. The server
  relies on its own access checks.

Both SDKs export `RecordActionButton`, `ActionDescriptor` and `ActionRefreshReason`.
Pass either `recordId` for one row or `selectedIds` for an action with
`AllowBulk()`. Keep the component mounted while refreshing the table.

```tsx
import { RecordActionButton } from '@assurrussa/flint-react'

<RecordActionButton action={data.move} selectedIds={selectedIds}
  onRefresh={refreshPage} />
```

```vue
<script setup lang="ts">
import { RecordActionButton } from '@assurrussa/flint-vue'
</script>

<template>
  <RecordActionButton :action="data.move" :selected-ids="selectedIds"
    :on-refresh="refreshPage" />
</template>
```

The callback has this signature in both clients.

```ts
type RefreshPage = (reason: ActionRefreshReason) => Promise<ActionDescriptor | null>
```

Reload the current filtered, sorted page in place. Replace the table data
and descriptor with the new response objects. Return the fresh descriptor,
or `null` if the action disappeared. A rejected form is discarded. If a new
read still allows the action, the user can open a new form and choose a
different destination.
Reject the promise if reading failed. Clear the selection on `success`.
For `conflict`, `denied`, `unknown` and `stale`, keep only selected IDs still
on the page. Pass `focusFallback` to return a stable focus target such as
the page checkbox when the trigger disappears. See the complete
[React](../examples/starter/web/testdata/consumer/ActionDesk.tsx) and
[Vue](../examples/starter/web/testdata/consumer/ActionDesk.vue) implementations.

| Response | What the operator can do |
| --- | --- |
| `422` | Correct the highlighted field without losing the draft. |
| `409` | Review refreshed IDs and retained input. Only previously submitted IDs can be confirmed again. |
| `403` or `404` | Reload permissions and rows. The rejected submission is closed. |
| Unconfirmed result | Check the table before starting another action. |
| Write succeeded but refresh failed | Retry the read alone. |

The independent consumer supplies TicketDesk for moving tickets and
OrderDesk for the starter's existing `demo-orders.cancel` action. Run
`make test-browser-action-forms` on SQLite or
`make test-browser-action-forms-sql` with [disposable databases](../examples/starter/README.md#run-the-checks).

![Reviewing three eligible tickets and two skipped tickets in React](starter-actions-react.png)

![Cancelling a single order with a conditional comment in Vue](starter-actions-vue.png)

### Call an action from Go

Use the application context with the authenticated principal. Supply the
revision from the operation the user reviewed. `Confirmed` acknowledges a
prompt and is required for bulk, destructive and explicitly confirmed
actions. Authorization runs independently.

```go
func publish(ctx context.Context, panel *flint.Panel, id, revision string) (resource.ActionOutcome, error) {
    return panel.Records().RunAction(ctx, "articles", id, "publish",
        resource.ActionCommand{Revision: revision, Confirmed: true})
}

func cancelDuplicates(ctx context.Context, panel *flint.Panel, records []resource.RevisionedID) (resource.ActionOutcome, error) {
    return panel.Records().RunBulkAction(ctx, "demo-orders", "cancel",
        resource.BulkActionCommand{
            Records:   records,
            Values:    map[string]any{"reason": "other", "comment": "Duplicate orders"},
            Confirmed: true,
        })
}
```

Check each error before using its result. `ActionOutcome.Changed` counts
writes. `Records` identifies the processed rows and their visible revisions.
An unchanged record keeps its revision and skips the write hook. Handle
`resource.ErrActionUnavailable` for a state change, `*resource.ConflictError`
for stale data and `resource.ErrForbidden` for a policy denial.

### Transaction and limits

Keep handlers free of external side effects. Flint validates the candidate
with `ValidateUpdate`, writes changed fields through the model and runs
`AfterWrite` in the transaction. An enclosing application transaction still
controls the final commit. With scoped access, Flint checks an additional
action permission against the proposed destination and the stored row,
including any move made by the write hook. The starter checks product availability when
confirming an order. Processing and cancellation leave stored line items,
unit prices and totals intact.

Actions can write direct scalar fields. The compiler rejects custom update
writers, ambiguous aliases, service columns, relationship bindings,
uploads and fields involved in conditional or reactive computation.
Use [reactive forms](reactive-and-precognition.md) to edit dependent values and
repeaters. Existing `BulkUpdates` remain available. Each action key must be unique within
the resource.

From the repository root, run `make test-browser-actions` for the
[React and Vue order scenarios](../examples/starter/web/tests/actions.spec.js).

### Add an action to the list heading

Use `flint.Resource[T].TitleAction` for a local link or an explanation next to
the list title. Flint evaluates the callback after authorizing the list and
validating its query. It does not run in role preview, during export or when
a Go caller reads rows. The callback must check access to any custom
destination. The destination must authorize each request independently.
The callback receives the same effective filter values as `ListScope`.
For resources with soft deletion, use `list.Trashed` to distinguish the
trash view. Flint omits the reserved `deleted` key from both filter maps.

```go
res.TitleAction = func(ctx context.Context, list resource.ListContext) (resource.ListTitleAction, error) {
    if list.CreateURL == "" || list.Filters["post"] == "" {
        return resource.ListTitleAction{}, nil
    }
    return resource.ListTitleAction{
        Label: "Attach file", Labels: map[string]string{"ru": "Прикрепить файл"},
        URL: list.CreateURL,
    }, nil
}
```

The zero value preserves the standard header. A label without a URL replaces
the button with a hint. Use `list.CreateURL` to retain the authorized create
link with its current filters, order and pagination. For another panel page
build a site-relative link with `flint.PanelURLFromContext`. The
[Starter attachment resource](../examples/starter/bootstrap/message_attachments.go)
also checks that its parent post is active.


## Confirm a server command

Use `useCommandEditor` for an action whose consequences must be shown
before the user approves them. For independent editable fields, see
[section drafts](resource-forms.md#independent-drafts-on-a-custom-page).

In React and Vue, the host provides two handlers. Here `api` is the
application’s own transport. Each method returns `{ status, data }`.

```ts
const command = useCommandEditor({ quantity: 1 }, {
  preview: ({ values, signal }) => api.preview(values, signal),
  apply: ({ values, version, requestId, signal }) =>
    api.apply({ values, version, requestId }, signal),
})
```

1. Update inputs with `command.setValue('quantity', 2)`. Call
   `command.preview()` on user request. Preview must have no side effects.
   A 2xx response must include a nonempty text `summary` and opaque string
   `version`. Render `state.confirmation.summary` as text when available.
2. Only the user's explicit confirmation calls `command.confirm()`.
   Editing invalidates the preview and cancels an outstanding preview.
   Apply uses the approved immutable values, version and a new request ID.
   Inputs are locked while applying. Disable submit controls while
   `state.busy` and show completion only when `state.applied` is true.
   A successful apply must return a 2xx status with `{ applied: true }`.
3. Render `state.errors` for 422 field errors and `state.message` for
   general problems. Show access failures using `state.denied`. A 409
   sets `state.phase` to `conflict`. Review fresh data and preview again
   before asking the user for approval.

React reads `command.state` directly. Vue reads `command.state.value` in
script. Combine dirty and busy flags in the page's single `useDraftGuard`.
Mount a separate editor for each target. Use `reset(freshValues)` to
replace a draft when switching inputs. A pending apply blocks reset.

### Unknown results and retries

A lost response, 5xx or incomplete success leaves the write in
`phase === 'unknown'`. The operation might have committed. Check the
authoritative record before reopening the editor. Leaving the page
discards the in-memory request ID.

Enable `idempotent: true` only if the server durably deduplicates repeated
requests for the same actor, target, operation and request ID, verifies
the exact payload and returns the committed result for duplicates.
When `state.canRetry` is true, a dedicated retry button may call
`command.retry()`. It reuses the original values, version and request ID
with a fresh abort signal. Keep the transport and target fixed and avoid
adding new body fields on retry. A rejected retry keeps the original key
and the editor locked until the original outcome is known. There is no
automatic retry.

The server owns access checks, validation, concurrency checks, atomic
writes and side effects. On apply, check authorization again and verify
that the approved preview covers these inputs at the current version.
An abort signal cannot undo a committed operation.


## Batch Editing (`BatchEdit`)

Flint supports atomic multi-row, multi-cell editing of scalar columns on versioned Laravel Go resources. A manager can fill a column across selected rows, adjust individual cells, inspect a server-computed diff, and save the entire batch inside one database transaction.

### Declaring `BatchEdit` on a Resource

Add `BatchEdit` to `flint.Resource[T]` (or contribute it from another module via `flint.ExtendResource[T]`):

<!-- source: testdata/docs/guides/guides.go | func StorePriceBatchEdit -->
```go
func StorePriceBatchEdit(policy StorePricePolicy) flint.Registration {
    return flint.Model(flint.Resource[StorePrice]{
        Key:         "store-prices",
        Title:       "Store prices",
        Concurrency: flint.Concurrency{RevisionColumn: "version"},
        Fields: []flint.Field{
            fields.Integer("id", "ID", fields.Sortable()),
            fields.Text("sku", "SKU"),
            fields.Integer("price", "Price", fields.Currency("RUB"), fields.Editable(), fields.Required()),
            fields.Boolean("active", "Active", fields.Editable()),
        },
        BatchEdit:      []string{"price", "active"},
        Scope:          policy.Visible,
        Authorize:      policy.Authorize,
        AuthorizeEdit:  canEditPrice,
        ValidateUpdate: validatePrice,
    })
}
```

#### Compilation Rules

- Leaving `BatchEdit` empty disables the feature and registers no batch-edit routes.
- Requires a numeric `RevisionColumn`, the native Laravel model writer (`Update == nil`), standard page/cursor pagination (not `datagrid.LoadMore`), and no repeaters or reactive forms.
- Every listed key must be unique (both key and column), `Read && Update && !HideOnIndex`, plain scalar (`Text`, `Integer` including `Currency` minor units, `Boolean`, `Select` with static `Options`, `Date`, `Decimal`), with no custom wire decoder, `DisplayUsing`, uploads, relations, conditional `Presentation.Rules`, or columns owned by an explicit `RecordAction`.
- A [resource connection](resource-forms.md#use-a-separate-database-for-ordinary-forms) supports single-pool batch writes and read-only external history. Built-in history writes to the same business pool when enabled. [Spreadsheet import](#use-a-business-database) can share that writer. Ordinary file uploads remain unavailable.
- Disabled automatically in trash views and `RolePreview`.

### Two-Step Server Protocol

1. **Preview (`POST /<base>/<resource>/batch-edit/preview`)**:
   - Validates `1..100` unique valid IDs, canonical revisions, and batch-edit field keys before touching the database (`400` on invalid payload).
   - Loads targeted rows in **one SQL query** inside `Scope` and `AccessScopeQuery`.
   - Verifies `Authorize(List)`, `Authorize(Update, &row)`, `AuthorizeEdit`, revisions (`409` with fresh authorized values), decoding, `DiscardUnchanged`, and `ValidateUpdate` (`422` per row and cell) with zero DB writes or hooks.
   - Signs a short-lived (15 min) HMAC-SHA256 confirmation token (`internal/batchconfirm`) bound to principal, table prefix/partition, optional scope, resource key, and sorted normalized changes (never embedding business values). Empty diffs return no token.
2. **Apply (`POST /<base>/<resource>/batch-edit/apply`)**:
   - Authenticates `confirmation` before opening a transaction (`400` on tampering/expiry).
   - Opens one transaction on the resource connection, locks rows in deterministic sorted ID order, re-validates the full batch against the confirmation digest, and executes `recordupdate.Run` per changed row (re-checking authorization, revision, validation, audit history, and `AfterWrite` under the row lock).
   - Any error — including a preceding row's `AfterWrite` hook changing a subsequent row's revision — rolls back the **entire batch**.
   - On commit, dispatches `flint.BatchEdited[T]` via `go.laravel.com/event`.

### Custom Pages & UI SDK (`<BatchEditor>`)

Use `flint.DescribeBatchEdit(r, resourceKey, refs)` in a custom page loader to obtain `*resource.BatchEditDescriptor`, and render `<BatchEditor>` from `@assurrussa/flint-react` or `@assurrussa/flint-vue`:

```tsx
import { BatchEditor } from '@assurrussa/flint-react'

<BatchEditor edit={data.batchEdit} rows={data.rows} selectedIds={selectedIds} onRefresh={refreshPage} />
```

```vue
<script setup lang="ts">
import { BatchEditor } from '@assurrussa/flint-vue'
</script>
<template>
  <BatchEditor :edit="data.batchEdit" :rows="data.rows" :selected-ids="selectedIds" :on-refresh="refreshPage" />
</template>
```

Built on `writeState.ts`, `<BatchEditor>` freezes drafts while previewing, resets confirmation on any edit, focuses the first invalid cell on `422`, offers 3-way conflict resolution (`Original / Your change / Current`) on `409`, and never auto-retries `POST` writes on `5xx`/network errors.

A failed read-only preview can be retried with the current draft. If a
save has an unknown outcome, refresh the authoritative rows before trying
again. When a refresh omits an edited row or its editable fields, keep the
editor mounted so it can retain the draft. The editor hides unavailable
values and drops the previous confirmation. Restore the full set of rows
and preview again, or explicitly discard the draft. See the warning in
[React](starter-batch-recovery-react.png) and
[Vue](starter-batch-recovery-vue.png).

#### Group fills on custom pages

Give each row a display-only `group` string to enable the group picker.
For example, group price rows by category or shift capacities by location.
A fill targets the intersection of the group, editable rows and any explicit
selection. An empty intersection disables the action. Group names stay out
of the mutation. Authorization and validation remain server responsibilities.

Both clients accept an optional `request` prop implementing
`BatchEditorRequestFn`. It receives the preview/apply URL and request options
including the abort signal. Keep the target and transport stable for the
mounted editor. Preserve the response and confirmation contract above.


## Preview and apply a CSV or XLSX import

In the [independent starter](../examples/starter/README.md#run-the-example),
sign in as an owner and open **Demo products → Import**. The preview checks
the file against the current catalogue. It leaves products, related records,
revisions, history and the audit log unchanged. Once all rows pass,
**Apply import** lets you confirm the whole file in React or Vue.

With [background operations](background-operations.md#preview-and-confirm-an-import),
reopen the preview in **My operations**. Confirming it queues a separate job.
The worker must start writing within the original 15-minute window.
Use [import telemetry](monitoring-and-observability.md#application-telemetry) to measure
file reads, batch checks and committed rows in the worker.

### Try the seeded catalogue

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

### Upgrade the starter catalogue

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

### Enable a model resource

Set `Import` on the existing `flint.Resource[models.DemoProduct]` before registration.
The [starter declaration](../examples/starter/bootstrap/catalog.go) uses
the default formats and limits.

```go
res.Import = operations.Import[models.DemoProduct]().
    Fields("name", "sku", "price", "seller").
    MatchField("sku", "detail.sku").
    ResolveBy("seller", "demo-sellers", "name").
    MatchBy("seller", "sku").
    Unique("name").
    MaxLength(255, "name", "sku").
    AllowCreate().AllowUpdate()

// Add these only when the resource and journal are ready for writes.
res.Import.CreateMatchField("sku", "sku").AllowApply()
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
`AllowApply`, configure a revision column, [resource history](actions-and-data.md)
and `Config.Journal` on the same database. Custom writers must use the supplied
transaction and declare `TransactionalWriters()` on history. The host must
enforce match and unique keys with database constraints. Run migrations
after enabling writes. On the default connection Flint registers one receipt
table per panel using its configured table prefix. Setting `FLINT_DEMO_AUDIT=false` leaves the
starter with preview only.

With [Access](access.md), the actor needs list and import grants on the
resource and list access to each lookup resource. The host's
`flint.Resource[T].Authorize` must allow `resource.List` and `resource.Import`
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

### Use a business database

Set `Connection` on the existing model options. The same CSV/XLSX forms,
mapping and Go calls work on the selected writer. A preview-only resource
requires no additional tables. For confirmed writes, register the journal and
receipt migrations on the business database before serving requests.

```go
// Use the same prefix as Config.TablePrefix or FLINT_TABLE_PREFIX.
// An empty string selects the default "flint_" prefix.
migrations := append(journal.Migrations(), operations.ImportMigrations("backoffice_")...)
migrator := db.Migrator{DB: catalogDB, Migrations: migrations}
if _, err := migrator.Migrate(catalogDB.Context(ctx)); err != nil {
    return err
}
options.Connection = catalogDB
options.History = history.For[Product]().Fields("sku", "price").TrackActions()
options.Import = operations.Import[Product]().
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

See the [two-database tests](../e2etest/resource_connection_import_test.go) for a
working example with isolated staff access, rollback and replay.

### Preview and apply from Go

Use `flint.WithPrincipal` with the registered application's context and
an already verified principal. Configure `Config.Authorize` or `access.Module(...)`
for panel admission.
Import `github.com/assurrussa/laravel-go-excel` as `excel`. The caller owns
the `io.ReaderAt` and supplies its actual byte length. Keep the source
unchanged across both calls.

```go
func previewProducts(
    ctx context.Context, panel *flint.Panel, src io.ReaderAt, size int64,
) (operations.ImportPreview, error) {
    return panel.Records().PreviewImport(ctx, "demo-products", operations.ImportRequest{
        Reader: src, Size: size, Format: excel.CSV,
    })
}

// Call only after the user approves this specific preview.
func applyProducts(
    ctx context.Context, panel *flint.Panel, src io.ReaderAt, size int64, approved operations.ImportPreview,
) (operations.ImportReport, error) {
    return panel.Records().ApplyImport(ctx, "demo-products", operations.ImportApplyRequest{
        Request: operations.ImportRequest{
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

### Confirmation and retries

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
or a concurrent uniqueness conflict can return `operations.ErrImportStale`
(HTTP 409). Preview again and review the current result before confirming.
Flint never silently changes a planned creation into an update.

### File limits and results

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
- An invalid file or mapping (`operations.ErrInvalidImport`, HTTP 422) or a
  limit violation (`operations.ErrImportLimit`, HTTP 413) discards partial
  results. Handle `flint.ErrOperationUnavailable` for an unregistered
  operation and `resource.ErrForbidden` for denied access.

See the [paginated CSV report in React](starter-import-report-react.png)
and the [mobile XLSX report in Vue](starter-import-report-vue.png).


## Export a resource to CSV or XLSX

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

### Choose records and columns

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

### Enable the operation

Import `github.com/assurrussa/laravel-go-excel` as `excel` and configure the
existing `flint.Resource[Order]` before registering the resource.

```go
res.Export = operations.Export[Order]().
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
- The resource's `flint.Resource[T].Authorize` must allow both `resource.List`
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

### Call the same operation from Go

Pass the registered application's context with a verified Flint principal.
Use the resource key as registered in the panel. Close the file on every
path after a successful call.

```go
func writeOrders(ctx context.Context, panel *flint.Panel, dst io.Writer) error {
    file, err := panel.Records().Export(ctx, "demo-orders", operations.ExportRequest{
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
`operations.ErrExportLimit`. An explicit selection with no accessible matches
returns `operations.ErrExportSelectionEmpty`.

The file provides `Name`, `ContentType`, `Size` in bytes, `Rows` excluding
the header and `Skipped` for unavailable selections. A missing ID, a row
outside the authorized query and a row that no longer matches the filter
all count as skipped. Only the count is reported. Losing list or export
permission, a policy failure or a row outside the exact scope returned by
the SQL adapter rejects the entire download.

Handle `flint.ErrOperationUnavailable`, `resource.ErrForbidden`,
`resource.ErrInvalidQuery` and `operations.ErrExportLimit` according to your
transport. With a journal, call outside an existing transaction to avoid
`operations.ErrExportTransaction`. A caller must not be able to roll back the
event after gaining access to the bytes.

### Browser requests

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

### What the journal records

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

### Reading and importing files

[Laravel Go Excel](https://github.com/assurrussa/laravel-go-excel) also
offers `excel.Read` and per-cell validation for standalone applications.
A site, API or worker can supply an iterator or use `laravel.Rows` with
an authorized model query. The standalone package has no panel policies.

The starter [imports products](actions-and-data.md) and exports orders.
Map columns, preview the entire file and confirm a clean import to save
all changes together. Both operations run synchronously.

### Export from a host-owned list without CRUD

A standalone DataGrid does not register a Flint resource. Its host can call
`Panel.Records().ExportRows(ctx, source, format)` from its own authenticated route. No
routes, navigation entries, grid controls, or CRUD permissions are installed.
The server-controlled `operations.StandaloneExport` declares a stable audit and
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


## Record history and audit log

A Laravel Go application can keep its journal with or without a panel. A
product price changed by an API, a queue worker and Flint can appear in the
same timeline. The business service owns the write, including who may make
it. Flint reads the journal under the current viewer's permissions.

### Try the starter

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

### Connect one journal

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

### Track a resource

Keep the resource's existing scope, authorization, revision column and
validators. Add the history declaration to its `flint.Resource[Product]`.

```go
res.History = history.For[Product]().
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

### Record changes outside Flint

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

### Business databases and selective recording

When `flint.Resource[T].Connection` selects a business database, run the same
`journal.Migrations()` there. Each write appends its event and snapshot in
the business transaction. A journal error rolls back that write. Flint reads
versions, compares them, logs views and restores records on the same pool.
Resource permissions and the history view and restore policies use the
application connection. The journal's own `audit.Config.Authorize` receives
the journal database context. Bind application dependencies explicitly if
that callback needs another database.

```go
res.Connection = catalog
res.History = history.For[Product]().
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
history on the application database. Synchronous [imports](#use-a-business-database)
keep their receipts and history on the resource writer. Queued writes
require the application pool.

### External history source

When a resource's audit trail already lives in an external service, an archive,
or a host-managed store, attach a read-only
`history.Source` without configuring `Config.Journal`:

```go
options.History = history.For[Invoice]().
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
- **Optional comparison and restore**: implement `history.VersionFinder`
  to enable version comparison (`CompareURL` is omitted otherwise). Combining
  `AllowRestore()` with `ExternalSource` requires `HistoryVersionFinder`,
  `AuthorizeRestore`, a `RevisionColumn`, and `ExternalHistoryEntry.CompleteSnapshot == true`;
  partial or delta events (`CompleteSnapshot == false`) are always rejected on
  preview and restore.
- **Multi-DB compatibility**. `ExternalSource` also works with an explicit
  resource connection. It owns its own reads. The built-in journal's
  `When` and `ConnectionName` options do not apply to external sources.

### Read, compare and restore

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
`History().Restore` takes a `history.RestoreCommand` with the source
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

### Audit access and maintenance

Include `history.AuditModule()` in `flint.New` alongside `access.Module(...)`. Assign `audit.view` globally or for the permitted scope.
Both the page under the configured panel base and `Panel.History().AuditEvents`
apply those grants, the journal policy and the subject's current history
access before pagination. Removed and inaccessible subjects are hidden.
The log omits arbitrary metadata and snapshot payloads. Date filters include
both selected UTC calendar days. The Go filter's `Until` is exclusive.

An enabled [collection export](#what-the-journal-records)
writes one `resource.export` event without a record ID. Its header shows the
format and, on success, the number of data rows. When selected records have
become unavailable, the header also shows how many were skipped. Individual
IDs, filter values and cell contents stay out of the event. Visibility requires the
original audit scope and current list and export access. Exporting leaves
record versions and revision numbers unchanged.

A confirmed [import](actions-and-data.md) records one creation or update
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

#### Select a journal database

`history.AuditModule()` keeps the application database as its only source.
To read a different pool, replace that module with a named list.

```go
history.AuditFrom(
    history.AuditSource{Key: "app", Label: "Application"},
    history.AuditSource{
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

### Group version inserts during bulk writes

The default journal appends each event immediately. After measuring your
workload, opt in on an individual resource whose callbacks can tolerate
deferred history within a transaction.

```go
options.History = history.For[Product]().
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
