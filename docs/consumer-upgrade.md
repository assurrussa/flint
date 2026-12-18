# Test a consumer upgrade

## Upgrade the Go module and SDK on existing data

Run the following from the repository root with Go, Python 3, Node, npm
and the Starter's [Chromium installation](../README.md#build-and-check-flint).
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
- A changed SDK gets a refreshed lockfile, `npm ci`, type checking and a
  clean build. Only that client loses its previous `dist`.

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
fresh logins on both versions. Test live session continuity, external
storage, worker restarts and production SQL drivers separately.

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

## Test an existing Catalog installation

Use this check when changing Flint's public client components, section
protocol or client preparation command. The [Catalog package](catalog-package.md)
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
For an older client, adopt the new scaffold's [extension check](catalog-package.md#check-installed-extensions)
and missing development dependencies in the host's own `package.json`. Check any existing
`tsconfig.json` against the matching [React](../ui/scaffold/react/tsconfig.json)
or [Vue](../ui/scaffold/vue/tsconfig.json) configuration.

For a changed SDK the runner sets the old build aside, refreshes the
lockfile with `npm install --package-lock-only ./flint-sdk.tgz`, runs
`npm ci`, checks types and rebuilds the original Catalog client. An
unchanged SDK keeps the original lockfile and bundle. Both paths verify
the archive's SHA-512 integrity and open the shop in Chromium to check
the existing entry point and editor before installing any overrides.

As a separate extension test, the runner adds
[a second package and a host override](catalog-package.md#combine-packages-and-replace-one-editor),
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
the [upgrade instructions](extensions.md#upgrade-an-existing-client) and
check your own host's policies, custom fields and persistent data separately.

## Check a mobile edit

The [mobile test](../examples/starter/web/tests/mobile-edit.spec.js) runs on
both clients in the standard Chromium suite. From the repository root, after
[setting up the Starter](../README.md#build-and-check-flint), run it separately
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
