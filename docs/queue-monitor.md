# Queue monitor

`flint.QueueMonitor(...)` is an optional read-only panel module. It reports
counts of pending, delayed and reserved jobs for explicitly configured queues,
plus the oldest pending job's dispatch timestamp when the driver reports it.
It reads a snapshot on page load. It does not show job payloads, errors,
throughput or worker health, and does not retry, cancel or purge jobs.

In the starter, **Queues** is enabled by default with the separate Flint login
and Access. Set `FLINT_QUEUE_MONITOR=false` to hide it. The starter monitors
the default Laravel connection and queue, which in this mode defaults to
`database`. Run the normal starter migration to create the Laravel jobs
tables. Explicit `QUEUE_CONNECTION=sync` still executes jobs inline and
provides no queue counts. The monitor itself creates no tables.

For another application, declare the queues explicitly:

```go
flint.QueueMonitor(
    flint.QueueMonitorTarget{Title: "Email", Connection: "database", Queue: "emails"},
)
```

Omit the name of the connection or queue to use its Laravel default. Each
target must have a title. The `queues:view` permission grants visibility into
all configured targets: use this for operators, not tenant-specific access to
a shared queue. When a driver does not implement native queue sizing, or sizing
fails, the UI shows that status instead of reporting zero. Configuration and
backend errors are not sent to the browser. The same view works with React and Vue.

Run `go test -count=1 -run TestQueueMonitorHTTP .` for the SQLite acceptance.
Set `FLINT_TEST_QUEUE_MONITOR_POSTGRES_URL` and
`FLINT_TEST_QUEUE_MONITOR_MYSQL_URL` to dedicated disposable databases and run
`go test -count=1 -run TestQueueMonitorDatabases .` to cover both SQL drivers.
