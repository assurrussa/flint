# Workflow monitor

`flint.WorkflowMonitor(config)` is an opt-in panel module. It reads the
application's native Laravel workflow store; it creates no tables, dispatches
no jobs, and does not expose Retry or Cancel.

In the starter, **Workflows** is enabled by default with the separate Flint
login and Access, using Laravel's database journal unless configured otherwise.
Run the normal starter migration, then open **Workflows** in the sidebar.
Set `FLINT_WORKFLOW_MONITOR=false` to hide the screen. This leaves the
workflow store, migrations, invitation routes and recovery schedule unchanged.
The starter exposes the administrator invitation scenario. You can inspect existing
runs even with invitation issuance disabled.

- `workflows:view` grants access to the list and steps of configured scenarios.
- `workflows:errors:view` adds a diagnostics view. This also requires
  `workflows:view`. It displays a diagnostic code and the run ID for correlation
  with application logs, not the original exception or stack trace. The opaque
  run ID is already present in the regular detail link.

For custom applications, configure `WorkflowMonitorConfig.Scenarios` as a
map from native workflow names to trusted display titles, optional static step
labels, and optional exact, explicitly safe error messages. Unknown step names
are replaced by numbered labels; the panel never serializes inputs, step
output, attributes, tokens, stack traces, or unrecognized error text. Safe
error labels can be shown to viewers; keep personal data out of those labels.
Only pending or waiting runs show a scheduled wake time, if one is set. A
cancelled run shows its status, not its cancellation reason. A pending
step's previous failed attempt is not reported as a terminal failure.

Each list reads at most the newest 50 records for each configured scenario and
shows up to 50 visible runs in reverse chronological order. A host with a
shared store can supply `AllowRun` to restrict both listing and direct links
for the authenticated host principal. Without this restriction, the module
is an application-wide monitor for the configured scenarios; do not delegate
it to tenant users without appropriate scoping. As the source is Laravel's
journal, an invitation step finishing does not mean the recipient got the email.

The starter's **Workflow summary** includes each visible scenario, even one
with zero runs. Switch between 24 hours and 7 days. The counts reflect the
**current** status of runs created in that rolling UTC window, not status
transitions during it. They are calculated from retained rows in Laravel's
journal; pruning can reduce the numbers. This view does not change retention.
A scenario link opens its latest retained runs (up to 50, across all dates).

A host can opt in with `WorkflowMonitorConfig.DefaultJournalSummary: true` only
when it uses Laravel's built-in, unprefixed database workflow store (no
`Options.WorkflowStore` override). The aggregate runs on Laravel's writer for
`DB_WORKFLOW_CONNECTION` or the default DB, just like the journal. There is no
summary for memory, custom journals, or a policy with `AllowRun`: Flint
cannot safely turn an opaque per-run callback into an SQL predicate in those
cases. The normal run list and detail remain available under their existing
access rules.

React and Vue render the same Inertia page. Flint checks for
`Flint/Monitor/Workflows` in the client manifest at startup. Rebuild custom
clients with the current SDK before enabling the monitor. Reading the store
requires no queues, invitation module or mail provider.

For the HTTP acceptance with SQLite, run `go test -count=1 -run TestWorkflowMonitorHTTP .`.
Set `FLINT_TEST_WORKFLOW_MONITOR_POSTGRES_URL` and
`FLINT_TEST_WORKFLOW_MONITOR_MYSQL_URL` to two dedicated empty test databases to
exercise the same native journal and permission checks on those engines.
Run `go test -count=1 -run '^TestWorkflowMonitorSummary$' .` for the summary;
`FLINT_TEST_WORKFLOW_SUMMARY_POSTGRES_URL` and
`FLINT_TEST_WORKFLOW_SUMMARY_MYSQL_URL` supply separate disposable journal
databases for that test.

<details lang="ru">
<summary>Как посмотреть ход фонового процесса</summary>

Подключите `flint.WorkflowMonitor` к журналу Laravel Go и укажите доступные сценарии.
Монитор показывает состояние процесса. За выполнение, повторы и сроки хранения записей
отвечает приложение.

</details>
