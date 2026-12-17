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

The [list policy fixture](access.md#measure-list-policies) compares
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
two installed [Catalog packages](catalog-package.md) and local editor.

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
