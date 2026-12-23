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

## Version set for `v1.0.0-rc.3` (and `v1.0.0` promotion target)

| Component | Version or selection |
| --- | --- |
| Go and Laravel Go | Go 1.27.5, `go.laravel.com v0.5.0` and `laravel/go v0.5.0` at `c849ba1` |
| Embedded UI and custom clients | React and Vue SDK `1.0.0-rc.3` for RC testing (`1.0.0` on stable promotion), client contract `9`, `github.com/assurrussa/flint-assets@v1.0.0-rc.3` (`v1.0.0` on stable promotion). Compare the fingerprint and bytes, even if the version is unchanged. |
| Builder | Node 24, npm, TypeScript and Vite from the lockfiles. Use Python 3.9+ and GNU Make. |
| Browser tests | Chromium from the Starter Playwright installation |
| Local stores | SQLite, PostgreSQL 17, MySQL 8.4, Redis 7 |
| Core (`github.com/assurrussa/flint`) | `v1.0.0-rc.3` for RC testing / `v1.0.0` on stable promotion (the checkout commit in local mode, the exact core tag in published mode) |
| All 8 optional adapters (`integrations/*`) | `v0.1.0-rc.3` for RC testing / `v0.1.0` on stable promotion across `analytics`, `authhub`, `gouploads`, `locks`, `mcp`, `mediaresizer`, `notifyhub`, and `oidc` (matching `testdata/release/versions.json` and `scripts/release_modules.py`) |

For each candidate, record the actual selected module graph in
`test-integrations.json`. See [optional integrations](../docs/integrations.md).

Run [the real processor fixture](../examples/starter/VIDEO.md#verify-a-real-media-resizer)
separately on the same clean commit. Keep the resulting `real-media.json` with
the release evidence. The HTTP simulator in B2.3 and the optional browser
skip in coverage do not verify a processor deployment.
A consumer of core alone needs none of the optional services.

## Rehearse the module set

Use the intended core commit as `HEAD` and fetch all existing tags first.
Uncommitted edits are excluded. To run just the proposed installation matrix,
choose a fresh directory outside the checkout.

```sh
export FLINT_SDK_VERSION=1.0.0-rc.3
export FLINT_CANDIDATE_RC=3
export FLINT_REPORT_DIR="$(mktemp -d "$TMPDIR/flint-rc.XXXXXXXX")"
make ui-build
make rehearse-rc FLINT_CANDIDATE_RC=3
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
After separate approval for publication, keep the core commit fixed and
prepare the dependency changes in order on a branch descending from it.

1. After core is available (along with `locks`, which has no Flint core
   dependency), apply `01-core-adapters.patch`. Verify all six core-dependent
   adapters (`analytics`, `authhub`, `gouploads`, `mcp`, `notifyhub`, `oidc`)
   against the published core before releasing them.
2. Apply `02-mediaresizer.patch` after GoUploads is available. MediaResizer
   needs both the core and GoUploads pins.
3. Apply `03-starter.patch` for Starter after all nine modules are available.
   The test removes development replacements only in its consumer copy.

Keep these commits off the core promotion path. They change dependencies
and would otherwise require another RC. The local `make test-integrations`
and `make release-check` run the current manifests and the rehearsal. Their
integration evidence includes a separate `candidate` result. Only the direct
rehearsal and integration commands export patches to a retained output directory.
Local installation leaves B2.1 unverified.

## Before a tag

Start Docker locally and have `postgres:17-alpine`, `mysql:8.4` and
`redis:7-alpine` available. The checks use loopback ports and private
temporary directories. They do not pull images or require host database URLs.
Use an output directory outside the checkout. Do not share the browser ports
with a second test run. The suite needs the historical Git objects for
the [previous clients](../README.md#quick-checks-during-development), npm
dependencies, Go modules and the official Laravel Go template.

```sh
export FLINT_SDK_VERSION=1.0.0-rc.3
export FLINT_CANDIDATE_RC=3
make deps
make lint-install
make browser-install
make ui-build
make ui-check-generated
make docs-check
make test-sqlite-quickstart
make check-fast
export FLINT_REPORT_DIR="$(mktemp -d "$TMPDIR/flint-reports.XXXXXXXX")"
make release-check FLINT_RELEASE_MODE=local FLINT_CANDIDATE_RC=3
```

Keep both variables exported through local checks. The generated SDK pages
identify the public contract. The reference check also verifies the packed
SDK version against the client manifest and the selected build version.
Retain a fresh report and rehearsal on the exact commit being considered.

Note: a passing local `FLINT_CANDIDATE_RC=3` run validates the local candidate
checkout only (`releaseReady: false`) and does **not** prove readiness for
stable `v1.0.0` (which requires a published RC acceptance report and `FLINT_RC_REPORT`
promotion verification).

The runner wraps `make check-all` once. Its Go tests, lint, generated-file
verification, DataGrid, browser matrix and clean consumers share one result.
The two coverage profiles and the other Go-only checks can run concurrently
with this suite. In `check-all.json`, read `result.timings.stages` for each
target's start offset and duration. The outer time in `report.json` also
includes provisioning and removing the database containers.

Client compatibility rebuilds Starter assets and API consumers use the Vite
cache, so they wait for `check-all` to finish. The remaining checks can run
up to three at a time. With four or more [stage slots](../CONTRIBUTING.md#additional-targeted-checks),
two upgrade paths can also run together. Each has its own module proxy,
module cache, hosts and databases. Each clean consumer builds its own test
executable from the installed module. Set `FLINT_TEST_SERIAL=1` to run the
checks and browser clients in sequence without changing the test selection.

To investigate a failed command, repeat the entry from the report with
the same revision, using
[dedicated fixtures](../CONTRIBUTING.md#build-and-check-flint) for SQL checks.

- [Public contracts](api-compatibility.md) and previous consumers use the
  previous supported stable tag. During stable promotion compare only
  with the latest verified RC of that series. Before the first stable tag the initial comparison is
  [d8ec20ff](https://github.com/assurrussa/flint/commit/d8ec20ff82e08480625ce901be523b3de6eb26ff).
  For the four [client archives](api-compatibility.md#run-the-checks)
  and `/form`, `PACKAGE_BASE` also starts at `d8ec20ff`. Check both the archive comparison and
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
  `d8ec20ff` (and explicit historical fixtures cover `67f0598` for the old SSO
  schema and `a9e49f4a` for the pre-feature checkout when targeted). All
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

Keep the entire `flint-release-*/` directory together. `report.json` records
the commit, tree, base, optional base tag, versions, SHA-256 of archives,
manifests and scaffold locks, plus each command and its criteria. Each
successful command has a relative JSON file and a checksum. The final pass
requires all expected results and unchanged inputs. The runner keeps raw
output, fixture credentials, addresses and private test logs out of the report.

`passed` covers the requested mode. `pending` lists outstanding release
decisions. A local pass or a verified RC always has `releaseReady: false`.
Configuration-specific Playwright and Go skips are listed separately in
the evidence. Review [the allowed cases](../testdata/release/optional.json)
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

For local candidate rehearsal prior to tagging, pass `FLINT_CANDIDATE_RC=3`
(`make release-check FLINT_RELEASE_MODE=local FLINT_CANDIDATE_RC=3` and
`make rehearse-rc FLINT_CANDIDATE_RC=3`). Local rehearsal verifies the candidate
on the local checkout and never proves readiness for stable `v1.0.0`.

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
make ui-build
make release-check FLINT_RELEASE_MODE=local FLINT_RC_REPORT="$FLINT_RC_REPORT"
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

You can build and publish `github.com/assurrussa/flint-assets` and the four
compiled npm packages directly from a local checkout without waiting for
GitHub Actions (`.github/workflows/release-assets.yml` runs the same build
automatically on version tags):

```sh
make release-assets-local FLINT_RELEASE_VERSION=1.0.0-rc.3 FLINT_ASSETS_DIR=../flint-assets
```

`build_flint_assets.py` preserves `.git` inside `FLINT_ASSETS_DIR`, replaces
all generated Go/dist files cleanly, and runs `go test -count=1 ./...` in the
staged `flint-assets` module. After verifying the diff in `../flint-assets`,
commit and tag it locally and publish the four compiled packages in
`ui/packages/` (`--tag next` for pre-releases; reserve `--tag latest` for
stable `v1.0.0`):

```sh
cd ../flint-assets
git add -A && git commit -m "Release v1.0.0-rc.3" && git tag v1.0.0-rc.3 && git push origin main --tags
```

```sh
for pkg in flint-react flint-vue flint-react-components flint-vue-components; do
  npm publish "ui/packages/$pkg" --access public --tag next
done
```

## Support

File reproducible, non-sensitive issues with the commit or release tag, SDK,
contract, selected adapters, browser and database versions. Include a minimal
case and the failed check ID. Follow the [v1 compatibility policy](api-compatibility.md#migration-policy)
for deprecations and [private disclosure instructions](../SECURITY.md) for
suspected vulnerabilities.
