# Invitations, staff profiles and OTP


This chapter covers: [Admin invitations](#administrator-invitation-workflow), [Staff profiles](#delegated-staff-profiles-profilestaffmodule), [Otp](#confirm-an-application-action-by-email).


## Administrator invitation workflow

The optional [`workflows/admininvite`](../workflows/admininvite) package connects an invitation lifecycle to the
native Laravel Go workflow engine. It is not installed by default. It does not
register browser routes, create credentials, assign roles, or send mail
on its own.

### Install and connect

- Import `github.com/assurrussa/flint/workflows/admininvite` and add
  `admininvite.New(lifecycle)` to the application's
  `laravel.Options.Packages`. It uses the standard package registrar for the
  workflow and application service, not a second queue or workflow engine.
- Keep `WORKFLOW_STORE=database` for a durable deployment. Register the
  framework's `workflow.CreateTables` migration in the host **once**, using
  the existing migration mechanism. Use a queue connection that supports
  delayed jobs and run the standard Laravel `queue:work`. The same worker
  processes other jobs; no worker stays occupied while an invitation waits.
- Start with `admininvite.Start` only from an authorized application
  operation for a committed invitation. Pass an opaque unique ID and the
  expiry already stored by the application. Do not pass passwords, raw
  invitation tokens, addresses or credentials as workflow inputs.
- Implement `Lifecycle.QueueDelivery` as an idempotent enqueue operation,
  using its stable delivery key and current invitation state. Delivery can
  use Laravel Notifications or another application transport. The workflow
  journals that delivery was queued, not that an email was received.
- Verify and consume any invitation proof in the application. After a
  successful commit, `NotifyDecided` wakes the workflow for either acceptance
  or revocation. The wake signal is not proof of acceptance. A pending invitation waits again. Do not expose it
  as a public endpoint or put its token in email links.
- Implement `Lifecycle.Settle` against the authoritative invitation record.
  It must not overwrite a committed acceptance/revocation and must not
  expire a pending invite before its real deadline. All credential and role
  changes belong to authorized domain operations outside this workflow.
  The application must reject expired proofs itself, even when workers lag.

The run queues delivery, waits or times out, and settles the latest
committed decision. A repeated start shares an unfinished run; the
application's durable delivery key also covers retries or starts after a
run is terminal. If a process fails between a domain commit and workflow
dispatch or resume, use the application's durable outbox/recovery process
to reconcile the two. If Laravel has already stored a run but not enqueued
its advance, use its `workflow:recover` operation. If the host invitation
expired before a run was stored, reconcile it as expired in the domain
instead of starting an overdue invitation. For exhausted workflow step retries,
inspect the failure before using `workflow:retry` or host reconciliation.
Creating or waking a workflow
after commit is not atomic with that commit.

The test fixture processes acceptance, early revocation and expiry through
Laravel's real database queue and workflow store, with a second application
instance on the same database. It uses test accounts and captures notifications
without delivering them. Give each suite a separate disposable PostgreSQL or
MySQL database. SQLite uses separate temporary database files.

- `FLINT_TEST_INVITE_WORKFLOW_{POSTGRES,MYSQL}_URL` runs the standalone workflow tests.
- `FLINT_TEST_INVITE_{POSTGRES,MYSQL}_URL` runs the panel HTTP invitation tests.
- `FLINT_TEST_INVITE_DUPLICATE_{POSTGRES,MYSQL}_URL` tests duplicate workflow runs.

These suites each create Laravel's queue and workflow tables. Separate Flint
table prefixes still share Laravel's migration journal within one database.

### Independent Flint panel

When invitations are enabled, installation owners can use **Invite administrator**
above the **Administrators** table or **Settings → Project settings →
Administrator invitations**. With the directory installed the form also appears
in the **Access** group. When invitations are disabled, the owners see
an explanation above the live directory instead of a broken link. The recipient receives an
email valid for 24 hours, sets a password and returns to the ordinary sign-in
page. Accepting does not start a session, assign a role or skip configured MFA.
It creates an ordinary panel member; the owner can assign roles separately.
Existing accounts are not relinked or overwritten. The existing minimal example,
host authentication and SSO require no changes.

For an isolated local starter with a development mail capture:

```dotenv
FLINT_INDEPENDENT_AUTH=true
FLINT_ACCESS=true
FLINT_ADMIN_INVITATIONS=true
FLINT_AUTH_MAILER=mailpit
WORKFLOW_STORE=database
QUEUE_CONNECTION=database
```

Use the same stable APP_KEY, APP_URL, database and process environment for the
web server, `queue:work` and `schedule:work`. The starter registers the native
queue and workflow migrations when invitations are enabled. Run `migrate --force`
once before starting the worker or scheduler. The web runtime continues to run
Flint's existing encrypted authentication mail outbox. Installed custom Laravel
applications pass `adminauth.Module(adminauth.Config{Invitations: true, ...})`, install
`flint.Settings()`, and register the native migrations once themselves.
Templates are native mail views; the existing auth mail sender determines the
transport, and NotifyHub is not required.

The scheduler attempts recovery of saved invitations missing a workflow
(`flint:invitations:recover`) and then reconciles abandoned native wakes
(`workflow:recover`). An invitation past its deadline cannot be used even
without these workers. The default [Dokploy Compose file](../compose.dokploy.yaml)
starts `queue:work` as the private `worker` service. For periodic recovery,
run `flint-starter schedule:work` separately with the same Starter configuration.

Invitation settings and workflow recovery use the regular Flint Inertia panel.
Custom bundles must include `Flint/Settings/AdminInvitations`; rebuild with
the current SDK. Accepting an email invitation remains a guest flow.
Guest acceptance from the emailed link remains separate from the panel.

#### Recover one missing workflow from the panel

Use **Settings → Recover invitation workflows** if an invitation was saved but
its workflow was never created. The section is separate from issuing new
invitations. It requires an independent administrator with the global
`admin-invitations:recover` permission; the built-in owner has that permission
under the normal owner policy. An administrator granted only recovery cannot
issue invitations.

The panel lists up to 20 candidates and displays the recipient so an operator
can choose the correct invitation. It offers only pending invitations before
their original deadline, when the available native workflow history confirms
no run exists, and records the requesting administrator in the security audit. The structured
security log correlates the audit operation ID with the opaque invitation ID,
not with the recipient's address.
It never creates a new invitation, extends the deadline, or exposes an
invitation proof, delivery identifier, or workflow error. Recovery does not
retry, resume, or cancel existing runs: if a run was saved but its first
advance was not queued, the native `workflow:recover` scheduler handles it.
Keep the normal queue worker and scheduler running.

The scheduler and manual action both check the native journal. If the bounded
history does not establish whether a run exists, the panel declines to
dispatch; it does not guess or replace a run. Older, ambiguous invites do not
block newer eligible invitations. Laravel's native deduplication
shares an unfinished run, and delivery keeps the same durable delivery key.
The audited request and native dispatch are separate commits. An overlapping
manual and scheduled recovery can leave a second workflow run if the first
becomes terminal before the second native start. This affects monitoring, not
the invitation: the durable delivery guard permits only one automatic mail
enqueue, and acceptance consumes the invitation and creates one ordinary
account in a single transaction.

#### Resend the existing invitation email

In **Settings → Administrator invitations**, an installation owner can choose
**Resend invitation email** for a pending, unexpired invitation that has
already entered the mail outbox. The page lists up to 20 such invitations. This queues a new delivery of the same private
link with the original expiry, provided the application URL, panel base path
and signing key stay unchanged. It does not issue an invitation, restart a
workflow, or grant access. If the previous message is still being processed
or was just claimed, wait and try again. If the invitation expired, issue a
new one; if it was saved without any mail queued, use workflow recovery instead.

The repeat request is audited, and only one undelivered message can be current
for an invitation. The notice confirms queuing, not receipt by the recipient.

#### Turning invitations off

Disabling invitations removes their routes and workflow registration. Flint's
auth mail runner skips queued invitation mail while the feature is off, but
continues to deliver ordinary auth mail and clear expired payloads. On
re-enabling, queued, unexpired and uncancelled invitation mail is again eligible
under its original delivery ID and deadline.

The host owns shutdown order and in-flight jobs. Stop or drain workers using
the old configuration before removing the workflow registration. A shared
Laravel worker running with the feature disabled can mark an already queued
workflow advance as failed because the definition is absent. Re-enabling does
not retry failed workflows automatically. For a still-pending invitation with no
mail queued and time remaining, inspect the failure and use Laravel's
`workflow:retry` for that specific run after restoring the configuration.
Neither a retry nor a restart extends an invitation's deadline. Mail already
accepted by an external provider cannot be paused by Flint.


## Delegated Staff Profiles (`profile.StaffModule`)

`profile.StaffModule` provides an isolated, opt-in module for department managers and HR operators to view and update delegated fields of application employees without granting access to authentication credentials, MFA settings, roles, or the administrator directory.

### Registration

Install `profile.StaffModule` as an explicit module in `flint.New(cfg, ...)`:

```go
profile.StaffModule(profile.StaffOptions{
    ID:     "flint.staff-profiles",
    Path:   "/staff",
    Title:  "Staff",
    Titles: map[string]string{"ru": "Сотрудники"},
    Fields: []profile.Field{
        {Key: "job_title", Label: "Job title", Labels: map[string]string{"ru": "Должность"}, Required: true},
        {Key: "extension", Label: "Extension", Labels: map[string]string{"ru": "Внутренний номер"}},
    },
    List:      listManagedEmployees,
    Authorize: canEditEmployeeFields,
    Load:      loadEmployeeProfile,
    Validate:  validateEmployeeProfile,
    Save:      saveEmployeeProfile,
})
```

### Typed Fields, Sections, and `ProfileValues`

Both personal `profile.Editor` (under host login or `IndependentAuth`) and delegated `profile.StaffModule` share the typed profile schema:

- **Field kinds (`flint.ProfileFieldKind`)**:
  - `flint.ProfileText` (default when `Kind` is empty)
  - `flint.ProfileTextarea` (`Rows` optional)
  - `flint.ProfileSelect` (validated server-side against declared `Options []flint.ProfileOption`)
  - `flint.ProfileBoolean` (`bool`)
  - `flint.ProfileDate` (`go.laravel.com/date.Date`, wire format `YYYY-MM-DD`)
- **Sections (`profile.Section`)**: declare either flat `Fields` or grouped `Sections` (never both). Duplicate keys and reserved credential keys are rejected across all sections at startup.
- **Exact patch semantics (`flint.ProfileValues`)**:
  - `PATCH /settings/profile` (personal profile) and `PATCH <path>/{id}` (delegated staff profiles) preserve exact JSON patch semantics: omitted keys stay absent (`values.Has(k) == false`), JSON `null` clears (`values.IsNull(k) == true`), `false` stays `bool(false)`, and `""` stays empty `string`.
  - Native `POST /settings/profile` (`application/x-www-form-urlencoded`) remains supported for personal profiles alongside JSON `PATCH /settings/profile`.
- **Shared SDK v2 `<ProfileForm>`**: React and Vue both export `ProfileForm` from `@assurrussa/flint-react` / `@assurrussa/flint-vue` and `createProfileForm` (plus `diffProfileValues`, `formatProfileValue`, `groupProfileFields`) from `@assurrussa/flint-react/controllers` / `@assurrussa/flint-vue/controllers`, used by stock `ProfilePage`, `StaffProfilesPage`, and custom `ClientFS` bundles.

### Security & Audit Invariants

1. **Isolation from Personal Profile and Access Management**:
   - Lives in its own package (`internal/modules/staffprofiles/`) with its own Inertia page (`Flint/StaffProfiles`).
   - Removing the module removes all its routes, navigation links, and access.
   - A link to the administrator directory (`adminDirectoryUrl`) is exposed **only** when the administrator directory is installed and the current viewer passes `Access().CanManage`.
2. **Hard Credential & Access Denylist**:
   - Both startup validation and runtime `PATCH` handlers strictly reject identity, credential, MFA, session, and RBAC keys (`id`, `email`, `password`, `mfa`, `roles`, `owner`, `permissions`, `security_version`, `principal`, and `password_*`/`mfa_*`/`sso_*`/`token_*`/`recovery_*`/`role_*`/`permission_*` prefixes).
   - `List` and `Load` filter returned maps strictly to declared, authorized field keys.
3. **Per-Request Re-Authorization & CAS**:
   - `PATCH <path>/{id}` re-runs `Authorize(ctx, actor, targetID)` on every save. If the employee moved to another department, the actor lost permission, or `targetID` was swapped to another employee with the same version, the write is rejected (`403`/`404`) and nothing changes.
   - `Save` enforces optimistic compare-and-swap against `ExpectedVersion` (`flint.ErrStaffVersionConflict` → `409 Conflict` with fresh authorized values).
   - `RolePreview` forces all fields read-only and blocks `PATCH` with `403`.
4. **PII-Free Auditing & Events**:
   - When `Config.Journal` is configured, successful updates append a `staff_profile.updated` entry containing **only** `Actor`, `RecordID` (`TargetID`), `Revision`, and `Metadata["changed_keys"]` — `Before` and `After` snapshots are never populated.
   - Successful updates dispatch `flint.StaffProfileUpdated{ModuleID, Actor, TargetID, ChangedKeys}` via `go.laravel.com/event` with zero personal field values.


## Confirm an application action by email

Use `github.com/assurrussa/flint/otp` to confirm changes such as replacing a
contact address in a Laravel Go application. The host identifies the actor and
authorizes the action. The service owns the code, expiry, attempts and
single-use confirmation.

### Choose a sender

Pass `authmail.Laravel("resend")`, `authmail.Laravel("ses")`,
`authmail.FromConfig(smtpTransport)`, `authmail.Transport(from, smtpTransport)` or your own
`flint.AuthMailSender` as `authmail.OTPConfig.Sender`. Logging transports are rejected. The [Laravel mail
settings](admin-auth.md#configure-mail-and-server-services) apply to both the panel and host. You can
share a sender and keep separate outboxes. See the [combined example](../e2etest/auth_mail_laravel_test.go)
for a host confirmation and administrator email MFA in one application.

### Register the outbox

Create the mail outbox with `authmail.NewOTP` and pass it as `Outbox` in
`otp.New`. Choose a stable `Namespace` and use the same `TablePrefix` in
both configurations. Set `Digits: 8` for eight-digit codes. Register one
mail outbox and one OTP service **per table prefix** in
`laravel.Options.Packages`. If several namespaces share a prefix, create
one service per namespace and register just one. This shares the recipient
budget and installs each migration once.

Apply the migrations before starting the application.
Start `outbox.Run(app.Context(ctx))` with the
application's worker lifecycle and join it on shutdown. Use a stable
`APP_KEY` and keep previous keys through the lifetime of outstanding codes
and deliveries. Set an HTTPS `APP_URL` for the configured mail transport.

### Authorize and confirm the action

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
email. [Mail settings](admin-auth.md#configure-mail-and-server-services)
