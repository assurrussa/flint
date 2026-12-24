# Observability, queues and workflow monitors


This chapter covers: [Observability](#sql-inspector-and-application-telemetry), [Queue monitor](#queue-monitor), [Workflow monitor](#workflow-monitor).


## SQL Inspector and application telemetry

SQL Inspector displays timings for the current request on the page.
Telemetry aggregates measurements for the web process and the queue
worker separately.

### Try the starter

From the repository root, build the host assets with `make starter-assets`
if needed. Run `make starter-inspector-react` on port 17821 or
`make starter-inspector-vue` on port 17822. Append `PORT=8001` to change
the port. Each preview uses a temporary SQLite database. Sign in at
`/panel/login?lang=en` with the owner credentials printed at startup, open
`/panel/demo-orders` and [read the timings](#read-the-resource-list).
The preview enables extended telemetry in memory. For textfile export,
use the configured starter below.

For a [configured independent starter](../examples/starter/README.md#use-your-existing-starter)
with Access and the demo catalogue enabled, use one of these commands.

```sh
make starter-react
# Or stop the React server and run Vue.
make starter-vue
```

Open **Demo orders** at `/admin/demo-orders`, replacing `/admin` with your
`FLINT_BASE_PATH` if configured. Use the preview for an installation that
uses host login.

### Application telemetry

Create one monitor per process and install it before Laravel boots. The zero
mode leaves the application middleware and event listeners untouched. A
resource can opt into import measurements independently of its policies.

```go
monitorSvc := telemetry.New(telemetry.Config{
    Mode: telemetry.Extended, Connection: "catalog", Imports: true,
})
monitorSvc.Install(&options)
products.Import = operations.Import[Product]().
    Fields("sku", "name").MatchBy("sku").AllowCreate().
    Observe(monitorSvc.Imports())
```

Use `github.com/assurrussa/flint/telemetry` with `laravel.Options` and the
existing [import declaration](actions-and-data.md). Retain the application's
write policy, validation and queue settings. Remove `Observe` to stop
measuring this import. Set `Mode: telemetry.Off` to disable all observation.

* **Basic** times the global HTTP middleware chain through response
  preparation by status class. It excludes network transfer and later
  streaming. A worker counts each `queue.JobProcessed` outcome once, including
  failed attempts and retries. The first request or processed job attaches
  the configured writer pool (default if unnamed). A snapshot reads
  `sql.DB.Stats`, including waits and wait time, without running a query.
  Unavailable pools are omitted.
* **Extended** can also measure file reads, batch checks and writes. Reading
  excludes nested validation time. The row counter advances after commit for
  actual creates and updates. Rollbacks and replays of a saved receipt add
  no rows. Supply `L2` or `ARC` only when the cache already exposes cumulative
  stats. Each callback is read once per snapshot. Starter has no such native
  counters and installs no additional cache hooks.

Starter accepts `FLINT_TELEMETRY=off`, `basic` or `extended`. It defaults to
`extended` with an explicit `APP_ENV=local` or `development` and `off` elsewhere.
Set `FLINT_TELEMETRY_CONNECTION` to choose a pool and
`FLINT_TELEMETRY_IMPORTS=false` to omit import measurements in Extended.
Export is independent. With `FLINT_PROMETHEUS_DIR` empty there is no
textfile output. For a local web and worker pair, create a private directory
outside the web root, owned by the process user.

```sh
export FLINT_PROMETHEUS_DIR="$(mktemp -d)"
export FLINT_TELEMETRY=extended
printf '%s\n' "$FLINT_PROMETHEUS_DIR"
```

Start the configured starter in this shell. Visit the panel, wait five
seconds and open `flint-web.prom` in the printed directory for HTTP counts.
For job attempts and committed import rows, export the same two variables
in another terminal, using the printed directory. Run `go run . queue:work`
from `examples/starter`, queue an import and read `flint-worker.prom`.

A Laravel tick replaces
`flint-web.prom` and `flint-worker.prom` atomically at startup, every five
seconds and on shutdown. Use one directory per pair, with an absolute path,
mode `0700` and no symlink at that path. The files are owner-only. The host
controls collector access, network exposure and removal of stale files after
shutdown or opt-out. For an existing protected exporter use
`telemetry.WritePrometheus(w, monitor, worker)` from
`github.com/assurrussa/flint/telemetry`. Flint registers no
metrics endpoint. Labels are limited to process, status class, outcome,
phase and cache tier. SQL, table and job names, URLs, filters and record
identifiers stay out of the export.

### SQL Inspector

Inspector works independently of application telemetry. Configure the
same instance on `flint.Config` before constructing the panel and on
`laravel.Options` before boot. Register the permissions in the host
application. This production example selects one panel-relative page.

```go
i := inspector.New(inspector.Config{
    Enabled: true,
    Pages: map[string]inspector.Settings{
        "/orders": {Mode: inspector.Debug, Slow: 50 * time.Millisecond},
    },
    Authorize: func(r *web.Request, _ inspector.Scope) inspector.Access {
        if !flint.Can(r, "inspector.view") {
            return inspector.Access{}
        }
        if flint.Can(r, "inspector.debug") {
            return inspector.Access{Max: inspector.Debug, ProductionDebug: true}
        }
        return inspector.Access{Max: inspector.Detailed}
    },
})
cfg.Inspector = i
i.Install(&options)
```

Import `github.com/assurrussa/flint/inspector`. The server checks the policy
before measurement. A missing policy or `Enabled: false` disables everything,
including exceptions. Full Off adds no page wrapper or listener. With
exceptions, the existing Laravel `QueryListener` still receives all its
events. An unselected query only incurs a context lookup in the added
listener. A Basic-only setup needs no SQL listener.

Settings replace each other in order of increasing priority. Use `Default`,
then `Resources` by resource key, `Pages` by registered path template and
`Tables` by `inspector.Table{Page: "/orders", Key: "pending"}`. An explicit
Off suppresses that scope. `HideHeader` and `HideFooter` are independent.
The server caps every selection at the caller's `Max`. Development defaults
to Debug for authorized callers. Production defaults to Off and requires
both a scoped Debug setting and `ProductionDebug` for query details.

* **Basic** shows elapsed time from before shared page data through handler
  return, excluding later Inertia serialization and deferred work.
* **Detailed** adds the observed database dialect, elapsed SQL sum, number
  of queries and whether a COUNT was observed. If no COUNT was found and
  the SQL could not be fully recognized, the indicator shows an unknown
  result. Only successful Laravel
  query events inside the selection contribute. With no events there
  is no SQL summary.
* **Debug** adds individual durations and highlights queries at or above
  `Slow` (default 100 ms). Only recognized SELECT shapes can appear.
  Identifiers, literals and bindings are hidden. Unsupported statements
  contribute to totals only. A response carries at most 16 selections
  and 32 shapes per selection.

Model resources mark the selection automatically. For a custom table pass
`i.ForTable(r.Context(), "pending")` only to that table's read, including its
pagination and relations. Keep the original context for other work. Use a
fixed key, never a user value. This preserves the standalone DataGrid
boundary and never repeats the query. The report travels in Inertia flash
for the current response. Browser history does not restore old diagnostics.
When a newer access generation has been announced locally, Flint withholds
the report until the new access snapshot is ready. A replica cannot act on
a revocation it has not received. Use an authoritative host check for
policies requiring immediate cross-replica revocation.

Starter requires independent Flint login and Access for inspection.
The default `auto` mode enables it only with an explicit `APP_ENV=local` or
`development`. Grant `inspector.view` for summaries and also `inspector.debug`
for shapes. Sellers show Basic in the header only and products show Detailed
below the table only. Set `FLINT_SQL_INSPECTOR=off` to disable inspection.
Production keeps it off by default. The [Dokploy example](../examples/starter/README.md#deploy-the-starter-on-dokploy)
accepts `orders` for an explicit exception on `/demo-orders`.
Run `make test-telemetry test-browser-inspector` for both clients.

#### Read the resource list

On **Demo orders**, the badge beside the record count shows the page
preparation time and Go. It includes the database engine when observed,
for example **Go + SQLite**.
The SQL time below the pager covers queries during that preparation.
Adding the two times would count database work twice. Both measurements
exclude network transfer and browser rendering.

The SQL summary includes the number of observed queries and the COUNT
status. **Show queries** expands the available redacted shapes together.
It appears only when the server sends query details. The summary can count
more queries than it displays because the inspector omits unsupported
shapes and limits the number of examples.

This layout applies to built-in resource lists with a single table whose
key matches the resource. It respects the header and footer settings.
Other pages, reports with multiple tables or mismatched keys, and reports
whose placement settings require separate sections keep the original layout.

![React SQL Inspector on the order list](inspector-react.png)

![Vue SQL Inspector on the order list](inspector-vue.png)


## Queue monitor

`monitor.Queues(...)` is an optional panel module. It reports
counts of pending, delayed and reserved jobs for explicitly configured queues,
plus the oldest pending job's dispatch timestamp when the driver reports it.
It reads a snapshot on page load. It does not show job payloads, errors,
throughput or worker health, and does not purge queues or cancel workflows.

If the queue is empty but emails are late, [check the worker and scheduler](#check-the-queue-worker-and-scheduler).

In the starter, **Queues** is enabled by default with the separate Flint login
and Access. Set `FLINT_QUEUE_MONITOR=false` to hide it. The starter monitors
the default Laravel connection and queue, which in this mode defaults to
`database`. Run the normal starter migration to create the Laravel jobs
tables. Explicit `QUEUE_CONNECTION=sync` still executes jobs inline and
provides no queue counts. Hiding this monitor leaves the connection and
worker requirements unchanged. The monitor itself creates no tables.

For another application, declare the queues explicitly:

```go
monitor.Queues(monitor.QueueOptions{
    Targets: []monitor.QueueTarget{
        {Title: "Email", Connection: "database", Queue: "emails"},
    },
})
```

Omit the name of the connection or queue to use its Laravel default. Each
target must have a title. The `queues:view` permission grants visibility into
all configured targets: use this for operators, not tenant-specific access to
a shared queue. When a driver does not implement native queue sizing, or sizing
fails, the UI shows that status instead of reporting zero. Configuration and
backend errors are not sent to the browser. React and Vue use the same
Inertia contract. Flint checks the manifest at startup for
`Flint/Monitor/Queues` and, when any target enables `DatabaseJobs`,
`Flint/Monitor/QueueJobs`. Rebuild custom clients with the current SDK
before enabling these pages.

Run `go test -count=1 -run TestQueueMonitorHTTP ./e2etest` for the SQLite acceptance.
Set `FLINT_TEST_QUEUE_MONITOR_POSTGRES_URL` and
`FLINT_TEST_QUEUE_MONITOR_MYSQL_URL` to dedicated disposable databases and run
`go test -count=1 -run TestQueueMonitorDatabases ./e2etest` to cover both SQL drivers.
For `TestQueueJobControl`, set `FLINT_TEST_QUEUE_CONTROL_POSTGRES_URL` and
`FLINT_TEST_QUEUE_CONTROL_MYSQL_URL` to a second pair of initially empty test
databases. The suites install different Laravel queue migrations; do not point
them at the same database.

### Check the queue worker and scheduler

If email arrives late but the queue is empty, check when a worker last
completed a small scheduled job. Track the scheduler separately. A missing
job can mean it was never dispatched, or that no worker processed it.

The [optional host example](../examples/health/widget.go) reads one stored
report from [Health for Laravel Go](https://github.com/spatie/laravel-health-go/tree/v0.1.3).
It uses the built-in [dashboard list](ui-components.md#add-a-metric-beside-the-shortcut)
on [React](health-react.png) and [Vue](health-vue.png). You can use the
widget without enabling the queue monitor.

| Dashboard result | Where to look |
| --- | --- |
| No data | Wait for the first report. Check that the web and command processes share the same cache. |
| No fresh data | Check when the reporter last ran. An expired success disappears. |
| Job delayed or missing | Check the backlog, worker and queue name. A delay alone cannot tell you why the heartbeat is late. |
| No recent signal | Check the scheduler and the shared cache. |
| No reliable result | Check the registration and server logs. A missing, skipped or crashed check gives no proof of health. |

#### Add the widget to a host

1. In your application, run `go get github.com/spatie/laravel-health-go@v0.1.3`.
   Copy [widget.go](../examples/health/widget.go) into a local `healthpanel`
   package. Import the Health dependency as `health`.
2. Register both checks with the same names in the web, scheduler and worker
   processes. The host owns their [shared cache](https://laravel.com/go/docs/cache#the-database-store)
   and [queue](https://laravel.com/go/docs/queues). For a database setup, use
   `CACHE_STORE=database`, `QUEUE_CONNECTION=database` and run the normal
   host migrations for the cache and queue tables.

```go
opts.Packages = append(opts.Packages, health.New(func(cfg *health.Config) {
    cfg.Checks = []health.Registration{
        health.Register("Queue", health.QueueCheck{MaxAge: 5 * time.Minute}),
        health.Register("Schedule", health.ScheduleCheck{MaxAge: 2 * time.Minute}),
    }
}))
```

3. Add `healthpanel.Module(canViewOperations, 2*time.Minute)` to your Flint
   shell. Supply a host policy of type `func(*web.Request) error`. A denial
   skips the read. Opening the dashboard never dispatches a job, runs a
   check or sends a notification. Only the two known states, the report
   time and its age at page load reach the page.
4. Add these commands to the host's [schedule](https://laravel.com/go/docs/scheduling).
   Run the worker on the default queue. Run `health:check --no-notification`
   every minute in a separate reporting process so a stopped scheduler
   can still be detected.

```go
s.Command("health:queue-check-dispatch-jobs").EveryMinute()
s.Command("health:schedule-check-heartbeat").EveryMinute()
```

**Last check** is the report completion time in UTC. Reload for a new
reading. The report expires after two minutes in this example, independently
of the five-minute [queue heartbeat](https://github.com/spatie/laravel-health-go/blob/v0.1.3/docs/available-checks/queue.md).
If you schedule the reporter with the probes, a scheduler outage also stops
new reports. The page then shows **No fresh data**.

To disable the widget, omit its module. Existing monitors, checks, stored
results and personal layout choices belong to the application. Run
`make test-health` in the Flint checkout to exercise both clients, a stopped
worker, a missed scheduler signal and recovery on temporary SQLite.

### Inspect a database queue

In the starter, click a queue name to see its jobs (50 per page): database row
ID, safe task category, status, eligibility time and attempt count. No raw job
arguments, trace context, mail addresses or errors are exposed. A depth
snapshot is not a worker heartbeat. Redis, sync and custom drivers keep their
existing depth-only behavior.

A host opts in with `DatabaseJobs: true` **only** for a target backed by the
unmodified Laravel database queue driver. Laravel doesn't expose a general job
enumeration API; Flint inspects that driver's configured jobs table on its
writer, not a parallel queue. For workflow links pass the **same**
`*WorkflowMonitorConfig` used by the installed workflow monitor in the target's
`Workflows` field. Without it, no run IDs, links or cleanup actions appear.
Both `workflows:view` and the configured scenario/run policy are enforced.

A delayed `laravel.workflow.advance` can remain after the workflow has
completed: it was scheduled earlier, and the worker will have nothing left to
advance. The owner may explicitly confirm removal of **one standalone wake-up
for a completed, visible native database workflow**. Removing the wake-up
does not delete or cancel the run. The handler checks the owner, queue scope,
current row and immutable completed state again. Inside the writer transaction it locks
the authoritative ownership record before the queue row, then deletes the unreserved
row and records an audit entry in one writer transaction. A repeat or a
concurrent worker reservation returns a conflict. Active, failed, missing,
cancelled, reserved, batched and unknown tasks cannot be removed; named queue
databases are read-only to avoid non-atomic cross-database audit writes.

Run `go test -count=1 -run TestQueueJobControl ./e2etest` with the same two dedicated
database URLs above for the SQLite/PostgreSQL/MySQL HTTP and audit scenarios.

On the jobs page, **Eligible from** is the earliest time a listening worker can take the task, not a guaranteed start time. Delayed tasks show the estimated time remaining when the page loads. The clients display the instant in the browser's time zone and retain UTC on the time element. Custom client bundles must include the declared queue pages; rebuild with the current SDK.

### Add an existing Outbox

Pass `Snapshots` in `monitor.QueueOptions` to `monitor.Queues` to add a read-only
comparison on the same **Queues** page. This does not register Outbox, start a
worker, inspect jobs, or change the native queues or their actions. It uses the
existing `queues:view` permission. Pass only sources that all queue viewers are
allowed to see. The full Dokploy starter shows the running upload finalizer’s
real Outbox counts while video is enabled. The plain starter stays
Laravel-only, except that its opt-in loopback SQLite monitoring demo can
show a row labeled as a synthetic Outbox fixture.

A host that already has an Outbox v0.17 service can project its `QueueStats`
through a callback, without adding an Outbox dependency to Flint:

```go
import (
    "context"
    "time"

    "github.com/assurrussa/flint"
    "github.com/assurrussa/outbox/outbox"
)

func queueModule(stats outbox.Stats) flint.Module {
    return monitor.Queues(monitor.QueueOptions{
        Targets: []monitor.QueueTarget{{Title: "Default queue"}},
        Snapshots: []monitor.QueueSnapshotSource{{
            Backend: "Outbox",
            Title: "Email delivery",
            Read: func(ctx context.Context) (monitor.QueueSnapshot, error) {
                s, err := stats.QueueStats(ctx)
                if err != nil {
                    return monitor.QueueSnapshot{}, err
                }
                var oldest time.Time
                for _, group := range s.ByCapability {
                    if group.Available > 0 && group.OldestAvailableAt.IsZero() {
                        oldest = time.Time{} // at least one ready group has unknown age
                        break
                    }
                    if !group.OldestAvailableAt.IsZero() &&
                        (oldest.IsZero() || group.OldestAvailableAt.Before(oldest)) {
                        oldest = group.OldestAvailableAt
                    }
                }
                return monitor.QueueSnapshot{
                    Ready: &s.Available, Active: &s.Processing, OldestEligibleAt: oldest,
                }, nil
            },
        }},
    })
}
```

On Laravel Go v0.5.0 Flint reads the native driver's `Sizes`: ready maps to
pending, active to reserved, oldest ready to the pending job's dispatch
timestamp when available. On Outbox, ready maps to available, active to
processing, and oldest ready to the availability timestamp. These timestamps
are labeled separately as **Dispatched at** and **Eligible since**. A job may
be dispatched long before it becomes eligible, so the table does not treat
these timestamps as a comparable waiting age or a worker heartbeat. Unknown
counts and backend failures show **Unavailable**, while a reported zero stays
zero. The source callback should honor the remaining two-second shared deadline.


## Workflow monitor

`monitor.Workflows(config)` is an opt-in panel module. It reads the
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

For the HTTP acceptance with SQLite, run `go test -count=1 -run TestWorkflowMonitorHTTP ./e2etest`.
Set `FLINT_TEST_WORKFLOW_MONITOR_POSTGRES_URL` and
`FLINT_TEST_WORKFLOW_MONITOR_MYSQL_URL` to two dedicated empty test databases to
exercise the same native journal and permission checks on those engines.
Run `go test -count=1 -run '^TestWorkflowMonitorSummary$' ./e2etest` for the summary;
`FLINT_TEST_WORKFLOW_SUMMARY_POSTGRES_URL` and
`FLINT_TEST_WORKFLOW_SUMMARY_MYSQL_URL` supply separate disposable journal
databases for that test.
