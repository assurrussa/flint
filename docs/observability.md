# SQL Inspector and application telemetry

SQL Inspector displays timings for the current request on the page.
Telemetry aggregates measurements for the web process and the queue
worker separately.

## Try the starter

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

## Application telemetry

Create one monitor per process and install it before Laravel boots. The zero
mode leaves the application middleware and event listeners untouched. A
resource can opt into import measurements independently of its policies.

```go
monitor := telemetry.New(telemetry.Config{
    Mode: telemetry.Extended, Connection: "catalog", Imports: true,
})
monitor.Install(&options)
products.Import = flint.Import[Product]().
    Fields("sku", "name").MatchBy("sku").AllowCreate().
    Observe(monitor.Imports())
```

Use `github.com/assurrussa/flint/telemetry` with `laravel.Options` and the
existing [import declaration](resource-import.md). Retain the application's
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
`prometheus.Write(w, monitor, worker)` from
`github.com/assurrussa/flint/telemetry/prometheus`. Flint registers no
metrics endpoint. Labels are limited to process, status class, outcome,
phase and cache tier. SQL, table and job names, URLs, filters and record
identifiers stay out of the export.

## SQL Inspector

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

### Read the resource list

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
