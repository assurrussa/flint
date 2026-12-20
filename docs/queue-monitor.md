# Queue monitor

`flint.QueueMonitor(...)` is an optional panel module. It reports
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
flint.QueueMonitor(flint.QueueMonitorOptions{
    Targets: []flint.QueueMonitorTarget{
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

Run `go test -count=1 -run TestQueueMonitorHTTP .` for the SQLite acceptance.
Set `FLINT_TEST_QUEUE_MONITOR_POSTGRES_URL` and
`FLINT_TEST_QUEUE_MONITOR_MYSQL_URL` to dedicated disposable databases and run
`go test -count=1 -run TestQueueMonitorDatabases .` to cover both SQL drivers.
For `TestQueueJobControl`, set `FLINT_TEST_QUEUE_CONTROL_POSTGRES_URL` and
`FLINT_TEST_QUEUE_CONTROL_MYSQL_URL` to a second pair of initially empty test
databases. The suites install different Laravel queue migrations; do not point
them at the same database.

## Check the queue worker and scheduler

If email arrives late but the queue is empty, check when a worker last
completed a small scheduled job. Track the scheduler separately. A missing
job can mean it was never dispatched, or that no worker processed it.

The [optional host example](../examples/health/widget.go) reads one stored
report from [Health for Laravel Go](https://github.com/spatie/laravel-health-go/tree/v0.1.3).
It uses the built-in [dashboard list](dashboard.md#add-a-metric-beside-the-shortcut)
on [React](health-react.png) and [Vue](health-vue.png). You can use the
widget without enabling the queue monitor.

| Dashboard result | Where to look |
| --- | --- |
| No data | Wait for the first report. Check that the web and command processes share the same cache. |
| No fresh data | Check when the reporter last ran. An expired success disappears. |
| Job delayed or missing | Check the backlog, worker and queue name. A delay alone cannot tell you why the heartbeat is late. |
| No recent signal | Check the scheduler and the shared cache. |
| No reliable result | Check the registration and server logs. A missing, skipped or crashed check gives no proof of health. |

### Add the widget to a host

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

<details lang="ru">
<summary>Как проверить, работает ли обработчик пустой очереди</summary>

Отправляйте контрольное задание по расписанию и проверяйте отдельно
сигнал планировщика. Если отчёт Health устарел, проверьте процесс,
который запускает `health:check`, и общий кеш. Свежий отчёт с опоздавшим
заданием — повод проверить очередь, нагрузку и обработчик.

</details>

## Inspect a database queue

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

Run `go test -count=1 -run TestQueueJobControl .` with the same two dedicated
database URLs above for the SQLite/PostgreSQL/MySQL HTTP and audit scenarios.

On the jobs page, **Eligible from** is the earliest time a listening worker can take the task, not a guaranteed start time. Delayed tasks show the estimated time remaining when the page loads. The clients display the instant in the browser's time zone and retain UTC on the time element. Custom client bundles must include the declared queue pages; rebuild with the current SDK.

## Add an existing Outbox

Pass `Snapshots` in `flint.QueueMonitorOptions` to `flint.QueueMonitor` to add a read-only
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
    return flint.QueueMonitor(flint.QueueMonitorOptions{
        Targets: []flint.QueueMonitorTarget{{Title: "Default queue"}},
        Snapshots: []flint.QueueSnapshotSource{{
            Backend: "Outbox",
            Title: "Email delivery",
            Read: func(ctx context.Context) (flint.QueueSnapshot, error) {
                s, err := stats.QueueStats(ctx)
                if err != nil {
                    return flint.QueueSnapshot{}, err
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
                return flint.QueueSnapshot{
                    Ready: &s.Available, Active: &s.Processing, OldestEligibleAt: oldest,
                }, nil
            },
        }},
    })
}
```

On Laravel Go v0.4.0 Flint reads the native driver's `Sizes`: ready maps to
pending, active to reserved, oldest ready to the pending job's dispatch
timestamp when available. On Outbox, ready maps to available, active to
processing, and oldest ready to the availability timestamp. These timestamps
are labeled separately as **Dispatched at** and **Eligible since**. A job may
be dispatched long before it becomes eligible, so the table does not treat
these timestamps as a comparable waiting age or a worker heartbeat. Unknown
counts and backend failures show **Unavailable**, while a reported zero stays
zero. The source callback should honor the remaining two-second shared deadline.

<details lang="ru">
<summary>Где проверить ожидающие и зарезервированные задания</summary>

В `flint.QueueMonitor` укажите нужные очереди Laravel Go. Сравните счётчики ожидающих,
отложенных и зарезервированных заданий до и после запуска воркера. По одному снимку очереди
нельзя судить о состоянии процесса.

</details>
