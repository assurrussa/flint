# Personal notification center

Use the bell for events that someone needs to revisit, such as a new review
or a failed integration. Use the SDK's `notify()` for temporary feedback.
Saving a form, showing a toast or completing a job creates no inbox entry
on its own. The application chooses the event, text and recipient.

## Install

Add the module to your [panel](custom-pages.md) and run `go run . migrate`
in the host application. Keep the same application and table prefix in
HTTP and worker processes.

```go
panel := flint.New(config,
    flint.Sidebar(), flint.Breadcrumbs(),
    flint.NotificationCenter(flint.NotificationCenterOptions{
        ResolveReference: reviewLink,
    }),
    reviewsPage(), reviewDetailPage(),
)
```

Use `flint.NotificationCenter()` for the defaults. The embedded React and
Vue clients include the bell and `Flint/Notifications`. [Rebuild a custom
client](sdk.md#prepare-and-build) before enabling
the module. Startup checks its manifest. The migration creates the
prefixed `inbox` and `inbox_heads` tables. Removing the module removes its
routes, header control and delivery channel while retaining the saved rows.
Personal notifications are unavailable during role preview.

<details lang="ru">
<summary>Как добавить сотрудникам центр уведомлений с постоянным хранением сообщений</summary>

Подключите `flint.NotificationCenter()` и выполните `go run . migrate`.
Убедитесь, что веб-приложение и воркер используют один префикс таблиц.
В React и Vue в шапке появится колокольчик.

Когда выгрузка готова, вызовите `panel.Inbox().Notify(ctx, msg)`. Передайте
проверенный контекст получателя и `flint.InboxMessage` с заголовком,
текстом и постоянным `IdempotencyKey` этого события. Повторная отправка
того же сообщения с тем же ключом сохраняет статус прочтения.

Откройте центр уведомлений, отметьте сообщение прочитанным и обновите
страницу. Сообщение останется в истории. Для подсказки без сохранения
в истории используйте `notify()` из SDK.

</details>

## Deliver an event

Use the **recipient's** verified context. Inside an admitted panel handler,
`r.Context()` identifies the current viewer. For another recipient, start
with the host's Laravel application context, verify the account on the
server, and bind it with `flint.WithPrincipal(app.Context(ctx), principal)`.
Never trust a submitted recipient or tenant ID. Direct delivery outside
HTTP requires a transport-independent admission policy, such as
`Config.Authorize` or independent accounts with Flint Access.

```go
msg := flint.InboxMessage{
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

## Link to authorized content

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

## Read and refresh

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
center := flint.NotificationCenter(flint.NotificationCenterOptions{IntervalSeconds: &off})
```

Call `refreshNotificationCenter()` from either SDK after a related action
or in your own subscription callback. It requests the current count and
preserves the open list's read boundary. No socket connection is required.

## Preferences and My operations

`Inbox().Notify` and `Inbox().Queue` explicitly select the inbox. To let an
administrator choose the channel, add `flint.NotificationInbox` to the
event's allowed channels in [notification preferences](notification-preferences.md).
In `VerifiedContacts`, obtain `panel.Inbox().Contact(ctx)` for the verified
recipient and include it under that key. Follow the resolved choice,
including a disabled event.

[My operations](background-operations.md) owns job state, downloads, actions
and its own unread status. To announce an important result, use
`OperationsConfig.Notify`. When the chosen channel is the inbox, return
`flint.InboxMessage{IdempotencyKey: notice.IdempotencyKey, Kind: notice.Event,
Title: "Export ready", Destination: "flint.operations", Reference: notice.Operation.ID}.Messages(nil)`
from the message builder. In the resolver, check the current export policy
and `panel.Operations().Read(r.Context(), id)` before linking to
`flint.PanelURL(r, "/operations") + "#" + op.ID`. The
[integration test](../background_notifications_test.go) demonstrates both
read states and revocation.
