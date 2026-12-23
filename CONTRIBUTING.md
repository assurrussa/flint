# Contributing to Flint

Flint is an optional admin panel for Laravel Go. The host application owns
its models, authentication, and business policies. Flint renders the actions
the server allows; React and Vue should not duplicate authorization.

## Run locally

Use the Go version in [go.mod](go.mod). From a fresh source checkout, build the
local UI bundles once before starting the minimal demo:

```sh
make deps ui-build
make minimal-react
# Or use Vue:
make minimal-vue
```

Open the local URL printed in the terminal. Use the
[resource example](examples/laravel-resource) for model-backed tables and forms,
or the [full starter](examples/starter) for independent accounts and workflows.
The [standalone DataGrid example](examples/datagrid-crud) runs without the panel.

## Build and check Flint

Three commands cover almost every local workflow from the repository root:

| Command | When to use | Scope |
| --- | --- | --- |
| `make check-fast` | While iterating | Runs `make check-fast-go` (selected Go tests + release-report regressions, no Node required) and `make check-fast-ui` (incremental React/Vue typecheck + selected Node tests). |
| `make check` | Before opening a PR | Full Go suite (root, Starter, all 8 integrations), `make fmt-check`, `make vet`, `make lint`, UI & SDK build checks, Chromium React/Vue scenarios, and clean consumer checks on SQLite. |
| `make check-all-docker` | Full SQL & Redis matrix | Provisions disposable PostgreSQL 17, MySQL 8.4, and Redis 7 containers automatically and runs the complete `make check-all` matrix. |

For manual external database DSNs (60+ fixture variables for `make test-integration-db`,
`make check-all`, `make coverage-all`, and browser SQL matrices), see
[SQL & External Service Test Fixtures](maintainers/sql-fixtures.md).

### Setup

```sh
make deps
make lint-install
make browser-install
```

`make lint-install` builds the pinned `golangci-lint` binary into `.cache/tools`.
Run `make fmt` to apply the exact `gofumpt` + `gci` formatting checked by `make fmt-check`.
Run `make ui-build` after editing `ui/src/` to refresh local `ui/dist/` and `ui/packages/`.

### Additional targeted checks

- **API compatibility:** `make check-api FLINT_API_BASE=bd55f25` and `make test-api-consumers` (see [API compatibility](maintainers/api-compatibility.md)).
- **Coverage:** `make coverage-root` (SQLite, ≥85%) and `make coverage-all` (full matrix, ≥92%, requires [SQL fixtures](maintainers/sql-fixtures.md)).
- **Accessibility & layout parity:** `make test-accessibility` runs axe-core and ±1px React/Vue layout parity in Chromium.
- **First-login & generated components:** `make test-first-login` / `make docs-test-install` (Docker + Laravel Go template), `make test-generated-components`, `make test-sso`, `make test-client-compatibility`.
- **Release rehearsals:** `make rehearse-rc` and `make release-check FLINT_RELEASE_MODE=local` (see [releasing guide](maintainers/releasing.md)).
- **Realtime & telemetry:** `make test-telemetry`, `make test-realtime`, `make test-echo`.
- **Parallelism:** `scripts/check_all.py` defaults to `CPUs / 3` (1–5 stages); override with `FLINT_CHECK_JOBS=1..8` or `FLINT_TEST_SERIAL=1`. Set `FLINT_REPORT_DIR` to save `check-all-timings.json`.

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
`make deps docs-deps ui-build browser-install` once, followed by `make docs-check`.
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
- [SQL & External Service Test Fixtures](maintainers/sql-fixtures.md)
- [Capture the Starter screenshots](maintainers/screenshots.md)
- [Upgrade from an older host (#177)](maintainers/upgrade-from-177.md)
- [Resumable upload settings and authorization](maintainers/upload-boundary.md)
- [Compact panel migration archive](maintainers/ux-upgrade.md)
- [Flint interface acceptance](maintainers/ux-review.md)
- [Phase 7 module extraction](maintainers/walkthrough.md)
