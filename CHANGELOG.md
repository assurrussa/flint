# Changelog

All notable changes to Flint are documented in this file.

## [v1.0.0]

### Highlights

- **Laravel Go v0.5.0 native foundation & standalone onboarding CLI.** Upgraded core, starter, minimal example and all 8 optional adapters to `go.laravel.com v0.5.0`. Added standalone `cmd/flint` CLI (`install --auth=host|independent`, `prepare-ui`), `flint:make:cell` generator, `cellsDir` & `.gitignore` scaffolds, startup runtime diagnostics (`runtimeStarted` + `flint:doctor`), `authmail.FromConfig` / `authmail.Transport` (explicit non-logging Laravel `mail.Transport` adapters), hardened AI context isolation, native `go.laravel.com/lang` JSON translation loading (`lang/*.json`) and native AI SDK adapters (`ai.LaravelAgent`, `ai.LaravelPrompt`).
- **Ergonomic Go API, unified `flint.Model` & extracted `flint/mcp`.** Consolidated model resource declaration into `flint.Resource[T]` passed to `flint.Model[T]`, added root Go aliases (`flint.ResourceOperation`, `flint.OpList`..`flint.OpForceDelete`, `flint.AllRows`, `flint.ErrForbidden`, `flint.ErrNotFound`, `flint.ErrInvalidQuery`, `flint.Presentation`, `flint.Choice`, `flint.Badge`, `flint.SummaryKind`, `flint.TrashedMode`), group helpers (`fields.EditableFields`, `fields.Merge`, `fields.ColSpan`, `fields.ColSpanFull`, `fields.Summarize`), `flint.ProfileFieldsFromForm`/`ProfileSectionFromForm`, RBAC/policy helpers (`AuthorizeRBAC`, `DenyOperationWhen`, `AllowOperationWhen`), concurrency helpers (`Revision`, `SnapshotConcurrency`, `LastWriteWins`), extracted `github.com/assurrussa/flint/mcp`, and decoupled Artisan CLI commands from requiring a built UI bundle on disk.
- **Two-mode Actions (`.Effect`), 3-mode `SoftDelete` + `ForceDelete`, `MorphToSelect`/`MorphMany` and Table Summaries.** Extended `FormAction` inputs/outputs (`Date`, `DateTime`, `Decimal`, `Float`, `Color`, `Tags`, `KeyValue`, `JSONRepeater`, dynamic `ChoiceLoader`, inline `ActionFile`), added side-effect actions (`flint.EffectAction`/`flint.FormEffectAction`/`.Effect` returning `Notice`, `RedirectURL`, `Download` or `OperationID`, blocked in `RolePreview` and dry-run isolated in MCP), added 3-mode `SoftDelete` (`without`/`with`/`only` + `ForceDelete`/`BulkForceDelete` + `SnapshotConcurrency` + embedded `SoftDeletes`), polymorphic `MorphToSelect` and `MorphMany` tabs, and SQL/standalone `Table Summaries` (`Sum`/`Avg`/`Min`/`Max`/`Count`).
- **React 19 & Vue 3.5 SDK parity (285/285 exports), layout primitives, Top-Layer overlays & micro-UX.** Added `Columns`, `Stack`, `DescriptionList`, `FieldRenderer`, rich standalone field exports (`MarkdownEditor`, `CodeEditor`, `ColorField`, `TagsField`, `KeyValueField`, `JSONRepeaterField`), native Top-Layer `Popover`/`DropdownMenu`/`RowActions` with CSS Anchor Positioning + JS flip fallback, drag-and-drop repeaters with keyboard announcements, `Toast Undo` actions, custom `Cmd+K` commands (`registerSearchCommands`), `<Skeleton />` suspense fallbacks, open SVG icon registries (`registerIcons`/`Config.Icons`), zero-dependency `<Chart>`, `<MetricCard>`, and lazy standalone `notify()`/`confirmAction()`.
- **Six rich field types, extended `When` conditions, `WhereIn` filters, Pivot fields & QuickCreate.** Added `fields.KeyValue`, `fields.Color`, lazy-loaded `fields.Markdown` and `fields.Code`, `fields.JSONRepeater`, `fields.Tags`; extended `When` with `NotEqual`, `In`, `NotIn`, `Empty`, `NotEmpty`; added `crud.In` / `fields.FilterMultiSelect()`, editable `PivotFields(...)` on `BelongsToMany`/`Related`, and `BelongsTo.WithQuickCreate(...)`.
- **Clean repository structure, bilingual EN/RU course (37 RU guides) & cost-optimized CI/CD.** Consolidated root facade files and moved 122 full-stack E2E tests into `e2etest/`, overhauled EN guides and expanded RU documentation to 37 self-contained practical chapters with hardened `site/check.mjs` guards, and eliminated duplicate UI/Go CI builds while adding an opt-in PostgreSQL/MySQL/Redis matrix on `workflow_dispatch`.

### Breaking changes (since v1.0.0-rc.2)

- **Laravel Go v0.5.0 minimum.** Requires `go.laravel.com v0.5.0` across core and all adapters.
- **Dedicated `flint/mcp` package.** Import `github.com/assurrussa/flint/mcp` for `mcp.Module`, `mcp.RemoteModule`, `mcp.DeveloperModule`, `mcp.Config`, `mcp.Resource` and `mcp.Section` instead of root `flint.MCP*` aliases.
- **Exact `*flint.Panel` sub-facades.** Use `panel.Records()`, `panel.Access()`, `panel.Auth()`, `panel.Operations()`, `panel.Appearance()`, `panel.History()` and `panel.Inbox()`.
- **Prebuilt client assets.** External consumers using the stock React or Vue UI must pass `ClientFS: flintreact.FS()` or `flintvue.FS()` from `github.com/assurrussa/flint-assets/{react,vue}` (or `os.DirFS(...)` for a custom build). Source checkouts of Flint continue to fall back to local `ui/dist/`.

## [v1.0.0-rc.2]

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
