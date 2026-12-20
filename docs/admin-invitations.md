# Administrator invitation workflow

The optional [`workflows/admininvite`](../workflows/admininvite) package connects an invitation lifecycle to the
native Laravel Go workflow engine. It is not installed by default. It does not
register browser routes, create credentials, assign roles, or send mail
on its own.

## Install and connect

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

## Independent Flint panel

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
applications pass `flint.IndependentAuth(flint.IndependentAuthConfig{Invitations: true, ...})`, install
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

### Recover one missing workflow from the panel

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

### Resend the existing invitation email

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

### Turning invitations off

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

<details lang="ru">
<summary>Как пригласить администратора при независимом входе</summary>

Включите приглашения в `flint.IndependentAuthConfig`, подключите процесс `admininvite` и
запустите воркер Laravel. Приглашение выдаёт владелец панели. После принятия приглашённый
участник проходит обычный вход и проверку второго фактора.

</details>
