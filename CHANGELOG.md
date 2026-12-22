# Changelog

All notable changes to Flint are documented in this file.

## Unreleased

### Highlights (v1.0.0-rc.2)

- **Decoupled prebuilt UI assets (`flint-assets`).** Prebuilt React 19 and Vue 3.5 bundles now ship in the zero-dependency module `github.com/assurrussa/flint-assets/{react,vue}` instead of bloating the core `flint` repository and binary. Go-only apps mount `flintreact.FS()` or `flintvue.FS()`; custom frontend apps ship zero unused embedded assets.
- **Compiled npm SDK packages & standalone UI primitives.** `@assurrussa/flint-react` and `@assurrussa/flint-vue` now publish compiled ESM, `.d.ts` declarations and CSS with relaxed SemVer peer ranges (`vite: ^8.0.0`, `react: ^18.2.0 || ^19.0.0`, `vue: ^3.5.0`) and no `allowImportingTsExtensions` requirement. `@assurrussa/flint-{react,vue}-components` adds the Inertia-free `./ui` primitives subpath alongside `.`, `./datagrid` and `./form`.
- **Vite HMR & auto-discovery.** `APP_ENV=local` supports real Vite HMR (`npm run dev` + `Config.Vite`) without prebuilding `dist/flint-manifest.json`, while staying fail-closed in production. `flintBuild` auto-discovers `fieldsDir` (`app.field.<kebab>`) and `widgetsDir` (`app.widget.<kebab>`) alongside `pagesDir`.
- **Dynamic per-role and per-record field policies.** `ModelOptions[T]` adds fail-closed `AuthorizeFields` and `AuthorizeRecordFields` enforced consistently across list/grid queries, detail views, create/update forms, independent sections (signed snapshot hashes), batch edit, export/import, history diffs and MCP.
- **Leaner core `go.mod` & modular Go facade.** Extracted `authhub`, `notifyhub`, `oidc` and `locks` into independent Go modules under `integrations/`, added typed sub-facades on `*flint.Panel` (`Resources()`, `Access()`, `AdminAuth()`, `Runtime()`, `Operations()`) and `ext` helpers for integrations.
- **Bundle optimization & full React/Vue SDK parity.** Lazy-loaded Russian locale chunks (`-95 KB` to `-112 KB` per screen, `-44.8%` in `flint-core`), configurable languages on `GuestPage`, 233/233 exact React/Vue SDK export parity, and Tailwind CSS v4 `@layer` cascade compatibility.
- **Expanded Artisan CLI.** Added `flint:install`, `flint:upgrade`, `flint:make:grid`, `flint:make:form`, `flint:make:action`, `flint:make:relation-manager`, `flint:admin:list` and `flint:admin:mfa:reset`.
- **Bilingual documentation.** Separated English (`docs/`) and Russian (`docs/ru/`) documentation with a native VitePress language switcher and a 5-minute SQLite Quickstart.

### Breaking changes

- **Prebuilt client assets.** External consumers using the stock React or Vue UI must pass `ClientFS: flintreact.FS()` or `flintvue.FS()` from `github.com/assurrussa/flint-assets/{react,vue}` (or `os.DirFS(...)` for a custom build). Source checkouts of Flint continue to fall back to local `ui/dist/`.
- **Extracted integration modules.** `authhub`, `notifyhub`, `oidc` and `locks` moved from root packages to `github.com/assurrussa/flint/integrations/{authhub,notifyhub,oidc,locks}`.
- **Deduplicated Go API.** Removed redundant aliases (`RunRecordAction`, `RecordActions`, `Delegated`, single-provider `SSO` wrapper) in favor of the unified `ModelOptions`, `IndependentAuthConfig.Providers` and `Panel` sub-facades.
- **Keyed struct literals.** Use keyed fields for `flint.Config`, `flint.ModelOptions[T]`, `flint.Grid`, `flint.GridAction`, `flint.IndependentAuthConfig`, `resource.Mutation`, `resource.GridPresentation` and `resource.GridFilterLinks`.
- **Explicit generator auth.** `flint:make:page` and `flint:make:widget` require `--auth=host|rbac|panel`.
- **Custom client migration.** Replace local `file:flint-sdk.tgz` dependencies with npm packages `@assurrussa/flint-react` or `@assurrussa/flint-vue` via `go run . flint:upgrade --apply`.

### Fixed

- Fixed stale `focusFallback` closure in React `Modal` and `Drawer` and abort-race handling in `usePanelRequest`.
- Fixed dark-mode sidebar footer contrast and made the built-in component gallery explicitly opt-in (`flint.UIGallery()`).
- Fixed `examples/laravel-resource` lifecycle wiring (`panel.Run(...)`) and `RolePreview` middleware guard enforcement (`flint.AllowInPreview`).
- Hardened SSO token rotation recovery, section conflict rebasing and background operation cancellation.
