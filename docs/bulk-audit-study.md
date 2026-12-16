# Bulk history experiment

Keep the synchronous resource journal for interactive edits. If an import
needs immediate history, investigate batching inside Laravel Go Audit first.
Use an outbox only when the product can expose a pending history state and
the operator can retry failed projections. This experiment ships no importer,
worker, production schema or new history mode.

## Reproduce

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

- Keep the parser independent of database selection. A future import must
  follow the resource connection, including its receipt, events and versions.
  Current import apply still requires its supported local journal transaction.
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
