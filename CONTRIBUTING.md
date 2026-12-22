# Contributing to Flint

Flint is an optional admin panel for Laravel Go. The host application owns
its models, authentication, and business policies. Flint renders the actions
the server allows; React and Vue should not duplicate authorization.

## Run locally

Use the Go version in [go.mod](go.mod). The minimal demo needs no separate
frontend build:

```sh
make minimal-react
# Or use Vue:
make minimal-vue
```

Open the local URL printed in the terminal. Use the
[resource example](examples/laravel-resource) for model-backed tables and forms,
or the [full starter](examples/starter) for independent accounts and workflows.
The [standalone DataGrid example](examples/datagrid-crud) runs without the panel.

## Build and check Flint

Compare public packages and client types with `make check-api FLINT_API_BASE=bd55f25`.
Run `make test-api-consumers` for the earlier Catalog and standalone grids.
See [API compatibility](maintainers/api-compatibility.md) for baselines and migration rules.

Use `make coverage-root` for a SQLite statement profile of the public Go package.
It ignores external test fixtures. `make coverage-all` runs the root, Starter and all integration modules
with the same instrumentation, including callers in the Starter and adapters.
It requires the disposable databases for `make test-integration-db` below,
the four `FLINT_TEST_IMPORT_{SHARED,MIXED}_{POSTGRES,MYSQL}_URL` databases,
two distinct PostgreSQL databases for `FLINT_TEST_RBAC_FANOUT_PRIMARY_URL`
and `FLINT_TEST_RBAC_FANOUT_STALE_URL`, and a disposable Redis Unix socket
at `FLINT_TEST_REDIS_SOCKET`. Use fresh databases on every run.

Both commands print the report directory under the system temporary directory
or `FLINT_REPORT_DIR`. Open `coverage.html` to inspect the source. The report
includes Go's `root.cover`, `functions.txt`, and a `summary.json` with the
revision, module results and optional skips. The report records a SHA-256 digest
of the root Go sources and a `statements`
section with covered and missed counts, per-file totals and uncovered ranges.
A covered block counts once across packages. The command writes the report
before failing below 85% for `root` or 92% for `all`. It compares statement
counts before rounding. A change to HEAD or the measured Go sources during
the run invalidates the result. Run `python3 -B scripts/test_coverage.py` to check
the arithmetic. Compare two fresh runs with the same source digest and mode
by inspecting `statements.files` and the recorded skips. Only statements in
`github.com/assurrussa/flint` enter the denominator.
Independent browser processes, internal packages and client code need their own
checks. Avoid publishing reports containing application source or local paths.

### Test documentation

Run `make deps docs-deps browser-install` for setup. Then run `make docs-check`
to check links, the API reference, Go examples and interactive React and Vue
examples. The [documentation checks](#check-the-documentation)
also cover a fresh consumer and the public installation revision.

### Quick checks during development

Use Go 1.27.5, Python 3, Node 24, npm and GNU Make from the repository root.
Install the UI dependencies once with `npm --prefix ui ci` or use the existing
`make deps` setup. Run `make check-fast` after a small change. It runs these
steps in order, even with `make -j`. Either step also works on its own.

| Command | Scope |
| --- | --- |
| `make check-fast-go` | Release-report regression tests and selected tests for minimal embedding, access control, SQLite CRUD, DataGrid, Starter CLI, adapters and the optional Health widget. No Node setup required. |
| `make check-fast-ui` | Incremental type checking for React and Vue, then selected Node tests for SDK exports, access, forms and grid settings. |

Run `make test-accessibility` separately for [keyboard, axe-core and layout checks](docs/accessibility.md)
on mobile and desktop. It needs Chromium and the Starter web dependencies.

The [Go selection](scripts/test-fast.py) runs packages together by module.
It checks every named test against its package and fails on missing tests
or skips. Go uses its normal cache and defaults to two processors here.
Set `GOMAXPROCS=1` to use one. Node runs at most two test files at once.
TypeScript stores its incremental data under `ui/node_modules/.cache`.
The first run can take longer while dependencies compile.

Run `make test-client-compatibility` with Chromium and the Starter web
dependencies installed to check an older contract-9 client against current
Go code. The test requires local Git commit `5680d48`. For React and Vue it
checks a read-only seller catalog and editable sellers against the previous
dist, then refreshes the old scaffold through standalone `flint-ui` and
repeats both checks. The [client recovery guide](docs/installation.md#match-a-custom-client-to-the-registered-resources)
explains which apps require a rebuild.

For [first login](docs/installation.md#reproduce-the-first-login), run
`make docs-test-install` for the public installation guide or
`make test-first-login` for the checked-out commit. Both use Docker and the official Laravel Go template.
Use `make test-generated-components` to exercise the [new CLI policies](CHANGELOG.md)
in built React and Vue applications. Run `make test-sso` to check
[AuthHub rotation and sign-in recovery](docs/admin-auth.md#recover-from-an-unavailable-sso-session)
with a local TLS issuer. All three checks use the Starter's Chromium setup.

### Full checks before integration

For a release rehearsal, follow the [version matrix and release checklist](maintainers/releasing.md).
`make rehearse-rc` tests six fresh installations and exports the proposed Go
dependency patches for the [next candidate](maintainers/releasing.md#rehearse-the-module-set).
It leaves the checkout and its tags untouched.
`make release-check` includes `check-all`, the [adapter installs](maintainers/releasing.md#version-set-for-the-first-release)
and the [six upgrade and recovery cases](maintainers/consumer-upgrade.md#rehearse-an-upgrade-and-recovery).
It requires a clean Git checkout and provisions disposable databases through Docker.
For local full SQL checks without creating manual databases, run `make check-all-docker`.

Choose one final check for the same revision and environment. Use `make check`
for the standard suite, `make check-all` for the full SQL matrix, or
`make release-check FLINT_RELEASE_MODE=local` for a release rehearsal.
Running all three in sequence repeats the shared browser and consumer tests.

Browser profiles such as `make test-browser-mcp` build Starter and its test
executable once per invocation. Each server gets fresh data. Independent
React and Vue projects can run together, with one worker per client.

`check-all` checks the SQL fixtures before starting application builds or
migrations. It then overlaps the Go suite, clean installs and browser profiles.
Each profile gets dedicated ports and a separate Playwright output directory.
The two Vite development servers take turns using the same optimizer cache.
Go packages sharing SQL fixtures still run with `-p=1`.

The [runner](scripts/check_all.py) starts one stage per three detected CPUs,
with a minimum of one and a default maximum of five. Set `FLINT_CHECK_JOBS`
to a value from 1 to 8 to limit simultaneous stages. This counts Make targets,
each of which can start several processes. Use `FLINT_TEST_SERIAL=1` to run
stages and browser clients in sequence with the same test selection.

Each stage prints its elapsed time. To keep the start offsets, durations and
outcomes, run `FLINT_REPORT_DIR="$reports" make check-all` with `reports` set
to an external directory. Read `check-all-timings.json` there. The top-level
`seconds` measures wall time, including setup. Stage durations overlap.

The quick checks omit the rest of the suite, full vet, formatting, lint,
regeneration checks, browser scenarios and clean consumers. For the full
setup, run these commands from the repository root.

```sh
make deps
make lint-install
make browser-install
make check
```

`make lint-install` builds the pinned golangci-lint version into the ignored
`.cache/tools` directory. The Make targets use it when installed and otherwise
look for `golangci-lint` on `PATH`. The configured formatters, including
gofumpt and gci, come with golangci-lint. Run `make fmt` to apply the same
formatting rules that `make fmt-check` verifies.

`make check` runs the Go suite (including the minimal example and SQLite),
format and lint checks, UI checks, Chromium scenarios for React and Vue, and a
clean consumer that installs the packaged module and both SDKs. Go tests,
vet and lint cover the root, starter, GoUploads, Media Resizer, MCP, Analytics and
[Health example](docs/queue-monitor.md#check-the-queue-worker-and-scheduler) modules.
Use `make test-health` to run just the example with a disposable SQLite
database, real Laravel commands and both clients. It needs no external services.
Use `make test-analytics` to sync GA4 against a loopback fixture, stop it,
restart the application and open both periods in each client.
Four further clean builds each require a single integration to check that
its declared dependencies work without the checkout's local replacements.
The consumer
checks the independent guest Inertia screen and its private initialization boundary, and verifies
that a custom bundle without `Flint/Guest` is rejected only when independent
authentication is enabled. The gate also compares the generated bundles, SDK
archives and scaffold lockfiles with a fresh build.
Run `make ui-build` to refresh those files after UI changes. See `make help`
for individual commands and [the starter checks](examples/starter#run-the-checks)
for prerequisites.
Run `make test-extensions` for the custom module, training desk and installed
Catalog packages in a clean application with both clients.

Use `make test-integration-db` for the PostgreSQL and MySQL fixture suites, or
`make check-all` to require them alongside the normal checks. For each engine,
set the `FLINT_TEST_{POSTGRES,MYSQL}_URL` starter DSN and the separate DSNs
listed by `make test-integration-db`, including `FLINT_TEST_INBOX_POSTGRES_URL`
and `FLINT_TEST_INBOX_MYSQL_URL` for notification delivery and reads.
Use a separate `FLINT_TEST_MCP_QUEUE_{POSTGRES,MYSQL}_URL` for the worker
test that invalidates an administrator session during a queued command.
Set `FLINT_TEST_ANALYTICS_{POSTGRES,MYSQL}_URL` for Analytics publication tests.
Use `FLINT_TEST_IMPORT_POSTGRES_URL` and `FLINT_TEST_IMPORT_MYSQL_URL` for
[resource imports on a business database](docs/resource-import.md#use-a-business-database).
For each engine, set `FLINT_TEST_IMPORT_PANEL_{POSTGRES,MYSQL}_URL` and
`FLINT_TEST_BACKGROUND_IMPORT_{POSTGRES,MYSQL}_URL` to two additional,
separate databases for [queued imports](docs/background-operations.md#applying-on-another-database).
The target fails early if any required DSN is missing.
Two further fixtures are optional per engine. Set
`FLINT_TEST_IMPORT_SHARED_{POSTGRES,MYSQL}_URL` to exercise rollback when
the resource explicitly uses the panel writer. Set
`FLINT_TEST_IMPORT_MIXED_{POSTGRES,MYSQL}_URL` to queue a write from a SQLite
panel to that engine. Give each fixture its own empty database.
Use **dedicated disposable databases**. Tests run migrations,
write fixtures, and may clean up tables. Redis and the PostgreSQL replica
scenarios remain opt-in via their test environment variables.

To exercise the strict doctor against PostgreSQL and MySQL, optionally set
`FLINT_TEST_DOCTOR_POSTGRES_URL` and `FLINT_TEST_DOCTOR_MYSQL_URL` to separate,
empty disposable databases and run `go test -count=1 -run TestDoctorStrictIndependentLogin .`.
This test migrates each database and deliberately removes a required column.
Supply fresh databases for every run. Never share them with the other fixtures.
SQLite runs by default.

Run `make test-browser-sections` for the React and Vue section editors on
SQLite, `make test-browser-sections-sql` for PostgreSQL and MySQL, or
`make test-browser-sections-matrix` for all six `(SQLite, PostgreSQL, MySQL) × (React, Vue)`
combinations in one build. Give each client and engine its own empty test
database using `FLINT_TEST_SECTIONS_REACT_POSTGRES_URL`,
`FLINT_TEST_SECTIONS_VUE_POSTGRES_URL`, `FLINT_TEST_SECTIONS_REACT_MYSQL_URL`
and `FLINT_TEST_SECTIONS_VUE_MYSQL_URL`. `make check-all` validates all four
URLs and verifies each database is empty upfront, then runs all six client and
database combinations.

Run `make test-browser-action-forms` for TicketDesk and OrderDesk on SQLite in
the independent consumer, `make test-browser-action-forms-sql` for PostgreSQL
and MySQL, or `make test-browser-action-forms-matrix` for all six combinations
from a single consumer build. `make test-browser-action-forms-sql` and
`make check-all` require four more empty databases, one per client and engine.
Set `FLINT_TEST_ACTION_FORMS_REACT_POSTGRES_URL`,
`FLINT_TEST_ACTION_FORMS_VUE_POSTGRES_URL`,
`FLINT_TEST_ACTION_FORMS_REACT_MYSQL_URL` and
`FLINT_TEST_ACTION_FORMS_VUE_MYSQL_URL`. Both suites run through the shared
[SQL matrix runner](scripts/test-sql-matrix.sh) (`--engines`, `--clients`,
`--preflight-only`, `--dry-run`) and print a full six-cell summary table.
`make check` uses SQLite for these scenarios.

The default clean consumer exercises batch editing on SQLite. For all six
client and database combinations, run `make test-browser-batch-edit-matrix`
separately with four empty disposable databases. Set
`FLINT_TEST_BATCH_EDIT_REACT_POSTGRES_URL`, `FLINT_TEST_BATCH_EDIT_VUE_POSTGRES_URL`,
`FLINT_TEST_BATCH_EDIT_REACT_MYSQL_URL` and `FLINT_TEST_BATCH_EDIT_VUE_MYSQL_URL`.
The runner checks every selected database before it builds the consumer.

Run `make test-browser-inspector` for permission changes, history and the
two clients. `make test-telemetry` runs the same queued import with
different server and worker settings. See [local profiling](maintainers/client-profile.md#measure-observation-overhead)
for the server benchmarks and the limits of local timings.

Run `make test-realtime` (local TLS/browser) and `make test-echo` (published
GoWebSocket, or pass `GOWEBSOCKET=/path/to/checkout`) when changing those integrations.

## Submit a change

Run `make check-fast` while editing. The [fast checks](.github/workflows/fast.yml)
run the same two targets in parallel on every pull request. Use
`make check-fast-go` for Go or `make check-fast-ui` for React and Vue.
Neither target needs a browser or an external service. The documentation
job also exercises real SDK hooks and standalone grids in Chromium on
pull requests into `main`.

1. Keep each PR focused. Explain the user-visible behavior, how to reproduce it,
   and the compatibility impact. Discuss new public APIs before large changes.
2. Add a regression test for a fix or a user-flow test for a new feature.
   Check both React and Vue for UI changes. For storage changes, check SQLite,
   PostgreSQL and MySQL using disposable databases.
3. Follow the [build and check instructions](#build-and-check-flint).
   Run `make ui-build` after frontend changes and `make check` before review.
   List what actually passed, and disclose skipped checks.

Check the [release guide](maintainers/releasing.md) for versioned installs and recovery
rehearsals. [Report potential security vulnerabilities privately](SECURITY.md).

## Write a guide

Each public guide has one entry in the [documentation contents](docs/index.md).
Use a second-level heading for a section. Give each chapter a short, plain
description of what the reader can do. For example, write
`- [Routing](routing.md) — Group routes under one prefix.` The same sentence
appears in the web search results, page metadata and `llms.txt`.
Keep the order you would teach to someone adding Flint to an existing app.
For integration packages, link the package README directly.

- Start with the outcome and prerequisites. Show the smallest working change
  first, then the policy, failure cases and extension points.
- Give each example a descriptive heading. Name the file or enclosing function,
  label the code fence, and identify any application-owned dependencies.
  Include a link to runnable code when a snippet only shows part of it.
- State which work belongs to Laravel, the host and Flint. Explain how to
  check both allowed and denied requests. Test shared screens on both clients.
- Keep prose, examples and reference material in Markdown. Use relative links
  to checked-in files so a guide works on GitHub and in the site build.
  Write new guides in English. Use real versions and mark pre-release APIs.
- Run `make docs-test-install` after changing the installation revision or
  entry point. Review `context7.json` when adding or retiring a guide.
  Historical releases, internal plans and performance reports stay below.

## Check the documentation

Use Node 24, Go from `go.mod` and Python 3. From the repository root, run
`make deps docs-deps browser-install` once, followed by `make docs-check`.
This runs the guide and example checks locally. The
[Documentation workflow](https://github.com/assurrussa/flint/actions/workflows/docs.yml)
checks each pull request into `main`. It runs `make docs-check` and
`make docs-test-site` with read-only repository access, including on code
changes that might invalidate a guide. This job uses no Context7 secret
and uploads no artifacts. Opening or merging a pull request leaves the
public site unchanged.

| Check | What it covers |
| --- | --- |
| `make docs-check-links` | Navigation, local files, Markdown fragments, source line ranges, image descriptions, Context7 coverage, code syntax, command names and referenced Go and SDK exports |
| `make docs-check-api` | Regeneration in memory from Go, TypeScript and the SDK archives |
| `make docs-test-examples` | Go page, policy, resource and CLI tests, type checking, production builds and Chromium interactions on both clients |
| `make docs-test-site` | Build the current and archived manuals, check internal links and exercise the website in Chromium |
| `make docs-test-install` | Published Go module, independent and host sign-in, permissions, integration modules and SDK builds in a clean consumer |
| `make test-first-login` | The same login scenarios from the local Git commit, including changes awaiting publication |

The last two checks need Docker with `docker pull postgres:17-alpine`,
Chromium and network access. A manual Documentation run also checks the
public Context7 schema, installs the documented Go revision in a clean
application and saves the English previews. Use `make test-first-login`
to try a proposed revision locally before changing the installation guide.

### Preview the site

Run `make docs-preview` and follow the local link ending in `/flint/`.
The build uses `docs/index.md` and the public Go package list as its
navigation. It serves local search, a working React and Vue example,
one Markdown download per page, `llms.txt` and `llms-full.txt`.
The panel and its consumers have no dependency on the site toolchain.

Search matches symbols, chapter names and text within each edition.
Common Russian panel terms also find the corresponding English chapters.
Queries stay in the browser. The local search test reuses the bilingual
questions and requires the intended chapter in the first five results
for at least 95% of each language. The [live Context7 check](#test-the-published-index)
separately checks the evidence returned by the hosted service.

Run `make docs-test-site` before submitting site changes. Set
`FLINT_REPORT_DIR` to an empty output directory to keep English screenshots.
For WebKit, install its Playwright browser from `examples/starter/web`
and run `npm --prefix site test -- --webkit` after a build.

### Publish the site

Open [Documentation](https://github.com/assurrussa/flint/actions/workflows/docs.yml)
and choose **Run workflow**.

| Goal | Branch | Publish checked documentation to GitHub Pages |
| --- | --- | --- |
| Check a change and download the English screenshots | Your branch | Leave unchecked |
| Test the current main branch without deploying | `main` | Leave unchecked |
| Publish the checked manual | `main` | Check the box |

The `documentation-preview` artifact contains the screenshots. Only a
successful check on `main` with `publish` enabled can run the deployment.
After it finishes, compare the workflow commit with `ref` in the
[published manifest](https://assurrussa.github.io/flint/manual.json).
From a local checkout of that commit, run `make docs-build` and
`npm --prefix site test -- --published` to verify the deployed site.

[Context7](#verify-ownership-and-connect-updates) reads Markdown from
GitHub independently. Publishing the site does not refresh its index.

### Add a documentation version

`Main` follows the current checkout. Each entry in `site/versions.json`
adds a separate edition under `/flint/<key>/`. Use a short unique URL key,
the label readers should see, and the full 40-character Git commit of
the **manual**. The installation guide at that commit determines the
**package** version. The initial preview is a pre-release, without a tag.

Use a full clone or fetch the listed revisions before building. The site
reads each edition from `git archive`, including its own examples and SDKs.
The current build scripts render both editions. Keep published revisions
fixed so that older links and copyable installation commands stay useful.
Review the version picker, search, examples and the archive's `manual.json`
when adding an edition.

### Keep working examples in sync

Place a marker immediately before a fenced block to compare it with a
whole file or named top-level Go declarations. Use a path from the
repository root and separate declarations with ` | ` in display order.
Close each selected declaration with an unindented `}`. The checker
converts leading Go tabs to four spaces.

```md
<!-- source: testdata/docs/office/posts.go | func Posts -->
```

See [the grid example](docs/grids.md) and [the two client examples](docs/components.md).
The markers guard against editing the guide without changing its runnable
fixture. Add the fixture's test to `docs-test-examples`. A fragment without
a marker may depend on the surrounding guide. The checker looks up known
package names and named SDK imports in these fragments. It cannot infer
host types or verify an application's business rules.

## Update the API reference

Run `make docs-api` with Go and the UI dependencies installed. Commit
the changed Markdown under `reference/`. The generator reads the Go packages
and both SDKs. Edit their source comments to explain behavior. Keep detailed
examples in the [Go](docs/go-api.md) and [SDK](docs/sdk.md) guides.
`make docs-check-api` compares the generated reference with the working tree
without rewriting it. Review changes to the API compatibility baseline
separately.

## Maintain the Context7 library

The [user guide](docs/context7.md) explains how to query `/assurrussa/flint`.
Context7 reads the public Markdown on `main`. The site, generated
reference and local checks share that source. Add public pages to
[the guide contents](docs/index.md) and review [context7.json](context7.json)
when changing folders or excluded files. Keep maintainer notes, test
fixtures and obsolete migration instructions out of the public index.
List real released tags in `previousVersions` only after publication.

### Verify ownership and connect updates

For a one-time refresh, sign in to Context7 and open
[Flint](https://context7.com/assurrussa/flint). Use the
[manual refresh](https://context7.com/docs/library-updates) on that page.
Wait for processing to finish and check a recently changed example.
This path requires no GitHub secret. Context7 also checks public libraries
for [automatic updates](https://context7.com/docs/library-updates) when
someone requests them. Use the workflow below to refresh on each change.

Run `make docs-context7-sample` from the checkout you published. It reads
the [public sample](https://context7.com/assurrussa/flint/llms.txt) without
sending credentials. It checks the library rules and the exact installation
command in an excerpt from the installation guide. The selection can change
between requests. If the guide is missing, the sample is inconclusive. Use
the MCP test below to measure answers to specific questions.

To manage the library and enable updates from GitHub Actions, follow these steps.

1. Open the [library](https://context7.com/assurrussa/flint) in the intended
   teamspace. Follow [Claim your library](https://context7.com/docs/howto/claiming-libraries)
   to finish verification. The `url` and `public_key` in the repository are
   public proof. Confirm the claim in Library Owners.
2. Create a [Context7 API key](https://context7.com/dashboard) that can read
   documentation and refresh the library. Store it as `CONTEXT7_API_KEY` in
   the repository's [Actions secrets](https://docs.github.com/en/actions/how-tos/write-workflows/choose-what-workflows-do/use-secrets#creating-secrets-for-a-repository).
   Never put the API key in `context7.json` or pass it as a workflow input.
3. Open [the Context7 workflow](https://github.com/assurrussa/flint/actions/workflows/context7.yml).
   Select `main`. If you just updated the library manually, leave `refresh`
   unchecked. Otherwise enable it to request a new index and wait for
   processing. Run `smoke` for eight questions, `full` for all 84 or
   `guide` for the 42 searches offered by the documentation site.
   Check the recorded update time and the retrieval report. An accepted
   refresh request alone gives no guarantee that a page is searchable.

The [workflow](.github/workflows/context7.yml) also requests a refresh on
pushes to `main` that touch the configuration or documentation paths.
Queries run only on manual dispatch. Forks and pull requests cannot run
the synchronization job. Without a secret, the configuration job records
a notice and the synchronization job is skipped. Setting the secret
does not replay previous events. Dispatch the workflow after adding it.

### Test the published index

- `make docs-check-links` checks document selection, question sources and
  scoring offline. `make docs-context7-schema` checks the configuration
  against the [published schema](https://context7.com/schema/context7.json).
- Use `make docs-context7` with `FLINT_REPORT_DIR` set to a fresh output
  directory for the full live test. For an eight-question sample, run
  `python3 -B scripts/context7_check.py --smoke --report "$FLINT_REPORT_DIR/sample.json"`.
  Set `CONTEXT7_API_KEY` through a secret manager to use the account quota.
- To check the [question picker](docs/context7.md#choose-a-question), run
  `python3 -B scripts/context7_check.py --guide --report "$FLINT_REPORT_DIR/guide.json"`.
  The picker keeps the lookup in English when a reader switches the answer
  language. Test this set separately from the original bilingual questions.
- After a service interruption, repeat the Python command with `--resume`.
  It skips completed questions and requires the same index, suite, question
  set and scoring version. A search with no documents counts as a miss.
  Quota or service errors interrupt the run.

The [question set](testdata/docs/context7.json) covers 42 topics in English
and Russian. Each query gets one attempt at retrieval. A hit requires an
expected Flint source and evidence in that same excerpt. Generic library
rules, other repositories and a term found only in a different chapter
do not count. The passing target is 95% overall, with at least one
installation answer containing the exact documented revision. The guide uses
the same scoring criteria, with one lookup per topic. A separate `lookup`
can name a screen or task more precisely. Keep the original `en` and `ru`
questions intact when improving the picker. Review
misses by language and verify examples against the pinned consumer.
The result measures retrieval. Test any generated application separately.
Context7 publishes its own benchmark score.

## Maintainer notes

- [Admin migration roadmap](maintainers/admin-roadmap.md)
- [API compatibility](maintainers/api-compatibility.md)
- [Measuring bulk history](maintainers/bulk-audit-study.md)
- [Profile Flint locally](maintainers/client-profile.md)
- [Test a consumer upgrade](maintainers/consumer-upgrade.md)
- [Verify a Flint release](maintainers/releasing.md)
- [Capture the Starter screenshots](maintainers/screenshots.md)
- [Upgrade from an older host (#177)](maintainers/upgrade-from-177.md)
- [Resumable upload settings and authorization](maintainers/upload-boundary.md)
- [Compact panel migration archive](maintainers/ux-upgrade.md)
- [Flint interface acceptance](maintainers/ux-review.md)
- [Phase 7 module extraction](maintainers/walkthrough.md)
