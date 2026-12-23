# Upgrading a host application

These steps target Flint `v1.0.0` with Laravel Go `v0.5.0`. Record your
running versions and take a database backup before modifying dependencies.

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
`flint.ModelOptions[T]` when kept separate) and `resource.Mutation`. Notice the
two MCP packages have distinct roles:

- `github.com/assurrussa/flint/mcp` (part of the core module) holds the public
  projection, proposal and developer-metadata types.
- `github.com/assurrussa/flint/integrations/mcp` (separate optional adapter at
  `v0.1.0`) provides the stdio and Remote OAuth 2.1 MCP server module
  (`flintmcp.New`, `flintmcp.Remote`, `flint:mcp`).

Call `*flint.Panel` operations through its seven sub-facades (`Records()`,
`Access()`, `Auth()`, `Operations()`, `Appearance()`, `History()` and `Inbox()`):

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
See [CLI commands](cli.md) and [CHANGELOG](../CHANGELOG.md#breaking-changes) for
the full command list and recent API cleanups.

## Update the Go modules

1. Update Flint and `flint-assets` together (keep versions aligned):
   ```sh
   go get github.com/assurrussa/flint@v1.0.0
   go get github.com/assurrussa/flint-assets@v1.0.0
   ```
2. Update any [optional adapters](integrations.md#install-matching-versions)
   used by your application to `v0.1.0` (including `authhub`, `notifyhub`,
   `oidc` and `locks` if extracted from older imports).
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

Flint now publishes compiled ESM + `.d.ts` SDK packages to npm
(`@assurrussa/flint-react` and `@assurrussa/flint-vue`) with relaxed SemVer
peer ranges (`vite: ^8.0.0`) and local Vite HMR (`npm run dev`). Use
`flint:upgrade` to detect legacy `file:flint-sdk.tgz` references and apply
safe updates automatically:

```sh
go run . flint:upgrade --apply
cd flint-ui/react
npm install @assurrussa/flint-react@latest
npm run typecheck:extensions
npm run build
```

For Vue, use `flint-ui/vue` and `@assurrussa/flint-vue@latest`. Keep your
`vite.config.ts` and custom pages/fields/widgets; you can enable
`fieldsDir: './fields'` and `widgetsDir: './widgets'` in `flintBuild` for
automatic discovery alongside `pagesDir`. Deploy the complete `dist`
directory alongside the upgraded Go binary.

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
