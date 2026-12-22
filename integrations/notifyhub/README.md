# NotifyHub as a Laravel Go notification channel

Use this optional package for **ordinary application notifications** when the project already uses NotifyHub. It adds a channel named `notifyhub`; it does not change Laravel's `mail` channel, select a default channel for all notifications, send a message on startup, or change Flint's existing authentication mail. No starter schema, database driver, React or Vue integration is required.

## Install in an application

Construct the existing GoNotify client with the application's configuration (an HTTPS NotifyHub origin or deployment prefix and a site-scoped project key). Keep that key on the server. Install the same package in the web app **and** any queue worker:

```go
// imports:
//   laravel "go.laravel.com"
//   "github.com/assurrussa/flint/integrations/notifyhub"
//   gateway "github.com/assurrussa/gonotify/transport/notifyhub"
client, err := gateway.New(gateway.Config{BaseURL: origin, ProjectKey: projectKey})
if err != nil {
    return err
}
options.Packages = append(options.Packages, notifyhub.Package{
    Transport: client,
    From: "notices@example.org", // use a sender approved by your NotifyHub site
})
// Use options in the application's normal laravel.New call.
```

`From` is optional for Telegram-only applications. A missing route for a selected destination is an error; Laravel skips a completely empty route. An application that does not install this package remains unchanged.

## Send one notification, to the destinations you choose

```go
// imports: "time", "go.laravel.com/notification", "github.com/assurrussa/flint/integrations/notifyhub"
type ReportReady struct {
    DeliveryKey string    // stable event + recipient identity, not a new key per attempt
    ValidUntil  time.Time // persist the original absolute deadline if the notice can go stale
}

func (n ReportReady) Messages(_ notification.Routes) (notification.Messages, error) {
    return notification.Messages{Channels: []any{notifyhub.Message{
        IdempotencyKey: n.DeliveryKey,
        Event:          "report.ready",
        ExpiresAt:      &n.ValidUntil,
        TelegramText:   "Your report is ready.",
    }}}, nil
}
```

In the handler, pass Laravel's request context as `ctx`. Use the
recipient's verified Telegram chat ID. The notification above selects
only Telegram even if the route also includes an email address.

```go
recipient := notification.Routes{notifyhub.Name: notifyhub.Route{TelegramChatID: chatID}}
err := notification.Send(ctx, ReportReady{DeliveryKey: deliveryKey, ValidUntil: deadline}, recipient)
```

A model can implement `NotifyHubRoute() notifyhub.Route` instead of using on-demand routes. To send email, supply the user's email in the route and set `Message.Email` to `&notifyhub.Email{Subject: "...", Text: "..."}` (or rendered HTML). To ask NotifyHub for both destinations, explicitly set both `Email` and `TelegramText`. Do not additionally set Laravel's `notification.Messages.Mail` for the same email; that asks **two different channels** to send it. Make route choices from the recipient's verified addresses/preferences. The adapter neither renders templates nor looks up recipients.

## Queue, expiry and retries

- To defer the same notification, use `notification.OnQueue("notices").Queue(ctx, notice, recipient)` **instead of** `Send`. Configure a real Laravel queue connection and its worker; Laravel's `sync` driver runs it immediately. The standard delivery job encrypts the route and message using the application key. Keep the channel name, key, site and sender stable while jobs are pending.
- Preserve the destination(s), content, expiry and idempotency key for a retry of the **same** delivery. Use a different key for a different event or recipient. A timeout can happen after NotifyHub accepted the request; reconcile/repeat with the original key, never silently send by another transport. Successful submission means the hub **accepted ownership**, not that the provider delivered or the recipient read the message. Laravel's standard channel API returns error/success, not a receipt ID; use the existing receipt-aware workflow where tracking is required.
- Before each handoff an expired message is rejected, and the original absolute deadline is passed to NotifyHub for downstream enforcement. Expiry does not detect early cancellation or replacement: check the business record again in your own job if that matters. Keep security codes and password recovery on Flint's existing encrypted, revocable authentication outbox.
- Laravel Go v0.4.0 uses the [notification job's retry policy](https://github.com/laravel/go-framework/blob/v0.4.0/notification/notification.go#L196-L203) for transient failures. A permanent validation, expiry or conflict error stops retries. This generic job does not dynamically adopt NotifyHub's quota retry interval. For full receipt/retry control use an explicit application job; the adapter itself never launches a retry or fan-out worker.
- Laravel dispatches queued work **after** the business transaction commits: a process crash between the commit and enqueue is not an atomic outbox. Use transactional staging (for example, a separately verified GoMessenger/Outbox integration) when losing that intent would be unacceptable. Do not layer another queue in front of working authentication mail by default.

## Verify without a live gateway

```sh
go -C integrations/notifyhub test -race -count=1 -v .
```

The tests use a local HTTP stub and a real Laravel database queue/worker with disposable SQLite. Set `FLINT_TEST_NOTIFYHUB_POSTGRES_URL` and `FLINT_TEST_NOTIFYHUB_MYSQL_URL` to **disposable** Laravel database URLs to run those same worker checks for PostgreSQL and MySQL. Each run creates and drops its own isolated queue table. No real mail or Telegram messages are sent.
