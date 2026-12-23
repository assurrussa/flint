# Upgrading a host application

These steps target Flint `v1.0.0-rc.3` (pre-release candidate on Go 1.27.5 and
Laravel Go `v0.5.0`). Record your running versions and take a verified database
backup before modifying dependencies.

> **Manual migration boundary from `v1.0.0-rc.1` (Laravel Go `v0.4.0`):**
> Upgrading from the earlier published `v1.0.0-rc.1` tag (which targeted Laravel
> Go `v0.4.0` and predated `flint-assets`, extracted `integrations/*`, `flint/mcp`,
> and the `/controllers` subpath) is a manual migration. Back up your database,
> upgrade `go.laravel.com` to `v0.5.0`, update Go and npm callers below, and
> verify `flint:doctor --strict --json` before opening traffic.

## Record the running version

Run these checks in your application module and store the output alongside your
deployment record:

```sh
go list -m github.com/assurrussa/flint go.laravel.com
go run . flint:doctor --json
go run . flint:upgrade --json
```

Note your `BasePath`, login mode (`IndependentAuth` vs host login), table
prefix, enabled optional adapters and custom UI workspace directory.

## Update Go callers before changing versions

Always use keyed struct literals (`flint.Config{BasePath: ...}`) rather than
positional literals so newly added optional fields never break compilation.

### Panel, model, MCP and mutation literals

Use keyed fields on `flint.Config`, unified `flint.Resource[T]` (or
`flint.ModelOptions[T]` when kept separate), `flint.Grid`, `flint.GridAction`,
`flint.IndependentAuthConfig`, and `resource.Mutation`. Notice the two MCP
packages have distinct roles:

- `github.com/assurrussa/flint/mcp` (part of the core module) holds the public
  projection, proposal and developer-metadata types (`mcp.Developer*`).
- `github.com/assurrussa/flint/integrations/mcp` (separate optional adapter at
  `v0.1.0-rc.3`) provides the stdio and Remote OAuth 2.1 MCP server module
  (`flintmcp.New`, `flintmcp.Remote`, `flint:mcp`).

Call `*flint.Panel` operations through its seven sub-facades (`Records()`,
`Access()`, `Auth()`, `Operations()`, `Appearance()`, `History()` and `Inbox()`),
and pass `ClientFS: flintreact.FS()` or `flintvue.FS()` from
`github.com/assurrussa/flint-assets/{react,vue}` (or `os.DirFS(...)` for a
custom build):

```go
panel := flint.Config{BasePath: "/office", Client: flint.React, ClientFS: flintreact.FS()}
options := flint.ModelOptions[Invoice]{Scope: scope, Authorize: authorize}
input := resource.Mutation{Snapshot: snapshot, Values: values}
```

### Resource lists

Use keyed fields for `resource.GridFilterLinks` and `resource.GridPresentation`:

```go
resource.GridFilterLinks{
    Key:    key,
    Values: values,
}
```

```go
resource.GridPresentation{
    SummaryFields: summary,
    Layout:        layout,
    Views:         views,
    EmptyState:    empty,
}
```

### Independent sign-in

Pass SSO providers through keyed `Providers` entries on `flint.IndependentAuthConfig`:

```go
flint.IndependentAuthConfig{
    Security:  security,
    Providers: []flint.SSOProvider{{Key: "default", Label: "Single sign-on", Adapter: adapter}},
}
```

If you have existing single-provider SSO links from an earlier snapshot, follow
[Upgrade existing SSO links](admin-auth.md#upgrade-existing-sso-links) before
opening traffic.

### Generators

Generators for pages and widgets (`flint:make:page`, `flint:make:widget`)
require an explicit `--auth` flag (`host`, `rbac` or `panel`). New installations
can also run `go run github.com/assurrussa/flint/cmd/flint install` before
wiring Flint into `main.go`, and scaffold cell renderers with `flint:make:cell`.
`flint:make:action` now generates `flint.Resource[T].Actions` declarations.
See [CLI commands](cli.md) and [CHANGELOG](../CHANGELOG.md#breaking-changes) for
the full command list and breaking-change migration notes.

## Update the Go modules

1. Upgrade `go.laravel.com` to `v0.5.0`, then update Flint and `flint-assets`
   together (keep versions aligned on `v1.0.0-rc.3`):
   ```sh
   go get go.laravel.com@v0.5.0
   go get github.com/assurrussa/flint@v1.0.0-rc.3
   go get github.com/assurrussa/flint-assets@v1.0.0-rc.3
   ```
   Until `v1.0.0-rc.3` is tagged and published, resolve it from a local checkout
   or staged module proxy rather than `@v1.0.0`.
2. Update any [optional adapters](integrations.md#install-matching-versions)
   used by your application to `v0.1.0-rc.3` (including `authhub`, `notifyhub`,
   `oidc` and `locks` if migrating from older root imports).
3. Run `go mod tidy` and `go mod verify`, confirming no local `replace` rules
   remain.
4. Compile and run your application test suite.

## Keep existing handlers

Route helpers (`flint.GetGrid`, `flint.GetForm`, `flint.Prefix`, `flint.Shell`)
coexist with existing `flint.Route` declarations and `flint.CRUD(...)`. Note:

- Repeated `.Can(...)` calls are cumulative (every listed permission is required).
- `RenderGrid` projects only declared `Columns` from `GridRow.Values`.
- Put row action write metadata (such as revisions) in `GridAction.Body` and
  validate it in your handler.

## Refresh an existing custom client

Skip this section if you use prebuilt `flint-assets/{react,vue}`. For
standalone components, see [React and Vue components](components.md#update-a-standalone-package).

Flint publishes compiled ESM + `.d.ts` SDK packages to npm
(`@assurrussa/flint-react` and `@assurrussa/flint-vue`, pre-release tag
`1.0.0-rc.3` on the `next` dist-tag; `--tag latest` is reserved for stable
`v1.0.0`) with relaxed SemVer peer ranges (`vite: ^8.0.0`) and local Vite HMR
(`npm run dev`). Use `flint:upgrade` to detect legacy `file:flint-sdk.tgz`
references and apply safe updates automatically, and move headless controller
and write-engine imports to `/controllers`:

```tsx
// Moved from '@assurrussa/flint-react' root to '/controllers'
import { createWriteState, type WriteEngine } from '@assurrussa/flint-react/controllers'
```

If you used `computeChartGeometry`, `defaultChartValueFormat`, or
`ChartGeometry` directly from `@assurrussa/flint-{react,vue}`, import them
from `@assurrussa/flint-react-components/ui` (or `vue-components/ui`) instead.

```sh
go run . flint:upgrade --apply
cd flint-ui/react
npm install @assurrussa/flint-react@1.0.0-rc.3
npm run typecheck:extensions
npm run build
```

For Vue, use `flint-ui/vue` and `@assurrussa/flint-vue@1.0.0-rc.3`. Keep your
`vite.config.ts` and custom pages/fields/widgets; you can enable
`fieldsDir: './fields'`, `cellsDir: './cells'`, and `widgetsDir: './widgets'` in
`flintBuild` for automatic discovery alongside `pagesDir`. Deploy the complete
`dist` directory alongside the upgraded Go binary.

## Automated upgrade matrix policy (`upgradeFrom`)

Flint's release policy restricts `upgradeFrom` in `testdata/release/versions.json`
to stable tags of the same major release. Before `v1.0.0` is published,
`upgradeFrom` remains empty (`[]`). Automated upgrade matrix checks for
subsequent revisions start from a **published** `v1.0.0-rc.3` by passing
`FLINT_TEST_UPGRADE_FROM` explicitly:

```sh
make test-upgrade-matrix FLINT_TEST_UPGRADE_FROM=v1.0.0-rc.3
```

Explicit `FLINT_TEST_UPGRADE_FROM` runs validate candidate-to-candidate upgrades
and are distinct from the stable `upgradeFrom` guarantees that begin with
`v1.0.0`. Likewise, resetting local baseline tooling between repository commits
verifies the release tooling on the new baseline only — it is not proof of
upgrading from a published `v1.0.0-rc.3` tag.

## Verify before switching traffic

Apply database migrations and run strict diagnostics against your real
configuration:

```sh
go run . migrate
go run . flint:doctor --strict --json
```

Verify:

- `info.sdkVersion`, `info.sdkFingerprint`, `info.contract` and
  `info.capabilities` in `flint:doctor --json` match your deployed client.
- Guest redirect, authorized staff access, non-staff 403 denial, one allowed
  write, one rejected write and a stale revision check.
- Configured mailers (`MAIL_FROM_ADDRESS` and provider credentials), queue
  workers and any enabled optional adapters.

## Recover from a failed upgrade

Stop new writes if a schema or asset mismatch appears. Roll back the server
binary, worker process and complete client `dist` directory together. A binary
rollback does not undo applied database migrations; restore from your verified
database backup if a migration needs to be reverted, then rerun
`flint:doctor --strict --json`.
