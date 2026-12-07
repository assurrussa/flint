# Queue monitor

`flint.QueueMonitor(...)` is an optional read-only panel module. It reports
counts of pending, delayed and reserved jobs for explicitly configured queues,
plus the oldest pending job's dispatch timestamp when the driver reports it.
It reads a snapshot on page load. It does not show job payloads, errors,
throughput or worker health, and does not retry, cancel or purge jobs.

In the starter, set `FLINT_QUEUE_MONITOR=true`, `FLINT_INDEPENDENT_AUTH=true`
and `FLINT_ACCESS=true`, then open **Queues** in the sidebar. The starter shows
the default Laravel connection and queue. A `sync` connection executes jobs
inline and does not provide queue counts. To monitor the database driver, use
`QUEUE_CONNECTION=database` and install the normal Laravel jobs tables first.
The starter registers the Laravel jobs migration when administrator
invitations are enabled. The monitor itself creates no tables.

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
