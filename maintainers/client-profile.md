# Profile Flint locally

Run `make profile` from the repository root after installing the Starter
browser test dependencies and Chromium. This opt-in command runs local
fixtures, builds the Starter once and measures both embedded clients.
For a short smoke test, use fewer samples.

```sh
FLINT_REPORT_DIR="$PWD/.cache/reports" FLINT_PROFILE_SAMPLES=2 make profile
python3 -B scripts/profile_flint.py --only server --samples 20
python3 -B scripts/profile_flint.py --only import --samples 20
python3 -B scripts/profile_flint.py --only client --samples 20
```

Each run prints a unique directory under `FLINT_REPORT_DIR` or the system
temporary directory. `samples.json` contains individual observations.
`summary.json` includes counts, medians and nearest-rank p95 values. The
default is 20 samples per scenario. With fewer than 20, p95 is the maximum.
Compare repeated runs on the same machine under similar load. There is no
wall-clock pass threshold.

| Series | Measurement |
| --- | --- |
| `http/list` | An in-process HTTP request to a panel with 1, 25 or 100 tasks. `cold` is the first GET on a newly seeded app with a ready access snapshot. `warm` is the next GET on that instance. Application setup and network time are excluded. |
| `http/related` | After a 100-row list with a request-scoped lookup, open the edit form and save a different owner through the scoped `belongs_to` selector. The follow-up GET checks the new label outside the timed interval. |
| `import/sqlite` | Preview and apply a 1,000-row CSV on a separate SQLite catalogue. Compare ordinary version writes and `History.BatchVersions()`. Exclude one warmup of each and alternate the order. The apply phase includes validation, history, receipt and commit. No queue wait is involved. |
| `redis` | If `FLINT_TEST_REDIS_SOCKET` names a disposable Redis Unix socket, time one PING and one Flint access-bus PUBLISH per sample after a warmup. Each command has its own count and round-trip time. The isolated channel has no subscribers. This probe excludes snapshot loading and propagation. Missing and unreachable sockets are recorded as `not-configured` and `unavailable` respectively. |
| `client/react` and `client/vue` | Direct Chromium visits with HTTP caching disabled. Record decoded HTML and JavaScript bytes, script count, time to first byte, DOMContentLoaded and elapsed time until the test observes the expected control or record. Times start at navigation and include browser and test overhead. |

`wall_ms` measures the whole operation. `sql_ms` sums Laravel Go
`db.ExecutedQuery.Duration` for successful statements, including time
until result rows close. The import listener covers both connections.
SQL time may overlap other work. Do not subtract it from elapsed time to
estimate CPU time. HTTP `bytes` counts the response body, including the
Inertia document for an initial GET. Browser script sizes describe a
different payload.

The [list policy fixture](../docs/access.md#measure-list-policies) compares
`plain`, `per-check` and `once`. For 100 rows the latter two must retain
203 and 4 SQL statements on the warm list, with an update and a delete
check per row in both cases. `policy_calls` includes non-row decisions,
while `row_checks_per_row` counts update and delete checks on records.

For each Go suite the report includes CPU and heap profiles. These cover
the whole test process, including fixture setup and warmups. The test
binaries live in a temporary directory until the run ends. Set `report`
to the printed run directory to inspect these files.

```sh
go tool pprof -top "$report/server.cpu.pprof"
go tool pprof -top -inuse_space "$report/import.heap.pprof"
```

To reuse a prebuilt Starter, set `FLINT_TEST_STARTER_BIN` to its
absolute path and
`FLINT_TEST_BROWSER_ASSETS_READY=1` after building the matching assets.
The runner starts the Starter with its own database, local storage and
memory cache. It ignores host application settings such as `FLINT_BASE_PATH`,
`FLINT_MFA_MODE` and `FLINT_DEMO_CATALOG`. Use `FLINT_REACT_PORT` and
`FLINT_VUE_PORT` to override the local browser test ports.

## Measure observation overhead

See [SQL Inspector and application telemetry](../docs/monitoring-and-observability.md) for the setup.

```sh
go test -p=1 -count=3 -benchmem -benchtime=500ms -run '^$' \
  -bench '^Benchmark(InspectorDocument|Listener|ImportPreviewTelemetry)$' \
  ./inspector . ./internal/laravelmodel
```

These are local medians of three runs on Apple M5 Pro, Darwin arm64,
Go 1.27.5. Listener measures one event with an existing host listener.
HTML includes the panel, two SQLite grids (one with COUNT), an external
source and document serialization. Baseline has no Inspector configuration.
Off explicitly disables it and exception enables it only elsewhere. Preview
measures a 129-row CSV in batches of 64, 64 and 1. Small variations between
runs are expected. Recheck on the application workload before setting budgets.

| Operation and mode | ns/op | B/op | Allocations/op |
| --- | ---: | ---: | ---: |
| Listener, baseline | 1.638 | 0 | 0 |
| Listener, off | 1.637 | 0 | 0 |
| Listener, exception | 3.397 | 0 | 0 |
| Listener, detailed | 135.9 | 64 | 1 |
| Listener, debug | 657.4 | 332 | 9 |
| HTML, baseline | 115462 | 89815 | 731 |
| HTML, off | 114468 | 89537 | 729 |
| HTML, exception | 114636 | 89644 | 732 |
| HTML, basic | 125666 | 97088 | 804 |
| HTML, detailed | 129407 | 100922 | 831 |
| HTML, debug | 139502 | 111130 | 866 |
| Preview, off | 657066 | 1470037 | 7773 |
| Preview, basic | 653333 | 1469897 | 7773 |
| Preview, extended | 644367 | 1470031 | 7773 |

## Profile an order list

From the repository root, run `make profile-orders` with Go, Python 3,
Docker and local images `postgres:17-alpine` and `mysql:8.4`. It starts
disposable servers on loopback with normal write durability. It creates
its own databases and ignores the application's connection settings.

```sh
FLINT_REPORT_DIR="$PWD/.cache/reports" FLINT_PROFILE_SAMPLES=60 make profile-orders
```

Open `orders.json` in the printed directory. Each series contains the
individual samples, median, nearest-rank p95 and the executed plans for
the page, seller lookup and optional count. The default is 40 samples
after three warmup requests. Check the SQL count first. One seller query
should cover the whole page.

The fixture serves 100,000 orders through a Laravel Go model and a
read-only Flint resource. Each of four organizations has 251 sellers.
One organization has 6,250 paid orders. Each page contains up to 50 rows
sorted by `placed DESC, id ASC`. Page 101 starts within a group of tied
timestamps. The cursor and offset must return the same IDs in the same order.

### What the index changed

The first pass has only primary keys. The second adds an index on
`(organization_id, status, placed DESC, id ASC)` and refreshes the
optimizer statistics. Use [the doctor check](../docs/cli.md#check-the-leading-columns-of-an-index)
to inspect a candidate prefix on the default writer.

These ranges are the p95 times in milliseconds from two local runs of 60
requests per case on macOS arm64 with Go 1.27.5, PostgreSQL 17.12 and MySQL 8.4.13.
Each cell shows the primary-key run followed by the composite-index run.

| Request | SQL per request | PostgreSQL p95, ms | MySQL p95, ms |
| --- | ---: | ---: | ---: |
| First page with total | 3 | 7.72–7.84 → 1.95–2.02 | 20.27–20.98 → 2.73–4.34 |
| Page 101 with total | 3 | 7.41–7.71 → 3.11–3.28 | 21.05–21.78 → 5.86–6.39 |
| Same offset without total | 2 | 4.61–5.60 → 2.50–2.53 | 12.99–21.55 → 3.79–4.43 |
| Cursor at the same boundary | 2 | 4.16–4.51 → 1.45–1.55 | 13.53–21.40 → 1.73–1.78 |
| Filter by seller name | 3 | 6.58–8.35 → 2.64–3.02 | 27.12–35.60 → 11.21–13.02 |
| Search for `lamp` in notes | 3 | 32.59–34.18 → 4.15–4.20 | 21.58–26.83 → 5.22–6.20 |

In the indexed runs, MySQL returned 5,050 entries from the index for
the deep numbered page. PostgreSQL collected 6,250 candidates with a
bitmap scan and sorted them. The cursor query asked for 51 rows on both
engines, including the lookahead. Filtering by seller still needed a
relationship check. The index narrowed the search to paid orders in the
organization. The database still tested the notes for a substring.

`wallNs` covers one in-process HTTP GET including the initial Inertia
document and database round trips. `sqlNs` sums Laravel query durations.
`allocatedBytes` measures the Go process's increase in `TotalAlloc` during
the GET. For the indexed cursor its p95 was about 451 KiB on PostgreSQL
and 403–454 KiB on MySQL. Shorter requests can still allocate more memory.
These figures exclude browser rendering and do not measure resident memory,
database memory or throughput under concurrent load.

Outside the timed interval the test replays each captured SELECT with
synthetic values, verifies the results, then runs
[PostgreSQL EXPLAIN ANALYZE](https://www.postgresql.org/docs/17/sql-explain.html)
or [MySQL EXPLAIN ANALYZE](https://dev.mysql.com/doc/refman/8.4/en/explain.html).
Both execute the query. Use a disposable copy when testing a change.

## Inspect a cold client

The guest page loads its private document, native form and optional
`flint.guest.layout` wrapper. The authenticated shell, panel translations,
feedback and settings controls load in parallel with the first authenticated
page. Inertia waits for both before mounting. No changes are required in
application code.

### Reproduce

After installing the UI and Starter test dependencies and building Starter
assets, run these commands from the repository root.

```sh
node ui/tools/bundleSizes.mjs ui/dist/react
node ui/tools/bundleSizes.mjs ui/dist/vue
FLINT_TEST_BUNDLE_PROFILE=1 npm --prefix examples/starter/web run test:browser
```

The static check follows JavaScript imports once per cold page, including
the guest chunk or the authenticated shell. It rejects eagerly loaded upload
and RichText engines. `make test-extensions` applies the same limits to the
two installed [Catalog packages](../docs/modules-and-slots.md) and local editor.

The optional browser profile uses a fresh independent Starter, disables the
HTTP cache and records decoded script bytes. It checks English and Russian
login, administrator setup, sign-in, the first product list, the first edit
action and a direct visit to that form. For one custom build also set
`FLINT_TEST_CUSTOM_CLIENT=vue` (or `react`) and
`FLINT_TEST_CUSTOM_FIELDDIR` to its absolute `dist` directory.
Use `FLINT_TEST_BUNDLE_PROFILE=baseline` to profile a previous bundle that
still loads the full shell at login. Keep this profile separate from other
browser suites.

### Chromium measurements

Each cell shows decoded JavaScript bytes before and after splitting guest
and authenticated startup, before the optional lazy detail feature. The browser totals include native scripts that
are outside the static Vite graph. Both languages produced the same login
sizes. These measurements exclude HTML, CSS, image downloads and compression.

| Build | Login | Product list | Edit form |
|---|---:|---:|---:|
| React | 583,616 → 390,433 | 826,332 → 827,061 | 742,898 → 743,627 |
| Vue | 462,610 → 247,564 | 754,065 → 754,887 | 637,584 → 638,419 |
| React with two packages | 584,511 → 391,226 | 829,622 → 830,103 | 746,349 → 746,842 |
| Vue with two packages | 464,418 → 249,162 | 759,197 → 759,662 | 642,713 → 643,180 |

Guest visits saved about 33% on React and 46% on Vue. The extra module
boundary added less than 1 KB to each authenticated visit. This check
measures code size and verifies interactions. It does not establish a
latency improvement on real networks.
