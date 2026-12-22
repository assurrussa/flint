# Measuring bulk history

## Current implementation

[BatchVersions](../docs/resource-history.md#group-version-inserts-during-bulk-writes)
uses [Laravel Go Audit](https://github.com/assurrussa/laravel-go-audit/blob/da0f794f785ed2777b5f3478846728aab18f59ea/batch.go).
Both paths record individual headers and actual generated IDs. The opt-in
path groups version inserts in the resource transaction, bounding each SQL
statement by the number of parameters and encoded bytes. A change to
1,000 previously audited records with small snapshots took 3,002 SQL
commands for individual inserts and 2,012 for grouped inserts in the
journal-only benchmark on SQLite, PostgreSQL and MySQL. This includes
transaction boundaries. Large snapshots may require more statements.

For an end-to-end comparison, use the following command from the Flint root.
SQLite uses a temporary file. Set `FLINT_BENCH_IMPORT_POSTGRES_URL` and
`FLINT_BENCH_IMPORT_MYSQL_URL` to **empty disposable databases** to include
the corresponding servers. The study creates tables and leaves the external
catalogues available for inspection. Use fresh databases for each invocation.

```sh
FLINT_MEASURE_IMPORT=1 go test ./benchmarks -run '^TestImportVersionTimings$' -v -count=1 -timeout=35m
```

The [timing test](../benchmarks/import_versions_test.go) alternates two
resources on one business writer and a separate SQLite panel. Each updates
all 1,000 rows. Timing includes CSV preview, verification, model writes,
the full journal, receipt and commit. Queue wait and HTTP rendering are
outside this test. After warming each path once, it prints the median, maximum
and all seven samples. For tail latency, collect a larger independent sample.
Repeat on the deployment hardware with representative record sizes, indexes
and concurrency. Batching remains disabled by default.

### Local import measurements

One development run with Laravel Go 0.4.0 and Audit `da0f794` produced the
following elapsed times in seconds for 1,000 updates. Each cell gives the
median and maximum of seven samples. The panel used SQLite. PostgreSQL
and MySQL ran in local disposable containers.

| Business writer | Individual versions, median / max | Grouped versions, median / max |
| --- | ---: | ---: |
| SQLite | 1.337 / 4.126 | 1.012 / 3.696 |
| PostgreSQL | 27.251 / 31.312 | 22.774 / 32.276 |
| MySQL | 10.141 / 77.421 | 9.948 / 48.339 |

Other builds ran on the same host during this measurement. The spread,
especially on MySQL, exceeds the difference between the medians. Use
these numbers as a reproducibility check. Measure again on an idle host
before estimating throughput or choosing a default for a deployment.

### Check the allocation cost

Run the journal benchmark from Laravel Go Audit with disposable
`AUDIT_POSTGRES_URL` and `AUDIT_MYSQL_URL` databases. The following command
exercises each combination once. Increase the repetition count before
using percentile estimates.

```sh
go test -count=1 -timeout=45m -run '^$' -bench '^BenchmarkAppend$' -benchtime=1x -benchmem .
```

The matrix covers 1, 25, 100, 1,000 and 5,000 rows for creates, updates and
updates with 4 KiB of snapshot data. On all three engines, 1,000 creates
went from 2,002 to 1,012 SQL commands. Fewer calls can still allocate more
memory in the driver. The 4 KiB case for 1,000 updates gave these cumulative
allocations in one run with Laravel Go 0.4.0. These figures do not measure
peak resident memory or the size of the bounded buffer.

| Business writer | Individual versions, MB | Grouped versions, MB |
| --- | ---: | ---: |
| SQLite | 21.1 | 20.5 |
| PostgreSQL | 40.3 | 62.4 |
| MySQL | 22.0 | 47.5 |

Keep individual writes for snapshot-heavy resources until measuring the
allocation cost and transaction latency on representative data.

## Original prototypes

The following comparison predates the production batch method. Only the
scalar path below uses the complete journal. The prototypes live solely
in test code.

### Reproduce

```sh
GOMAXPROCS=3 go test ./benchmarks -count=1 -bench . -benchtime=5x
```

One local run on a Mac with Apple M5 Pro, file-backed SQLite and five
iterations per case gave these means. Each case uses a fresh database.
Commit time includes the business update, receipt and transaction commit.
Total time includes immediate projection for the outbox. Real queue wait and
worker startup are additional delays.

| Operation | Rows | Commit (ms) | Total (ms) | Versions visible at commit |
| --- | ---: | ---: | ---: | --- |
| Audit Journal.Append per row | 1,000 | 29.04 | 29.04 | Yes |
| Synchronous prototype in groups of 100 | 1,000 | 2.90 | 2.90 | Yes |
| One outbox payload and grouped projection | 1,000 | 0.61 | 3.10 | No |
| Derived URL recalculation, receipt only | 50,000 | 12.53 | 12.53 | None |

The first three cases run the same price update in one transaction. Each
entity gets one event and one version containing JSON before and after.
The outbox captures both values at write time. Its projector never rereads
live product prices. A failed synchronous insert rolls back the edit and
receipt. A failed projection leaves the committed edit and payload available
for retry. Projection inserts and payload deletion commit together.

Only the first case uses Laravel Go Audit. The two prototypes use simplified
tables without the full indexes, lifecycle tracking, validation, masking,
scope or authorization work of the real journal. These numbers measure
different amounts of work. They cannot predict production throughput or
justify bypassing the journal contract. The URL case has a different
workload and cannot restore individual rows.

## Boundaries for further work

- Keep the parser independent of database selection. [Queued imports](../docs/background-operations.md#applying-on-another-database)
  store rows, receipts, events, versions and the technical outcome in the same
  business transaction. Publication in the panel can follow later.
- A technical job may use a receipt alone only with explicit authorization
  and an explicit decision to forgo per-record recovery. In this test each
  command has fixed inputs, so a unique run ID and command mode suffice.
  Production deduplication needs a scoped key and a digest of the full
  request. Concurrent replays must return the original durable result.
- Keep receipts and journal retention independent of inbox cleanup. Removing
  a personal notification must never enable a second application.
- Before rollout, repeat with real audit semantics, realistic field sizes,
  concurrent writers, PostgreSQL and MySQL. Measure lock duration, storage,
  retry behavior, queue lag and ordered recovery after a worker restart.
