# Test a consumer upgrade

## Upgrade the Go module and SDK on existing data

Run the following from the repository root with Go, Python 3, Node, npm
and the Starter's [Chromium installation](../CONTRIBUTING.md#build-and-check-flint).
Choose **trusted local commits**. The test builds and runs their code.

```sh
# Upgrade from the selected commit to the working tree.
FLINT_TEST_UPGRADE_FROM=a130edd make test-upgrade

# Require the strict writer check on the candidate when upgrading from bd55f25.
FLINT_TEST_UPGRADE_FROM=bd55f25 FLINT_TEST_UPGRADE_STRICT=1 make test-upgrade

# Reproduce a Go-only update and a release changing both SDKs.
FLINT_TEST_UPGRADE_FROM=fd9e66c FLINT_TEST_UPGRADE_TO=d26490b make test-upgrade
FLINT_TEST_UPGRADE_FROM=a130edd FLINT_TEST_UPGRADE_TO=bd55f25 make test-upgrade
```

The [runner](../scripts/test-upgrade.sh) installs two pinned Flint modules
through a private file proxy with Go workspaces disabled. The consumer
uses no local `replace`. The starting revision must include the independent
Starter, its administrator fixture, the Catalog field and guide, and both
SDK archives. Both archives can stay the same, either one can change,
or both can change. The target must include the operation execution
migration from `5680d48`.
Use `a130edd` as the starting revision to exercise that schema change.
When the original installation already has this migration, the runner
reports it as already present and checks preservation across the upgrade.

The [shop](../testdata/upgrade/main.go) uses the original Starter's
bootstrap, a local category field and a page under `/panel/guide` guarded
by a host policy. React and Vue each get a private SQLite database and
file store. Only the initial install runs the seeders and creates the test
administrators. [Chromium](../testdata/upgrade/upgrade.spec.mjs) signs in,
assigns a role, changes a personal grid preference and creates a product
with revisions and a photo through the panel. It also queues a CSV export
with the worker stopped so the upgrade has a pending operation to migrate.

After the old processes stop, the runner changes the Go dependency and
runs `flint-ui` for each client. It compares the installed archives with
their respective Go releases. For each lockfile it checks the archive's
SHA-512 integrity, version, dependencies, peer ranges and peer metadata
against the actual packed manifest.
The archive bytes determine whether a client needs a rebuild, even when
the npm version stays the same.

- An unchanged SDK keeps the original lockfile and `dist`. The runner
  compares the hashes of all those files and runs the old client against
  the new server.
- For a changed SDK the disposable host adopts the new scaffold's Vite
  peer when needed. The runner checks the host sources before this
  explicit edit and again after the SDK refresh. It runs `npm ci`, type
  checking and a clean build. Only that client loses its previous `dist`.

The runner checks the host sources including Go policies, models, entry
points, fields, pages, slots and Vite configuration. It prints the commit
pair and each client's result. It runs migrations twice, compares migration
status, and checks `flint:doctor --json` against the custom client.
Set `FLINT_TEST_UPGRADE_STRICT=1` for the release candidate. The upgraded
server must report a successful panel schema check with `--strict`. The
original server and historical pairs use the original command by default.
A read-only SQLite check inspects the operation columns, index and
migration state before the upgrade and after each migration pass. It
verifies the execution protocol and the exact owner, ID, state and encrypted
payload of the queued export.

New browser sessions verify the original role grant, personal preference,
version comparison and downloaded photo bytes. A member can open the
custom page. Direct administrator, photo and creation requests return
HTTP 403. The product editor outside the member's scope returns HTTP 404.
Two tabs trigger HTTP 409, reconcile the name and retain an unsaved
price. The upgraded client also creates another product.

This opt-in test removes its temporary installation on exit. It covers
fresh logins on both versions. The [recovery rehearsal](#rehearse-an-upgrade-and-recovery)
keeps the original browser open and exercises real workers and SQL servers.

### Exercise a one-client change

The following synthetic fixtures combine compatible archives in the
disposable target checkout. The first updates React only, the second Vue
only. The runner labels these tests separately from the real release pair.

```sh
FLINT_TEST_UPGRADE_FROM=a130edd FLINT_TEST_UPGRADE_TO=bd55f25 \
  FLINT_TEST_UPGRADE_FIXTURE_KEEP_SDK=vue make test-upgrade
FLINT_TEST_UPGRADE_FROM=a130edd FLINT_TEST_UPGRADE_TO=bd55f25 \
  FLINT_TEST_UPGRADE_FIXTURE_KEEP_SDK=react make test-upgrade
```

The runner also runs negative controls in a temporary copy before building
the consumer. To test the guards against a damaged archive, wrong integrity,
a modified bundle or changes to host code on their own, run
`python3 -B scripts/test_upgrade_client.py`.

## Rehearse an upgrade and recovery

Use a local Docker daemon with the images `postgres:17-alpine` and
`mysql:8.4` already available. The [matrix](../scripts/upgrade_matrix.py)
builds the shop above from two trusted commits. It defaults to `HEAD` and
the most recent stable version listed in [versions.json](../testdata/release/versions.json).
Before the first stable release, its default source is `d9aa3f97`. Commit the candidate first. The source
revision needs the directory fixture, section editor and queued CSV export.
The target needs strict diagnostics. Mixed SDK fixtures are rejected.

```sh
make test-upgrade-matrix

# Also exercise the last pre-feature checkout.
FLINT_TEST_UPGRADE_FROM=67bb59eb FLINT_TEST_UPGRADE_TO=HEAD make test-upgrade-matrix

# Debug both clients on one engine.
sh scripts/test-upgrade.sh --matrix sqlite
sh scripts/test-upgrade.sh --matrix postgres
sh scripts/test-upgrade.sh --matrix mysql
```

For the separate RC migration rehearsal, first fetch the published source
tag. From a later candidate checkout, select its **target** SDK and RC number.
For example, when testing RC.4 against RC.3, run

```sh
FLINT_SDK_VERSION=1.0.0-rc.4 FLINT_CANDIDATE_RC=4 \
  make test-upgrade-matrix FLINT_TEST_UPGRADE_FROM=v1.0.0-rc.3
```

For a stable target, unset both overrides. Set `FLINT_TEST_UPGRADE_TO` to an
exact local release tag to select a tagged target instead of HEAD.
The source must be RC.3 or later in the 1.0.0 series and an ancestor of
the target. The harness builds and checks each SDK separately, even if the
UI trees match. Only stable releases belong in `upgradeFrom`.

Each engine runs React and Vue against separate databases and file stores.
The harness creates private SQLite files or fresh Docker containers with
random credentials and loopback-only ports. It ignores host application
DSNs and never connects to a deployed panel. It uses the database queue and
local private storage. Rehearse any external disks and queue brokers with
their own snapshot and recovery tools before deployment.

1. Keep the installed executable and both client builds. Prepare one
   independent account with a linked identity. Sign in, grant a
   role, change a grid preference, save a product and its photo, then queue
   a CSV filtered to pickup orders. Open two editors and enter drafts.
2. Stop web writes while the worker is idle. Verify that exactly one job
   is pending and unreserved. Record the UTC recovery point and save a
   database backup and a matching copy of storage.
3. Run the candidate migrations twice. Check the original account,
   issuer and subject under provider key `default`. The fixture enables the
   provider only for offline migration commands. A separate `make test-sso`
   exercises sign-in. Compare the records and queue and run `flint:doctor --json --strict`. Start the new web process on the
   same origin with the same app key. Verify the original session, role
   boundaries, history, revision, preferences and photo. Save in one tab,
   resolve HTTP 409 in the other and keep the neighboring price draft.
4. Process the old envelope with the candidate worker. Download the exact
   two-line CSV, redeliver the same job and verify one unchanged result.
   Grant a second user export access, produce one file and queue another.
   Revoke the grant, check HTTP 403 on the file, and verify the pending
   operation fails with `forbidden`. Sign out from a separate tab and
   submit a stale draft. Verify HTTP 419, a fresh login and no draft replay.
5. For candidates with Analytics and venue drafts, the Starter opens the
   upgraded database with the same employee. It reads a saved
   [first-schema fixture](../testdata/upgrade/optional-v1.json) and saves a
   Wizard draft through the browser. Turn both features off, verify direct
   access is closed and compare the stored entries. Turn both back on and
   repeat after restoring to an isolated database. Check the seven-day
   report, the contacts step, the revision and all saved answers. This
   exercises pre-release data formats without contacting Google. It
   requires OpenSSL to generate a disposable key.
6. Stop the candidate and restore the original snapshot to a new database and
   directory. Compare the original SSO schema, account link, job envelope,
   records and file hashes.
   Start the previous web executable with its matching client, verify
   browser access and process the original queue using the old executable.
   The recovery timer starts after candidate shutdown and ends after the
   browser downloads the verified CSV.

The runner prints one `PASS upgrade` line per completed combination.
Set `FLINT_REPORT_DIR` to a fresh directory for a machine-readable
`upgrade-matrix.json` with both commit IDs, UTC snapshot times and recovery
durations. Only a complete six-cell result qualifies for release checks.
Named stable sources must be supported by `upgradeFrom`. For a supported
jump, rehearse the direct path from the exact starting tag, with no
intermediate migrations. For an unlisted path, upgrade through a supported
intermediate version first. A trusted commit pair is useful for diagnosis
and does not change the support list.

### Restore an installation with separate databases

Pause traffic, scheduled jobs and every other writer on both databases.
Stop accepting new jobs, let active workers finish, then pause the workers.
Keep the old executable, client assets and configuration, with the original
encryption key in its secret store. Record a single recovery point while
writes stay paused. Capture the panel and business databases, file stores
and queue at that point. Record their snapshot references and outstanding
operation IDs together. Separate transactions alone cannot establish a
common recovery point.

If a schema change prevents a binary rollback, restore the full set into
an isolated environment. Keep both copies until validation is complete.
Compare the business import receipts and affected records with the panel
operation states and outstanding jobs. Follow the
[operation recovery protocol](../docs/background-operations.md#recovery-and-retention)
for committed imports awaiting publication. Run `make test-import-restart`
to exercise that interruption independently. A retry must publish the
existing result without applying the rows twice. If the two sides disagree,
keep writes paused and reconcile the receipts before resuming delivery.
Verify access, record revisions, media hashes and queue depth before
reopening traffic. Account for writes since the snapshot separately.

## Test an existing Catalog installation

Use this check when changing Flint's public client components, section
protocol or client preparation command. The [Catalog package](../docs/modules-and-slots.md)
is installed into two test applications with different models, policies and URL
prefixes. The applications keep their original editors and extension code.

From the Flint repository root, select a **trusted local commit** that contains
the Catalog examples and both SDK archives. The last revision before
the compact panel redesign is a useful baseline. To check a server-only
update, choose a revision with matching SDK archives.

```sh
FLINT_TEST_CATALOG_UPGRADE_FROM=72b814a make test-extensions
```

For just the Catalog scenarios, run the following from the repository root.

```sh
(cd examples/starter && FLINT_TEST_CATALOG_UPGRADE_FROM=72b814a sh web/test-clean-consumer.sh catalog)
```

The [runner](../examples/starter/web/test-clean-consumer.sh) reads the old
files from Git into a disposable directory. It builds the original React and
Vue clients with their own SDKs and a packaged copy of the old Catalog UI.
It packages the old Go module and compiles the original shop and warehouse
models and policies against the current Flint release fixture. Both use the
current Starter test bootstrap and fresh SQLite databases.

For each client the runner calls `flint:prepare-ui` in the existing project.
The command must deliver the selected SDK and preserve the entry point, Vite
configuration, package manifest and lockfile. The test adds a host-specific
attribute in the original entry point and checks it in the upgraded browser.
The runner also damages its temporary SDK and restores it with
`go run github.com/assurrussa/flint/cmd/flint-ui -client vue` (or `react`)
from the host project. This recovery command works before the host boots.
For an older client, adopt the new scaffold's [extension check](../docs/modules-and-slots.md#check-installed-extensions)
and [match its Vite peer](../docs/upgrading.md#refresh-an-existing-custom-client) in the host's own `package.json`. Check any existing
`tsconfig.json` against the matching [React](../ui/scaffold/react/tsconfig.json)
or [Vue](../ui/scaffold/vue/tsconfig.json) configuration.

For a changed SDK the runner sets the old build aside, refreshes the
lockfile with `npm install --package-lock-only ./flint-sdk.tgz`, runs
`npm ci`, checks types and rebuilds the original Catalog client. An
unchanged SDK keeps the original lockfile and bundle. Both paths verify
the archive's SHA-512 integrity and open the shop in Chromium to check
the existing entry point and editor before installing any overrides.

As a separate extension test, the runner adds
[a second package and a host override](../docs/modules-and-slots.md#combine-packages-and-replace-one-editor),
runs `npm ci` and checks both installed packages against the archives and
lockfile. It injects a type mismatch into disposable copies of the lazy pages,
editors, slot and application sources. The test requires TS2322 for each
file and checks that unrelated dependencies remain outside the program.
After restoring the sources it runs `npm run typecheck:extensions` again
and builds the client. The host's alias, Vite configuration, TypeScript
exclusions and incremental cache must survive both passes.

The [Playwright checks](../examples/starter/web/tests/catalog-package.spec.js)
run on **the upgraded clients**. They exercise the custom code editor in
two resources, a scoped table and independent section forms. A second tab
changes the SKU. The first tab receives HTTP 409, accepts the current SKU
and retains its price draft until the operator explicitly saves it.
The shop rejects an editor's direct page visits and section write with
HTTP 403. The warehouse permits the editor to open the same views.

Without `FLINT_TEST_CATALOG_UPGRADE_FROM`, the normal clean install uses
the current package and SDK and needs no Git history. For deployment, follow
the [upgrade instructions](../docs/modules-and-slots.md#upgrade-an-existing-client) and
check your own host's policies, custom fields and persistent data separately.

## Check a mobile edit

The [mobile test](../examples/starter/web/tests/mobile-edit.spec.js) runs on
both clients in the standard Chromium suite. From the repository root, after
[setting up the Starter](../CONTRIBUTING.md#build-and-check-flint), run it separately
with WebKit as follows.

```sh
(cd examples/starter/web && npx playwright install webkit)
make starter-assets
FLINT_TEST_MOBILE_WEBKIT=1 npm --prefix examples/starter/web run test:browser -- tests/mobile-edit.spec.js
```

The test filters categories, opens an editor, clears a required field and
submits to the server. It checks focus, the error description, the unsaved
description and the visibility of the Save button. After correction it
checks that the filter survives and the change persists across a reload.

The test reduces the viewport height from 844 to 460 CSS pixels. On a
physical iPhone, repeat these steps in Safari with the keyboard open.
Check that the focused input and the Save button remain reachable above
the keyboard, including after the server returns the validation error.
