# Verify a Flint release

Use a clean, full clone of the reviewed repository, including its tags.
Each run tests one commit. The release checks create local consumers and
disposable databases. Only the temporary rehearsal clone gets local tags.
No check updates your Git refs, publishes versions or deploys an app.

## Select a version set

[versions.json](../testdata/release/versions.json) binds each core and
adapter series to an exact Go and Laravel Go version, the official template
tag and commit, the client contract and the supported direct upgrade paths.
Update this file and the corresponding manifests together. The setup check
exports [laravel/go at the pinned commit](https://github.com/laravel/go/commit/c849ba1bbb40510e741e1e896210f492895a72f8) (`v0.5.0`)
and checks the versions Go resolves after installation. Use
`FLINT_FIRST_LOGIN_TEMPLATE` to supply a local Git checkout containing this
object. Local changes in that checkout are excluded.

For a new patch or minor release, set each proposed version without its
RC suffix. List the previous stable core tag in `upgradeFrom`. Add an
older stable tag only for a supported direct upgrade. The gate checks the
latest supported stable ancestor and every listed older source. A missing
ancestor, an omitted preceding stable release, a downgrade or a different
major fails before the matrix. An empty list is reserved for the first
release, which has no stable predecessor.

## Version set for `v1.0.0-rc.4` (and `v1.0.0` promotion target)

| Component | Version or selection |
| --- | --- |
| Go and Laravel Go | Go 1.27.5, `go.laravel.com v0.5.0` and `laravel/go v0.5.0` at `c849ba1` |
| Embedded UI and custom clients | React and Vue SDK `1.0.0-rc.4` for RC testing (`1.0.0` on stable promotion), client contract `9`, `github.com/assurrussa/flint-assets@v1.0.0-rc.4` (`v1.0.0` on stable promotion). Compare the fingerprint and bytes, even if the version is unchanged. |
| Builder | Node 24, npm, TypeScript and Vite from the lockfiles. Use Python 3.12+ and GNU Make. |
| Browser tests | Chromium from the Starter Playwright installation |
| Local stores | SQLite, PostgreSQL 17, MySQL 8.4, Redis 7 |
| Core (`github.com/assurrussa/flint`) | `v1.0.0-rc.4` for RC testing / `v1.0.0` on stable promotion (the checkout commit in local mode, the exact core tag in published mode) |
| All 8 optional adapters (`integrations/*`) | `v0.1.0-rc.4` for RC testing / `v0.1.0` on stable promotion across `analytics`, `authhub`, `gouploads`, `locks`, `mcp`, `mediaresizer`, `notifyhub`, and `oidc` (matching `testdata/release/versions.json` and `scripts/release_modules.py`) |

For each candidate, record the actual selected module graph in
`test-integrations.json`. See [optional integrations](../docs/integrations.md).

The [real processor fixture](../examples/starter/VIDEO.md#verify-a-real-media-resizer)
runs in `make verify-release` and writes `real-media.json`. B2.3 also tests
the integration with a loopback simulator. The processor is a release test
dependency. Core applications can run without it.

## Rehearse the module set

Use the intended core commit as `HEAD` and fetch all existing tags first.
Uncommitted edits are excluded. To run just the proposed installation matrix,
choose a fresh directory outside the checkout.

```sh
export FLINT_SDK_VERSION=1.0.0-rc.4
export FLINT_CANDIDATE_RC=4
export FLINT_REPORT_DIR="$(mktemp -d "$TMPDIR/flint-rc.XXXXXXXX")"
make ui-build
make rehearse-rc FLINT_CANDIDATE_RC=4
```

The first set proposes `v1.0.0-rc.1` for core and `v0.1.0-rc.1` for all eight
adapters (`analytics`, `authhub`, `gouploads`, `locks`, `mcp`, `mediaresizer`,
`notifyhub`, `oidc`). By default `next_candidate` proposes one number above the
highest known RC across these nine series; pass `FLINT_CANDIDATE_RC=3` (or
`--candidate-rc 3`) when rehearsing `v1.0.0-rc.3` locally without creating any
artificial intermediate tags. If any selected module already has its stable tag,
update the proposed series in `versions.json` before rehearsing another RC.
The rehearsal does not reserve versions. The runner creates
tags in a temporary clone after removing its remote. It computes the module
checksums, then tests independent installs of core and each adapter, a combined
application and Starter. Each application gets an empty module cache.

Review `rehearsal.json` and the three patches in `candidate/`. The report
records SHA-256 for each patch and the selected versions and Go checksums.
Regenerate after any change to the proposed core revision or set of tags.
The [local publisher](local-release.md) recreates the commits in a private
clone and verifies their IDs and patch hashes. Keep the core commit fixed.

1. `01-core-adapters.patch` pins the six adapters that depend on core.
   Core and the independent Locks adapter can be published first.
2. `02-mediaresizer.patch` pins both core and GoUploads for MediaResizer.
3. `03-starter.patch` records the installation checked for Starter, which
   has no independent module tag. The test removes development replacements
   only in its consumer copy.

These dependency changes stay off the core promotion path. The local
`make test-integrations` and `make release-check` exercise both the current
manifests and the candidate. The release checks retain the validated
`rehearsal.json` and three patches. Local installation leaves B2.1 unverified.

## Before a tag

Start Docker locally and have `postgres:17-alpine`, `mysql:8.4` and
`redis:7-alpine` available. The checks use loopback ports and private
temporary directories. They do not pull images or require host database URLs.
Use an output directory outside the checkout. Do not share the browser ports
with a second test run. The suite needs the historical Git objects for
the [previous clients](../README.md#quick-checks-during-development), npm
dependencies, Go modules and the official Laravel Go template.

Install the prerequisites once with `make deps docs-deps`, `make lint-install`
and `make browser-install`. Use Python 3.12+, FFmpeg and libvips. The default
processor source is a sibling `../media-resizer` clone containing the pinned
commit. Set `FLINT_TEST_MEDIA_RESIZER_SOURCE` for another local clone.
For isolated libvips use `FLINT_TEST_VIPS_IMAGE` with the immutable ID of
a trusted local image, as described in the [fixture guide](../examples/starter/VIDEO.md#verify-a-real-media-resizer).

```sh
export FLINT_REPORT_DIR="$(mktemp -d "${TMPDIR:-/tmp}/flint-reports.XXXXXXXX")"
make verify-release VERSION=1.0.0-rc.4
```

The current default is RC.4. Select a later RC with `VERSION`. The runner
sets the SDK and candidate versions together and rejects conflicting
overrides. React and Vue must agree with each other and with their compiled
archives and manifests. The command builds and tests the standalone assets,
runs the complete matrix, checks the site and SQLite tutorial, compares
layouts in English and Russian and supervises the real processor.
Keep the printed `flint-verify-*/` directory. A successful `verify.json`
binds the checks to a clean HEAD and the retained evidence. No release
credentials are used. Publication is a [separate local operation](local-release.md).

The runner wraps `make check-all` once. Its Go tests, lint, generated-file
verification, DataGrid, browser matrix and clean consumers share one result.
The two coverage profiles and the other Go-only checks can run concurrently
with this suite. In `check-all.json`, read `result.timings.stages` for each
target's status, start offset and duration. All stages and Go modules must
be present when the report is read again. The `test-ui` stage requires a single
complete summary with all tests passing. The RC.3 minimum is 564. Check
`result.uiPassed` when reviewing the retained bundle. The shared `test-orders` stage requires
one successful `TestOrders` subtest per client. Its results are in
`result.orders`. The documentation stage runs only the remaining Go tutorials.
The outer time in `report.json` also
includes provisioning and removing the database containers.

Client compatibility reuses the verified Starter binary and client assets.
SSO reuses the same fixture binary. Both checks and the Vite consumers wait for `check-all` to finish. The remaining checks can run
up to three at a time. With four or more [stage slots](../CONTRIBUTING.md#additional-targeted-checks),
two upgrade paths can also run together. Each has its own module proxy,
module cache, hosts and databases. Each clean consumer builds its own test
executable from the installed module. Set `FLINT_TEST_SERIAL=1` to run the
checks and browser clients in sequence without changing the test selection.
By default four media recovery workers share one test binary and a disposable
PostgreSQL server. Each client and retention policy has its own database,
login, processor and working directory. Its six phases run in order.

To investigate a failed command, repeat the entry from the report with
the same revision, using
[dedicated fixtures](../CONTRIBUTING.md#build-and-check-flint) for SQL checks.

- [Public contracts](api-compatibility.md) and previous consumers use the
  previous supported stable tag. During stable promotion compare only
  with the latest verified RC of that series. Before the first stable tag the initial comparison is
  [d9aa3f97](https://github.com/assurrussa/flint/commit/d9aa3f97840c08ef1166b6549f9520a2de4900c7).
  For the four [client archives](api-compatibility.md#run-the-checks)
  and `/form`, `PACKAGE_BASE` also starts at `d9aa3f97`. Check both the archive comparison and
  the before/after installations. Each must include React and Vue for
  the full panel SDK and the standalone components.
  Record intentional breaks separately in the [changelog](../CHANGELOG.md).
- First login installs a canonical Go module from the checkout via a file
  proxy in an empty module cache. It verifies the installed SDK archives
  and both client manifests. Generated components, earlier shells and
  the [upgrade matrix](consumer-upgrade.md#rehearse-an-upgrade-and-recovery)
  exercise installed extensions. The historical single-SDK controls
  [run separately](consumer-upgrade.md#exercise-a-one-client-change).
- The Analytics check records both browser clients switching windows after a
  restart with the loopback Google fixture stopped. It requires zero outbound
  attempts on the server and in both browsers. Live account access remains unverified.
- Each source has six fresh installations. The baseline/checkpoint fixture checks
  `d9aa3f97` (and explicit historical fixtures cover `1a962c4e` for the old SSO
  schema and `67bb59eb` for the pre-feature checkout when targeted). All
  installations retain live tabs and queued work through replacement, then
  recover backups. The separate first-schema fixture checks optional reports
  and staff drafts without claiming an earlier published version. `make test-import-restart` separately
  interrupts a split-database worker before and after the business commit.
  `check-all` also replaces the HTTP process while uploading videos for
  products, messages and sellers on each client. Generated extensions must
  type-check against the installed archives in both frameworks.
  `make test-sso` uses local TLS issuers. A production issuer, real iPhone
  and external media processor require independent verification.

### Read the evidence

Keep the entire output directory together, including the candidate patches. `report.json` records
the commit, tree, base, optional base tag, versions, SHA-256 of archives,
manifests and scaffold locks, plus each command and its criteria. Each
successful command has a relative JSON file and a checksum. The final pass
requires all expected results and unchanged inputs. The runner keeps raw
output, fixture credentials, addresses and private test logs out of the report.

`passed` covers the requested mode. `pending` lists outstanding release
decisions. A local pass or a verified RC always has `releaseReady: false`.
Configuration-specific Playwright and Go skips are listed separately in
the evidence. The six invitation and diagnostic runs are mandatory.
Up to 19 configuration-specific skips are allowed. In `check-all.json`,
inspect `result.browser.required` for the six passing cases and
`result.browser.alternatePasses` for all 13 distinct alternatives, even when
there are no skips. Each entry in `result.browser.alternatives` pairs an
actual skip with a pass and records each profile, project, spec and title.
For example, the same notification test can run with host login and
independent login. The profile distinguishes those executions.
`result.browser.profiles` lists the pass counts for each run by profile and
project. The total must agree with the browser summary. Every profile needs
both clients, including each of the three translation configurations. The
runner rejects repeated cases within a single Playwright invocation.
The log and the saved report must show at least 411 browser passes and
both clients for Orders, action forms, the model field revocation on Back,
Inspector and both Wizard storage modes. Regenerate older reports that
lack these fields before publishing. The cross-host appearance test
runs in the React project and covers both clients. The report includes
only known case identifiers and omits the raw browser logs. Bundle
verification checks these records again before local publication.

Review [the allowed cases](../testdata/release/optional.json)
with each test change. A missing mandatory step, unexpected skip, failed
command, missing proof, changed checkout or altered archive blocks acceptance.
Keep reports in trusted storage. Checksums detect accidental changes and
do not authenticate a report from an unknown source.

## Published candidate and promotion

Publication is a separate maintainer action. Publish core (and standalone
`locks`) first, then the six core-dependent adapters (`analytics`, `authhub`,
`gouploads`, `mcp`, `notifyhub`, `oidc`), then `mediaresizer` in dependency
order and fetch all nine tags. Start on the exact tagged core commit. The
following command verifies a published release candidate across all nine modules:

```sh
unset FLINT_CANDIDATE_RC FLINT_RC_REPORT
export FLINT_SDK_VERSION=1.0.0-rc.3
make ui-build
make release-check FLINT_RELEASE_MODE=published \
  FLINT_RELEASE=v1.0.0-rc.3 \
  FLINT_GOUPLOADS_VERSION=v0.1.0-rc.3 \
  FLINT_ANALYTICS_VERSION=v0.1.0-rc.3 \
  FLINT_MCP_VERSION=v0.1.0-rc.3 \
  FLINT_MEDIARESIZER_VERSION=v0.1.0-rc.3 \
  FLINT_AUTHHUB_VERSION=v0.1.0-rc.3 \
  FLINT_NOTIFYHUB_VERSION=v0.1.0-rc.3 \
  FLINT_OIDC_VERSION=v0.1.0-rc.3 \
  FLINT_LOCKS_VERSION=v0.1.0-rc.3
```

Before tagging, `make verify-release` performs the local rehearsal once.
Use `make rehearse-rc FLINT_CANDIDATE_RC=3` only to investigate an installation.
Use `make release-check` for the narrower release checks or published mode.

The official-template install runs external `go get` for the tag. Separate
consumers verify the published modules in empty caches without local proxy
fallback or application replacements. Local Git supplies the expected module
checksums. Before and after the installation matrix, the runner checks that
the public tag targets match the local commits. An adapter tag may descend
from the core commit if its module differs only in the exact Flint versions
and checksums. All nine versions must be on the same release channel.
The upgrade rehearsal still builds its two controlled installations
from Git. Save the complete successful published report before promotion.

Before tagging stable, compare the proposed checkout with the latest RC.
Set `FLINT_RC_REPORT` to the absolute path of that published `report.json`.

```sh
unset FLINT_CANDIDATE_RC
export FLINT_SDK_VERSION=1.0.0
make verify-release VERSION=1.0.0 FLINT_RC_REPORT="$FLINT_RC_REPORT"
```

Only changes to the top-level README, changelog, security policy or Markdown
files directly under `docs/` are eligible for promotion. Code, migrations,
locks, dependencies or built assets changed since the RC require a new
candidate and a fresh acceptance run. The RC report must match the selected
series, module tags, commit, tree and version pins. When the SDK version
changes, compare normalized contents of all four archives and both manifests
to the saved RC proof. The retained RC hashes remain authoritative for a
reused baseline archive, even after the stable build replaces local files. For the
published stable verification,
repeat published mode with `FLINT_RELEASE=v1.0.0`, the actual corresponding
adapter versions and `FLINT_RC_REPORT`. Check the remaining issues and
release criteria before announcing support.

## Upgrade and migration inventory

Keep the existing prefix and key. Independent sign-in includes a
[provider migration](../docs/admin-auth.md#upgrade-existing-sso-links). Stop old
writers before migrating and retain a restorable database backup.
For older installations,
review the [migration examples](../CHANGELOG.md) and the
[upgrade from #177](upgrade-from-177.md) before changing dependencies.

| Scope | What to verify before opening traffic |
| --- | --- |
| Host and panel | Review `go run . migrate:status` for the exact enabled modules. Run the host's migrations including queue tables and the [operations execution migration](../internal/modules/operations/execution_migration.go) if applicable. |
| Separate business writers | Apply [import receipts, store identity and execution records](../internal/importing/store.go) via `flint.ImportMigrations(prefix)` and the journal migrations on each participating writer. |
| Starter only | Check [Starter migrations](../examples/starter/database/migrations/migrations.go), including the demo seller slug. Host applications own their own product data. |
| Optional adapters | Review their schema and storage requirements for the selected versions. Strict panel diagnostics cover only registered checks. |

Pause traffic and writers, drain active work and record a coordinated
recovery point. Install the selected Go versions, run `go mod tidy`,
verify the module graph and refresh any [custom client](../docs/installation.md#match-a-custom-client-to-the-registered-resources).
Run the migrations and [strict diagnostics](../docs/installation.md#check-deployment-readiness)
with the real application configuration. Replace web, workers and client
assets together. Confirm identity, row visibility, uploads, queue and history.
On mismatch keep traffic closed and follow the [recovery procedure](consumer-upgrade.md#restore-an-installation-with-separate-databases).

## Local `flint-assets` and npm release

Use `make release-build VERSION=1.0.0-rc.3` for a preview in a fresh directory.
The previous `release-assets-local` command requires an empty staging directory.
GitHub Actions only builds and tests the release artifacts. See
[local publication from macOS](local-release.md) for one-time GitHub SSH
setup, the npm token in Keychain, verification of the reviewed files and
recovery. The publisher checks SSH access to both repositories before it
writes any refs. Public module checks continue to use HTTPS.

## Support

File reproducible, non-sensitive issues with the commit or release tag, SDK,
contract, selected adapters, browser and database versions. Include a minimal
case and the failed check ID. Follow the [v1 compatibility policy](api-compatibility.md#migration-policy)
for deprecations and [private disclosure instructions](../SECURITY.md) for
suspected vulnerabilities.
