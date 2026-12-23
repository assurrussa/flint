# API compatibility

Before changing a public type, compare the working tree to a trusted local
commit or tag. The RC.3 baseline is `d8ec20ff` for Go, the panel SDKs,
Catalog and all four archives, including `/form` and `/controllers`.
For subsequent release candidates compare against the previous supported
stable tag in [versions.json](../testdata/release/versions.json). Stable
promotion requires the verified RC from the same series. Compare all eight
adapter modules (`analytics`, `authhub`, `gouploads`, `locks`, `mcp`,
`mediaresizer`, `notifyhub`, `oidc`) even when only the core changes. A clean core install
must exclude `google.golang.org/api`. Check the exact selected versions
in the `dependencies` section of the integration evidence.
Review all intervening changes. Moving the base to make an unexplained
difference disappear defeats this check.

## Run the checks

Use the [repository setup](../CONTRIBUTING.md#build-and-check-flint) with the
pinned Go toolchain and the installed UI dependencies. Fetch any missing
Git history first. The browser checks execute code from the older revision,
including its application fixtures and workspace reader.

```sh
export FLINT_SDK_VERSION=1.0.0-rc.3
export FLINT_CANDIDATE_RC=3
export FLINT_REPORT_DIR="$(mktemp -d)"
make ui-build
make check-api FLINT_API_BASE=d8ec20ff
make ui-check-generated
make test-api-consumers FLINT_API_BASE=d8ec20ff
```

To repeat the comparison from before the RC.3 reset, run both commands with
`FLINT_API_BASE=04cfbed0 FLINT_API_COMPONENT_BASE=04cfbed0 FLINT_API_CATALOG_BASE=04cfbed0`.
Keep both full `flint-api-*/report.json` files with the revision and command logs.
The inventory should report the [documented removals](../CHANGELOG.md#breaking-changes)
in core and the two panel SDKs and exit nonzero. Run the consumer command
separately even after that exit. Stop on any additional break, missing
report, unexpected revision, failing consumer or `unverified` result.

The first command uses the same reader for both revisions. It records
the selected commit, candidate HEAD and dirty state, Go declarations,
client inventories and package results in a new directory under
`FLINT_REPORT_DIR` or the system temporary directory. The command prints
its report path. Check a clean tree when preparing a release.

| Result | Meaning |
| --- | --- |
| `compatible` | Existing declarations passed the checks. Optional component props can remain compatible. |
| `additive` | The inventory gained declarations or identifiers without losing earlier ones. Test old callers. |
| `breaking` | A declaration disappeared, changed incompatibly or failed client type checking. The command fails. |
| `unverified` | An earlier step could not complete, for example a missing revision or failed Go build. The command fails. |

Go export data covers the active platform and build tags. The reader follows
reachable Flint types through aliases, fields, methods and callback signatures.
It reads each nested integration from its own module directory. A new adapter
such as [Analytics](../integrations/analytics/README.md) is additive on its
first comparison. `make check-fast-go` also checks that core and minimal
stay independent of Analytics and that its exported declarations keep
Google SDK, OAuth and Spatie types private.
A field of `flint.Module` stays public even when declared in `internal/panelweb`.
The comparison includes constant values, error variables, constraints,
struct tags, comparability and both method sets. It checks promoted fields
even through private embedded types. Renaming a method parameter preserves
an ordinary interface, while adding a required method breaks existing
implementations. The reader can conservatively flag type spellings or
changes to alias targets. Imported dependency types
are identified by name. Test their behavior in the actual host.

For each React and Vue archive, the check loads the published TypeScript
declarations and verifies the `types` and `import` targets of `.`, `./datagrid`
and `./form`. The full SDKs also expose `./controllers` and `./build`. Standalone components must
include the styles and have only their own framework as a peer dependency.
The built panel manifests must preserve the client, contract,
page, field and slot identifiers and all previously enabled capabilities.
Adding a capability is additive. Disabling or removing one is breaking.

For a Go-only upgrade, also check the capabilities required by the
application against the client that will actually be deployed. See
[custom client recovery](../docs/installation.md#match-a-custom-client-to-the-registered-resources).
The SDK version alone cannot distinguish two client builds with different
capabilities.

The `flint` section of the SDK's `package.json` and the generated client
manifest carry the same SDK identity. The fingerprint is SHA-256 over the
sorted relative package paths and their content digests. Text inputs use
LF line endings. The staged package metadata excludes the fingerprint
itself. Archive bytes, timestamps, local paths and host extensions are
outside the input set. A custom build reads this identity from the installed
package. Editing files under `node_modules` does not refresh it.

The candidate TypeScript and Vue toolchain checks both revisions' source
entry points for changes to functions, component props, events and named
types. The probes check argument tuples so that dropping an optional
parameter such as `flintBuild`'s options breaks the check. For generic
interfaces and aliases, the probes try each previously accepted number
of type arguments, including omitted defaults. They use concrete payloads
for unconstrained parameters and simple exported constraints such as
`GridRow`. Other constraints fall back to `any`. Check custom specializations
and overloads in the consuming project.
Run `ui-check-generated` to verify the archives, generated assets and
scaffold lockfiles match the candidate source.

The consumer check runs both old standalone DataGrid examples unchanged
against the new renderers. A separate browser fixture uses a simulated
workspace endpoint. In React and Vue, it saves column order, visibility,
width and `narrowMode` with the previous revision, then reopens the grid with
the candidate. It checks the rendered table and mobile summary, changes
the settings and reloads to verify the candidate's writes.

The consumer check then builds the earlier [Catalog package](../docs/catalog-package.md) and runs
both hosts on React and Vue. The Catalog fixture predates the compact panel
redesign, so it has a separate baseline. For only the standalone grids use
`make test-api-grid`. Run browser suites sequentially. These tests use fresh
databases. See [installation upgrades](consumer-upgrade.md) for existing data.

The final step builds four independent applications. Each installs the
previous archive, runs `npm ci`, checks types and opens a form and a table in
Chromium. It repeats the same steps after replacing the archive and updating
the lockfile. Both rounds check validation, submission, a row with no action,
keyboard activation and a 320 px viewport. The full SDK builds must preserve
a custom page. Run `make test-components` for the minimum framework versions.

The report includes `packageBase`, `head` and an `archives` entry per package.
Compare archive SHA-256 and lockfile integrity even when the version is
unchanged. The upgrade also checks every installed file and hashes the host
sources before and after. For a separate trusted baseline, set
`FLINT_API_COMPONENT_BASE` to the same revision for both checks.

## Supported surface for the first release

The core module covers these import paths under `github.com/assurrussa/flint`.

| Area | Packages |
| --- | --- |
| Composition, resources and extensions | root, `crud`, `dashboard`, `ext`, `resource`, `resource/fields`, `tags` |
| Standalone grids and Laravel binding | `datagrid`, `datagrid/laravel` |
| Standalone forms | `form` |
| Host features, AI, MCP and observability | `ai`, `appearance`, `authmail`, `inspector`, `mcp`, `otp`, `realtime`, `sociallogin`, `telemetry`, `workflows/admininvite` |

Use keyed struct literals. Additional fields need a safe zero value and
a previous consumer build. Preserve error identities and status codes,
including the distinction between inaccessible and missing records.
Check authorization, side effects and saved data with regression tests.

For both `@assurrussa/flint-react` and `@assurrussa/flint-vue`:

- The main entry exports components, typed props, callbacks and workspace
  helpers. Preserve required inputs, callback arguments and slot children.
  Additional props must be optional.
- `/controllers` exports headless form, section, command, batch-edit, gallery,
  profile and tree-picker controller factories, write-engine and focus
  primitives, and companion helpers.
- `/build` accepts extension IDs, pages, fields, slots and explicit overrides.
  Keep the same keys in host registrations and build configuration.
  Existing application-owned files must survive SDK refresh.
- [`/form`](../docs/standalone-forms.md) includes the controlled Form, field descriptions,
  string and boolean values, field errors, change and submit events.
- `/datagrid` includes DataGrid, GridLayoutEditor, layout helpers and grid
  types. Preserve column keys and callbacks such as `onLayoutChange`,
  `onNarrowModeChange`, `onSort` and `onAction`. Keep [workspace](../docs/workspace.md)
  entries under `grid:<key>` with their revision, column order, widths,
  visibility, pins, views and `table` or `summary` mode.

The same v1 policy covers [standalone components](../docs/components.md) in
`@assurrussa/flint-react-components` and `@assurrussa/flint-vue-components`.
It covers root and subpath imports, documented types, props, events, styles
and behavior. Applications can use Form or DataGrid without a panel.

Private helpers, generated chunk names, example implementations and
undocumented deep imports have no compatibility guarantee. Optional
integration modules have separate versions and remain experimental until
their own functional checks pass. A passing API report alone does not
establish release readiness.

## Migration policy

Record each intentional pre-v1 break in the release notes with affected
versions, the old and replacement calls, a migration example and the
consumer test result. Explain any configuration or data migration.
See the [host migration examples](../docs/upgrading.md#update-go-callers-before-changing-versions)
for positional `resource.GridPresentation` and `resource.GridFilterLinks` literals.

For the stable v1 line, deprecate a supported call with a documented
replacement first. Retain the old call for the remainder of v1 and
consider removal at the next major version. Keep separate release notes
for CLI behavior, including any new required flags, because Go and
TypeScript comparisons cannot detect those changes.

### Lists and sign-in before v1

Use keyed Go literals for `flint.Grid`, `resource.RecordActionInfo` and
`flint.IndependentAuthConfig`. These structs gained optional fields. A
positional literal lists every field, so it must change before recompiling.
For example, replace `flint.IndependentAuthConfig{security, adapter, false, "", nil}`
with `flint.IndependentAuthConfig{Security: security, Providers: []flint.SSOProvider{{Key: "default", Label: "Single sign-on", Adapter: adapter}}}`.
A consumer using all three positional literals built at `ee7741f9` and
failed after the new fields were added. These replacements build on both
revisions, so the host can migrate before updating Flint.

```go
grid := flint.Grid{Title: "Posts"}
publish := resource.RecordActionInfo{Key: "publish", Label: "Publish"}
signIn := flint.IndependentAuthConfig{
    Security:  security,
    Providers: []flint.SSOProvider{{Key: "default", Label: "Single sign-on", Adapter: adapter}},
}
```

- [Migrate existing independent SSO links](../docs/admin-auth.md#upgrade-existing-sso-links)
  with `Providers`. An existing site login needs no change.
- Leave `Grid.SummaryFields` empty to show all projected fields. Set it to
  [a short list of keys](../docs/grids.md#choose-fields-for-narrow-screens) for narrow screens.
- Existing commands stay in the row menu. Use [`Primary()`](../docs/resource-actions.md#keep-one-command-in-the-row)
  on one builder to put its button in the row.
- Use `crud.AllRows[Product]` for an existing scope that only returns its
  input. Keep tenant predicates, eager loads and application scopes unchanged.

### Panel routes before v1

The route helpers introduced in #270 work with ordinary Go slices. Through
`a11de5a`, `Prefix` returned an unnamed slice. Its result now has group
methods. Direct use in `Module.Routes` or assignment to `[]flint.Route`
still works. If the application stores the function itself, update its type.

```go
// Before
var group func(string, ...flint.Route) []flint.Route = flint.Prefix
// After
var group func(string, ...flint.Route) flint.Routes = flint.Prefix
// Or let Go infer the signature
group := flint.Prefix
```

Each `.Can(key)` adds a requirement. If a previous declaration used
`.Can("reports.view").Can("reports.edit")` to replace the first permission,
use only `.Can("reports.edit")` for that behavior. For an entire section,
use `flint.Prefix("/reports", routes...).Can("reports.view")`. This applies
to every direct endpoint and its authorized links. Use a host `.Policy`
for alternatives. Keep query strings in generated links. Paths with dot
segments or queries fail registration. Laravel optional parameters such
as `/{id?}` still work.

Prefer keyed fields such as `flint.Navigation{ID: "sales", Title: "Sales"}`
for navigation declarations. Existing declarations and icons from a
dynamic badge keep working. These changes require no data migration.
For the standalone grid introduced in #270, use keyed `flint.GridAction`
literals to allow for the new `Icon` and `Overflow` fields. `RenderGrid`
now projects only declared columns from `GridRow.Values`. Pass any revision
needed for a write in the action's `Body`. Authorize it again in the handler.

Use keyed `flint.Grid` and `flint.GridColumn` literals for optional list
controls, formatting and pagination. For standalone forms replace positional
`form.Field` literals with constructors, for example `form.Text("title", "Title")`.
Keyed fields still work. Update the [client SDK](../docs/installation.md#match-a-custom-client-to-the-registered-resources)
before using native inputs or read-only controls in a custom build.

The [route tests](../routes_test.go) exercise the names and policies.
`make test-browser-minimal` verifies the website, panel and optional
module in the React and Vue clients under a custom prefix.

### Page and widget generators before v1

Through `f299e16`, `flint:make:page Guide` and `flint:make:widget Stats`
accepted an implicit panel-wide audience. Update scripts to supply an
[explicit policy](../docs/extensions.md#generate-a-page-or-dashboard-widget).
To keep the same audience, use

```sh
go run . flint:make:page Guide --auth=panel --client vue
go run . flint:make:widget Stats --auth=panel --client both
```

Use `--auth=host` for a host callback or `--auth=rbac` for an Access
permission. Previously generated Go modules, client files and the
default `flint:make:module` policy are unchanged. Existing deployments
require no data migration. Audit older loaders before adding private data.

Alongside `make check-api`, run `make test-generated-components`. It builds
the generated Go declarations and both clients in a temporary host. It
checks the navigation, direct requests, inherited API policies and loader
counts, then opens the React and Vue pages and widgets in Chromium.
