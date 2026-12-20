# Site analytics

An authorized employee can read GA4 reports from the application database,
including during a Google outage. The Laravel scheduler and queue worker
collect the data. Both [React](../../docs/analytics-react.png) and
[Vue](../../docs/analytics-vue.png) use the same saved reports.

## Enable GA4

Install the [matching Analytics module](../../docs/integrations.md#install-matching-versions)
in the host. Use the embedded clients or rebuild a custom client with the
matching SDK and its `Flint/Analytics` page. Core and the minimal example
have no dependency on this Go module.

Enable the Google Analytics Data API for your Google project. Give the
service account read access to the selected GA4 property. Use the numeric
property ID, the property's IANA reporting zone and the site's exact hostname.
Each query filters by `hostName`, including the period totals. An alias such
as `www.travel.example` counts as a different host.

The [Starter configuration](../../examples/starter/analytics.go) reads the
following settings. Set them in the web, scheduler and worker environments.

```dotenv
FLINT_ANALYTICS=true
FLINT_ANALYTICS_HOST=travel.example
FLINT_ANALYTICS_ZONE=America/New_York
FLINT_GA4_PROPERTY=12345
FLINT_GA4_VERSION=1
FLINT_GA4_FILE=/run/secrets/ga4.json
QUEUE_CONNECTION=database
```

Choose one credential source. Keep credentials out of the public directory,
source control, logs and browser configuration.

| Source | Starter | Host configuration |
| --- | --- | --- |
| Private service account JSON file | `FLINT_GA4_FILE` | `analytics.ServiceAccount{File: path}` |
| JSON from a secret store | `FLINT_GA4_JSON` | `analytics.ServiceAccount{JSON: raw}` |
| Two environment variables | `FLINT_GA4_EMAIL` and `FLINT_GA4_PRIVATE_KEY` | `analytics.ServiceAccount{Email: email, PrivateKey: key}` |
| Go configuration | Supply values in the host | Pass a service account from your secret manager directly to `GA4.Account` |

A missing, mixed or malformed credential fails configuration. The client
uses the Analytics read-only scope and a fixed Google token endpoint. It
never discovers a default account. The private key may use literal newlines
or escaped `\n` sequences.

Grant `analytics.view` to the appropriate Starter role. For an existing host,
pass the module to `flint.New` with the rest of the panel. Import
`github.com/assurrussa/flint/integrations/analytics` and `go.laravel.com/web`.
The host supplies the authenticated staff policy and permission check.

```go
reports := analytics.New(analytics.Config{
    CanView: func(r *web.Request, site string) bool {
        return site == "travel" && flint.Can(r, "analytics.view")
    },
    Sites: []analytics.Site{{
        ID: "travel", Hostname: "travel.example", TimeZone: "America/New_York",
        GA4: &analytics.GA4{
            Property: "12345", Version: 1,
            Account: analytics.ServiceAccount{File: "/run/secrets/ga4.json"},
        },
    }},
})
reports.Permissions = []string{"analytics.view"}
modules := append(flint.StandardModules(), reports)
```

The standard menu and direct links use the same per-site policy. Without
access the link disappears and the direct URL returns 403. The report lives
at `/analytics` under the configured panel prefix.

## Refresh and read

Run migrations on the host with the module enabled. Provide Laravel cache
and queue storage. Use a durable default queue. For example, from
`examples/starter` run the following with the same environment in each process.

```sh
go run . migrate
go run . schedule:run
go run . queue:work --queue=default --stop-when-empty
```

Run the scheduler every minute and supervise the worker in a persistent
installation. By default a refresh is due at the start of each hour in
the scheduler zone. For an immediate test set `FLINT_ANALYTICS_CRON="* * * * *"`
before invoking the scheduler, then restore the usual interval. In a host
use `Config.Cron`. Allow for the [GA4 quotas](https://developers.google.com/analytics/devguides/reporting/data/v1/quotas).
Each period uses nine reports in two batches. The worker limits a period
to 35 seconds and retries HTTP 429 and 503 at most twice per batch. A
longer retry hint defers work to another refresh.

Open **Analytics** and choose the last 7 or 30 calendar days, including
today in the property's zone. Active users are distinct across the whole
window. Adding daily counts would count returning users more than once.
The top ten tables separate page views by path and referrer, sessions
by session source, active users by country, browser and operating system,
and event occurrences by name.

The screen shows the actual dates and last successful sync. Before the
first sync there is no report. A successful empty report has its own state.
A failed update preserves the last success for that window. A report becomes
stale on a date change or after `Config.FreshFor` (two hours by default).
The cache is optional for reading. Cache loss and application restarts
leave the SQL copy intact.

## Change or remove the binding

Keep the site ID and version when rotating a key or replacing the Go
implementation for the same account and scope. A custom `GA4Reader`
takes the place of `Account`. The same query and report types are used
by the official Google client and the contract tests. Increment `Version`
when ownership, property, hostname or reporting zone changes. Restart
all processes and run a scheduled refresh. Earlier jobs cannot publish
into the replacement binding.

Before an upgrade, stop the scheduler and drain active work. Back up
`flint_analytics_bindings` and `flint_analytics_reports` with the host
database, queue and matching private configuration. Restore them together
and clear the application cache before restarting. Disabling
`FLINT_ANALYTICS` or removing the module leaves the tables in place.
With no configured sources the module adds no routes, schedules or jobs.

## Check without a Google account

Run `make test-analytics` from the repository root after the
[development setup](../../CONTRIBUTING.md#build-and-check-flint).
The test signs a service account assertion for a loopback fixture, runs
the Laravel commands, stops the fixture, restarts the application and
opens both periods in Chromium. It checks both the server and the browser
for outbound requests. This test does not establish access to a live
property. Run `go -C integrations/analytics test ./...` for the reader,
authorization, lifecycle and ordering tests.
