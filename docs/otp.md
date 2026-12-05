# Confirm an application action by email

Use `github.com/assurrussa/flint/otp` to confirm changes such as replacing a
contact address in a Laravel Go application. The host identifies the actor and
authorizes the action. The service owns the code, expiry, attempts and
single-use confirmation.

Build the mail outbox with `authmail.NewOTP(OTPConfig{Sender: sender,
TablePrefix: "myapp_"})` and pass it as `Outbox` in `otp.New`. Set a stable
`Namespace`, the same `TablePrefix`, and optionally `Digits: 8`. Register
one mail outbox and one OTP service **per table prefix** in
`laravel.Options.Packages`. If several namespaces share that prefix, create
one service per namespace but only register one of them: registration installs
the shared tables, not a namespace. This keeps the recipient budget shared
and avoids duplicate migrations. Apply the migrations before starting the application. Start `outbox.Run(app.Context(ctx))` with the
application's worker lifecycle and join it on shutdown. Use a stable
`APP_KEY` and keep previous keys through the lifetime of outstanding codes
and deliveries. Set an HTTPS `APP_URL` for the configured mail transport.

1. Construct an `otp.Binding` from the authenticated subject, intended
   recipient, purpose and SHA-256 digest of the canonical action parameters.
   Include the operation's identity in the digest. Supply `Locale: "ru"` for a
   Russian message. Call `Issue(ctx, binding)` outside a transaction and keep
   the returned challenge ID with the action. Call `Resend` with that ID and
   the same binding to replace a code.
2. On submission, call `Verify(ctx, id, binding, code)` before opening any
   transaction. Pass the result only within server code. Allow the verification
   error to distinguish a rejected code from an unavailable database.
3. In one `db.Transaction`, check the host's current action parameters and
   authorization. Call `Consume(tx, checked, binding)` and write the business
   change using that same `tx`. Return any error from the callback to roll
   back both writes. Schedule external effects with a transactional outbox.

Codes default to six digits and stay valid for up to five minutes from the
original issuance. Each challenge has five failed attempts and three sends,
with at least 60 seconds between sends. The service limits aggregate sends to
the same recipient across the installation, including services that share
the same table prefix. A resend keeps the original expiry and
remaining attempts. Use `Prune` from the host's maintenance runner to clear
expired records even when the application is idle.

The standalone adapter registers its own Laravel Mail view namespace: for
`TablePrefix: "team_"`, use `vendor/flint-otp-mail-team_/ru/code/body.html`
in the application views. Its templates do not collide with panel mail.
The email adapter also accepts the same legacy template overrides as independent Flint
authentication through `authmail.OTPConfig.Templates`. The public API keeps
channel delivery behind `otp.Outbox`. The current confirmation channel is
email. [Mail settings](admin-auth.md#configure-mail-and-authhub)
