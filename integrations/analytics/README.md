# Site analytics

An authorized employee can read GA4 and Search Console reports from the application database,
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

## Connect Google from the panel

Use the [Google web server flow](https://developers.google.com/identity/protocols/oauth2/web-server)
if the site owner should choose a property. The employee stays signed in to
the same Flint account. Configure the OAuth client ID and secret in the host
environment as `FLINT_GOOGLE_CLIENT_ID` and `FLINT_GOOGLE_CLIENT_SECRET`.
Enable the Analytics Admin API for GA4 discovery and the Search Console API
for search reports as needed. Register only the services you actually use.

In Starter, replace the service account variables for the selected source
with its OAuth switch. For example, use these settings for search only.

```dotenv
APP_URL=https://panel.example
QUEUE_CONNECTION=database
FLINT_ANALYTICS=true
FLINT_ANALYTICS_HOST=agency.example
FLINT_GA4=false
FLINT_SEARCH_CONSOLE=true
FLINT_SEARCH_CONSOLE_OAUTH=true
```

To enable GA4 with OAuth set `FLINT_GA4=true`, `FLINT_GA4_OAUTH=true`,
`FLINT_ANALYTICS_ZONE` and a positive `FLINT_GA4_VERSION`. A property ID
is optional for OAuth. Set it to restrict the selector to one property.
An explicit GA4 or search property must belong to the same consent attempt.

1. Migrate and restart web, scheduler and worker with the same settings.
   Grant `analytics.manage` to the person managing the connection.
   Reading reports still requires `analytics.view`.
2. Open **Analytics connections**. Copy **Google redirect URI** exactly
   into Google Cloud. With a trusted `APP_URL=https://panel.example`
   and `BasePath: "/office"` the callback is
   `https://panel.example/office/analytics/connections/callback`.
   For a proxy, `FLINT_GOOGLE_REDIRECT_URL` overrides the full address.
   Route it to the panel callback with the same authenticated session.
   Use HTTPS outside loopback. Exclude authorization parameters from access logs.
3. Choose the site and source, then **Connect Google**. Confirm the
   single requested read scope. Choose the property and click **Use this
   property**. Cancellation leaves the existing connection intact.
   A change requires fresh consent. Separate site and source connections
   have separate tokens, jobs and report histories.
4. Check the selected property and run the scheduled refresh. **Disconnect**
   stops local collection and hides the old report. The worker checks the
   grant before each batch, retry and token exchange. A request already
   in flight can finish, but its result cannot restore a disconnected grant
   or replace a report after reconnection. **Revoke Google access**
   also requests revocation from Google, which can affect other grants for
   the same account and Google project. If the request fails the local
   connection remains disabled. Verify remote access in the Google account.

[Connect in React](../../docs/analytics-connect-react.png) ·
[Connect in Vue](../../docs/analytics-connect-vue.png)

## Scope multiple sites

Pass the host's per-site policy functions and secrets to the constructor.
For example, an owner can manage both sites and read all reports. A manager
can read only `travel` and has no configuration permission. The second
site offers two independent OAuth connections.

```go
reports := analytics.New(analytics.Config{
    CanView: policies.ViewAnalytics,
    CanManage: policies.ManageAnalytics,
    Google: &analytics.GoogleOAuth{
        ClientID: env.Require("FLINT_GOOGLE_CLIENT_ID"),
        ClientSecret: env.Require("FLINT_GOOGLE_CLIENT_SECRET"),
        AppURL: env.Require("APP_URL"),
    },
    Sites: []analytics.Site{
        {
            ID: "travel", Hostname: "travel.example", TimeZone: "America/New_York",
            GA4: &analytics.GA4{
                Property: "12345", Version: 1,
                Account: analytics.ServiceAccount{File: "/run/secrets/ga4.json"},
            },
        },
        {
            ID: "agency", Hostname: "agency.example", TimeZone: "America/New_York",
            GA4: &analytics.GA4{Version: 1, OAuth: true},
            SearchConsole: &analytics.SearchConsole{Version: 1, OAuth: true},
        },
    },
})
```

Both policies receive a `*web.Request` and a site ID and return a boolean.
A single authorized site opens directly. Multiple sites add a selector.
With no view permission the reports menu disappears. Restrict management
separately. A manager of one site cannot use another site's callback, picker
or cached report.

## Read search performance

Search Console also works with a service account. Set `FLINT_SEARCH_CONSOLE=true`,
`FLINT_SEARCH_CONSOLE_PROPERTY` and `FLINT_SEARCH_CONSOLE_VERSION`. Supply
`FLINT_SEARCH_CONSOLE_FILE`, `FLINT_SEARCH_CONSOLE_JSON` or the matching
`_EMAIL` and `_PRIVATE_KEY` pair. Set `FLINT_GA4=false` to disable GA4.
Use an allowed URL prefix such as `https://agency.example/` or a domain
property such as `sc-domain:agency.example`. Even a domain property uses
an exact host filter and page aggregation.

The [Search Analytics API](https://developers.google.com/webmaster-tools/v1/searchanalytics/query)
uses Pacific calendar dates. The last day requested is three days before
today to allow for processing. The screen distinguishes the requested range
from the time of synchronization. Each period uses two requests for finalized
data. Overall clicks, impressions, CTR and position come from the totals
request. The top ten query rows can omit anonymized and less frequent terms.
A failure in one source leaves the other source's refresh independent.

[Search in React](../../docs/analytics-search-react.png) ·
[Search in Vue](../../docs/analytics-search-vue.png)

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
For GA4 each period uses nine reports in two batches. The worker limits a period
to 35 seconds and retries HTTP 429 and 503 at most twice per batch.
The built-in Google clients share a `Retry-After` deadline across both
periods and all workers for the same binding. A delay over ten seconds
defers work to the first scheduled refresh after that deadline. A different
source or a new connection can still refresh independently.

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
database, queue and matching private configuration. For OAuth include
`flint_analytics_grants` and `flint_analytics_attempts` in the database backup.
Protect the Laravel application encryption key separately.

Run `go run . migrate --force` on the upgraded host with Analytics enabled
before starting the new scheduler or workers. The additive migration adds
`flint_analytics_bindings.retry_after` with a default of zero. Existing
reports and grants keep their identities. For rollback, restore the previous
application, database, queue and configuration together. Clear the application
cache before restarting. Discard pending
attempts on recovery and verify that restored grants still belong to the
current owner. Increase the binding version when ownership changes.
A rotated or revoked token may require fresh consent. Disabling
`FLINT_ANALYTICS` or removing the module leaves the tables in place.
With no configured sources the module adds no routes, schedules or jobs.

## Check without a Google account

Run `make test-analytics` from the repository root after the
[development setup](../../CONTRIBUTING.md#build-and-check-flint).
The test signs a service account assertion for a loopback fixture, runs
the Laravel commands, stops the fixture, restarts the application and
opens both periods in Chromium. It checks both the server and the browser
for outbound requests. This test does not establish access to a live
property. It also tests two sites on one GA4 property, different access
levels, independent grants, local disconnect and remote revocation through
the loopback fixture. Run `go -C integrations/analytics test ./...` for the reader,
authorization, lifecycle and ordering tests.
