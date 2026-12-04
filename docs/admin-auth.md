# Independent administrator authentication

Set `flint.Config.IndependentAuth` to give Flint its own accounts and
server-side sessions. Add `AdminSecurity` for MFA, recovery and outgoing
mail. Applications that use their own login continue to supply their
existing identity and access policies. See the [React starter](../examples/starter/README.md)
for the Dokploy configuration and exact environment variables.

## Set up the first administrator

Apply the panel migrations before serving requests. On an unused database,
`FIRST_ADMIN_SETUP_TOKEN` in the starter enables the setup form at
`/admin/auth/register`. The host supplies the token to `flint.Config.FirstAdminSetupToken`.
Use a random 32-byte hex token and remove it after setup. The same one-time
operation also runs on the first `flint:admin:create EMAIL`. Account creation,
system superuser status and the setup fence commit together.

An upgrade with existing accounts closes web setup. If the account catalog
becomes empty after setup, the installation owner can recover it with
`flint:admin:create EMAIL`. An existing account can be appointed
with `flint:admin:owner EMAIL`. Superusers get the Flint-managed rights of
existing and newly registered resources. They are still subject to host
admission and delegated business policies. When an installation has a
superuser, Flint's supported access mutations preserve at least one active
owner. [Access policies](access.md)

## Protect and recover an account

The policies are `off` (default), `optional` and `required`. TOTP and saved
one-use recovery codes work without mail. The host may explicitly allow a
six-digit email code, including in required mode. When the same mailbox
handles sign-in verification and password reset, both depend on control of
that mailbox.

In required mode, password verification creates a five-minute pending
session. This session can enroll or prove a factor but has no administrator
authority. Successful verification issues a new administrator session. For
a realtime channel, use `Panel.IndependentSessionMiddleware` under
`/admin`, then bind `IndependentRealtimeIdentity` and
`ReadIndependentRealtimeSession` to the realtime adapter. Preserve the
session expiry and observation times. The realtime module's existing
access and lease policies still apply.

The security screen is available through the account menu. It handles
password, email and factor changes. The new email takes effect after its
one-time code is confirmed. Flint notifies the former address and ends old
sessions. A password reset or `flint:admin:password EMAIL` also ends old
sessions while retaining enrolled factors. The CLI asks for the new
password interactively. Repeating a password reset request keeps the current
link usable until it expires. New reset links carry the token in a browser
fragment and submit it with the password form.

If all factors are lost, set an account-specific recovery token and open
`/admin/auth/recover`. The existing factors stay active until the replacement
TOTP has been confirmed. At commit Flint revokes the old factors and sessions
and permanently consumes that token. Keep the newly issued recovery codes.

## Configure mail and AuthHub

With optional mail configured, the host runs `panel.RunAuthMail(app.Context(ctx))`
alongside its server and joins it before closing Laravel. Use
`panel.AuthMailReady()` in readiness. CLI and HTTP changes write their
notification with the account transaction. The worker sends it after
commit. The outbox uses the application key and supports Laravel's
previous application keys while they are configured. In the Compose starter,
set `APP_PREVIOUS_KEYS` to the comma-separated previous keys. Keep a previous
key available while persisted factors or pending mail still use it.
Delivered and expired messages retain only delivery metadata in the
active outbox. Backups and prior database log records follow the database's
retention policy. With mail disabled, the audit records that fact and
operations requiring email are unavailable.

Choose the built-in Laravel Resend or SES transport through `authmail.Laravel`,
or configure `authmail.NotifyHub` with a gateway that accepts
`POST /v1/notifications`. Flint gives security messages that contain secrets
high priority and passes their original expiry. NotifyHub encrypts pending
bodies. A successful queue receipt transfers delivery ownership to NotifyHub.
Flint retains the local receipt state and clears the encrypted body. Acceptance
by the mail provider and receipt in the inbox have separate checks.

AuthHub is an explicit provider set through `flint.Config.AdminSSO`.
Apply its migrations, then call `panel.ReadyAdminSSO(app.Context(ctx))`
before advertising readiness. PostgreSQL, MySQL and file-backed SQLite are
supported. Allow at least two database connections when setting a pool
limit. Register the exact callback
`https://<flint-host>/admin/auth/sso/callback` with the issuer. Finish the
local account login and link an AuthHub account from security settings.
Panel access continues to depend on that exact issuer and subject. When
Flint requires MFA, AuthHub must supply signed `amr=mfa`. If MFA has not been
set up in AuthHub, configure it there and explicitly start a fresh sign-in.
Limit backend access to the trusted HTTPS ingress when enabling proxy mode.

Flint keeps security audit events and logs a shared operation ID. Audit and
delivery records are stored in the installation database. Apply your own
retention and access controls to that database and its backups.
