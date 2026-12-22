# Personal notification preferences

This optional module applies only to events a host opts in to for **Flint panel accounts**. It does not intercept Laravel calls, create a sender, install NotifyHub or Telegram, change mail templates, or affect notifications to other application users. Login, account recovery, MFA and proof of ownership of an email address are separate flows.

Install the [notification center](notification-center.md) to offer a persistent
panel inbox as a channel. Preferences and personal history can be enabled
independently.

## Install and choose defaults

Pass `flint.NotificationPreferences(prefs)` alongside `flint.Settings()` to `flint.New`; include `flint.Profile(...)` for the host account menu (independent sign-in adds its own profile). Without `flint.NotificationPreferences(...)`, Flint adds no settings link, table, routes, or test button. Run the host's normal `go run . migrate` after opting in. SQLite, PostgreSQL and MySQL use the same migration; the installation's table prefix applies.

```go
prefs := flint.NotificationPreferencesConfig{
    Kinds: []flint.NotificationKind{
        {ID: "report.ready", Title: "Report ready", Titles: map[string]string{"ru": "Отчёт готов"},
            Channels: []string{"mail", "telegram"}, Default: "telegram"},
        {ID: "invoice.issued", Title: "Invoice issued", Channels: []string{"mail"},
            Default: "mail", Required: true},
    },
    VerifiedContacts: contactsFor, // project function, see below
}
panel := flint.New(flint.Config{
    Authorize: policies.PanelPrincipal,
}, flint.NotificationPreferences(prefs), flint.Settings(), flint.Profile(profileOptions))
```

`contactsFor(ctx, principal)` returns `(map[string]flint.NotificationContact, error)`. Load **only** currently verified destinations for that exact account; omit a channel if the provider is not registered or there is no verified contact. Return an error if the lookup fails. The form never takes or displays an address or chat ID. Illustrative entries:

```go
// After checking ownership/verification in the host:
contacts["mail"] = flint.NotificationContact{Name: "mail", Value: mail.Addr(account.VerifiedEmail)}
contacts["telegram"] = flint.NotificationContact{Name: "telegram", Value: account.VerifiedChatID}
```

The map keys are **preferences**. `Name` is the registered Laravel channel; `Value` must match the route type that the channel declared. Laravel supplies `mail`; Telegram needs a host-installed native channel. To use the optional NotifyHub adapter for Telegram, use `Name: notifyhub.Name` and `Value: notifyhub.Route{TelegramChatID: ...}`, and build **only** the Telegram part of a `notifyhub.Message`. For native email use `mail.Message` or the host's mailable normally. A future SMS integration can add `sms` to selected events once the provider and verified route are configured. Do not send NotifyHub payloads to a Telegram driver of another type.

<details lang="ru">
<summary>Как дать сотруднику выбор уведомлений по почте</summary>

Подключите `flint.NotificationPreferences` и `flint.Settings()`. Для события
`flint.NotificationKind` разрешите канал `mail`. Возьмите подтверждённый контакт из
`VerifiedContacts` и учитывайте выбор сотрудника при отправке из приложения.

</details>

## Use a host-owned settings page

Set `NotificationPreferencesConfig.Headless: true` to keep preference storage and `Panel.Inbox().ResolvePreference` without the built-in routes, settings section, or test button. `Settings()` is not required; combining headless with `TelegramTest` is a configuration error. Migration names and existing choices are unchanged when switching between the two modes.

A host-owned form can call `panel.Inbox().SetPreference(ctx, id, choice)` with the verified **acting account** bound to the panel application context. The host must enforce its own browser authentication and CSRF; never copy a recipient identity from the form. Use `flint.NotificationDefault` to clear an override, `flint.NotificationOff` only for optional events, or an allowed logical channel with a verified contact. Changing a choice does not send a message. Send through Laravel as before.

## Send an ordinary event

1. Trusted application code selects the **recipient**, not necessarily the actor who triggered the event. Bind the verified recipient principal on the panel application's normal Laravel/database context. Never bind a recipient from a browser-supplied field unchecked. The direct resolver uses the panel's ordinary Go admission contract: configure `Config.Authorize` or `flint.Access(...)`.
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

## Send a background operation notice

**My operations** works with no mailer or Telegram provider. To send a separate
notice, register the events you want in `flint.NotificationPreferences(...)` and provide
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
    flint.NotificationKind{ID: "export.ready", Title: "Export ready",
        Channels: []string{"mail", "telegram"}, Default: "mail"},
    flint.NotificationKind{ID: "export.failed", Title: "Export failed",
        Channels: []string{"mail", "telegram"}, Default: "mail"},
)
operations := flint.BackgroundOperations(flint.OperationsConfig{
    Connection: "database", Disk: "local",
    Notify: func(_ context.Context, n flint.OperationNotice) (notification.Messages, error) {
        subject := "Export ready"
        if n.Event == "export.failed" {
            subject = "Export failed"
        }
        text := subject + ". Open My operations at " + siteOrigin + n.URL
        switch n.Channel {
        case flint.NotificationMail:
            return notification.Messages{Mail: mail.Message{Subject: subject, Text: text}}, nil
        case flint.NotificationTelegram:
            return notification.Messages{Channels: []any{notifyhub.Message{
                Event: n.Event, IdempotencyKey: n.IdempotencyKey,
                ExpiresAt: n.Operation.ExpiresAt, TelegramText: text,
            }}}, nil
        default:
            return notification.Messages{}, flint.ErrNotificationNoRoute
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

Run `go test -count=1 . -run '^TestOperationNotice'` to exercise a local
database queue, fake transports, changed preferences and revoked access.

## What a member sees

**Profile → Settings → Notifications** (or the Settings navigation): each event offers **Project default**, verified allowed channels, and **Off** for optional events. Save applies to that event and signed-in account only. Project default removes the stored override, so updated defaults apply without data rewrites. Two tabs changing different events do not overwrite each other; for the same event the last successful write wins. If an explicit channel becomes disallowed or a contact is revoked, resolution returns `ErrNotificationNoRoute` instead of silently picking another. An event changed from optional to required no longer honors an old Off selection. The database contains a principal key, event ID and selected channel only.

**Optional Telegram check.** Preferences work with any host-configured native channel; the bundled test adapter is intentionally narrower. Install the application's [NotifyHub channel](../integrations/notifyhub/README.md), set `TelegramTest: notifyhub.TelegramProbe{}`, and return a Telegram-only `notifyhub.Route{TelegramChatID: verifiedID}` for the signed-in account. Without both the registered channel and an exact verified Telegram-only route, the button is hidden (a mixed email/Telegram route is rejected, not converted). With no test adapter configured, even the test endpoint is absent.

Submitting calls the existing native `notification.Send` with fixed text and an internally generated idempotency key. Neither the browser nor the configuration supplies a test payload. The built-in adapter requires a nonempty acknowledgement from the actual NotifyHub transport before the form reports success; this is **not** confirmation that Telegram displayed the message. A host integrating another channel can explicitly implement `TelegramSelfTest` under the same single-destination, fixed-message, acknowledged-delivery contract. The Laravel rate limiter allows one attempt per minute per installation/account; configure a shared cache when running multiple replicas (an in-memory cache limits each process independently). The real starter does not enable this probe; the browser fixture uses a stub transport.

## Verify locally (no real messages)

- `go test -v -run TestNotificationPref .` exercises denied/allowed choices, isolation, revoked contacts, required/optional policy, Laravel Send/Queue and throttled synthetic delivery.
- Set `FLINT_TEST_PREFS_POSTGRES_URL` / `FLINT_TEST_PREFS_MYSQL_URL` to **disposable** databases before running `go test -count=1 -v -run TestNotificationPreferenceStorage .`. Absent external databases are explicitly skipped.
- With the starter's npm dependencies and Playwright Chromium installed, run `cd examples/starter && ./web/test-notification-preferences.sh` for the React and Vue profile flows. Neither starts a Telegram bot or a mail transport.

Notifications opens inside the Flint Inertia panel and submits the existing validated URL-encoded forms. Custom clients must include `Flint/Settings/Notifications`; rebuild with the current SDK. Headless usage requires no notification page.

### Test native delivery without a provider

For a database-backed Laravel queue, register a migration with
`Run: queue.CreateTables`, migrate that database, and run a worker for the
same queue name the application dispatches to. Mounting Flint does not start
a worker for the host's business notifications. This is separate from the
independent admin login's security outbox.

See [the host integration test](../native_communications_test.go) for an
application that mounts Flint at `/admin`, sends email through a host mailer
and queues a notification for email, SMS and a host-defined Telegram channel.
Run `go test -count=1 -v . -run '^TestFlintLeavesNativeCommunicationsToTheHost$'`
to exercise the database queue and worker using temporary SQLite storage and
local test transports only. No NotifyHub registration or credentials are needed.
