# Record actions

Give staff a named operation on a saved record, such as confirming an order
or archiving a post. The same Go declaration serves the row menu and the
record viewer in React and Vue. Add `AllowBulk()` to offer it on a selection.

The [starter order actions](../examples/starter/bootstrap/order_actions.go)
show the full lifecycle. Run the pending starter migrations to add the
status and cancellation fields. Existing orders start as drafts. The
embedded clients include the controls. If you maintain a custom client,
rebuild it with the updated Flint SDK.

## Add an action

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
[boolean values on categories](datagrid.md#filter-a-boolean-field).
Unrecognized text values appear as plain text.

### Keep one command in the row

Add `.Primary()` to one action builder to offer
the command directly in each authorized row. For example, the
[posts tutorial](posts-tutorial.md#publish-a-draft) can register
`flint.CRUD(posts(publishPost().Primary()))`. Other commands stay in
**Row actions**. With a confirmation, publishing takes two steps instead
of three. The same POST still needs the displayed revision and the current
permission. Giving two commands primary placement fails registration.

Leave the call out to keep the original menu. Rebuild a custom client with
the matching SDK to use this placement. Older clients keep the menu action.

## Request input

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

## Side-effect actions (`.Effect`)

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

## Apply one action to a selection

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

## Use an action on a custom page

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

## Call an action from Go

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

## Transaction and limits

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
Use [reactive forms](reactive-forms.md) to edit dependent values and
repeaters. Existing `BulkUpdates` remain available. Each action key must be unique within
the resource.

From the repository root, run `make test-browser-actions` for the
[React and Vue order scenarios](../examples/starter/web/tests/actions.spec.js).

## Add an action to the list heading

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
