# Workflow monitor

`flint.WorkflowMonitor(config)` is an opt-in panel module. It reads the
application's native Laravel workflow store; it creates no tables, dispatches
no jobs, and does not expose Retry or Cancel.

In the starter, **Workflows** is enabled by default with the separate Flint
login and Access, using Laravel's database journal unless configured otherwise.
Run the normal starter migration, then open **Workflows** in the sidebar.
Set `FLINT_WORKFLOW_MONITOR=false` to hide it. The starter exposes the administrator invitation
scenario. Monitoring does not switch invitations on. You can inspect existing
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

The same server-rendered views are accessible from React and Vue without a new
SDK release. The module does not require queues, invitations, or a mail provider
to be enabled to read the store.

For the HTTP acceptance with SQLite, run `go test -count=1 -run TestWorkflowMonitorHTTP .`.
Set `FLINT_TEST_WORKFLOW_MONITOR_POSTGRES_URL` and
`FLINT_TEST_WORKFLOW_MONITOR_MYSQL_URL` to two dedicated empty test databases to
exercise the same native journal and permission checks on those engines.

Custom clients must include `Flint/Monitor/Workflows`. Rebuild with the current Flint SDK when enabling the monitor.
