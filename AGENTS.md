# Repository Guidelines

## Project Structure

- Root `flint` package: public Go facade, panel composition (`flint.New(cfg, modules...)`), unified `flint.Model[T](flint.Resource[T]{...})` and sub-facades (`Records()`, `Access()`, `Auth()`, `Operations()`, `Appearance()`, `History()`, `Inbox()`).
- `mcp/`: public MCP projection, proposal and developer-metadata package (`github.com/assurrussa/flint/mcp`).
- `ext/`: stable extension hooks for optional external/integration modules.
- `datagrid/`, `dashboard/`, `form/`, `resource/`: standalone, extractable Go packages.
- `internal/modules/` & `internal/panelweb/`: built-in panel modules and shared web contract.
- `integrations/`: independently versioned optional adapters (`analytics`, `authhub`, `gouploads`, `locks`, `mcp`, `mediaresizer`, `notifyhub`, `oidc`).
- `ui/src/{react,vue,shared}/`: React 19 and Vue 3.5 clients with shared logic. Go embeds only `views/app.html`, native CSRF/history scripts and `ui/scaffold/` templates. Prebuilt client bundles are published separately in `github.com/assurrussa/flint-assets/{react,vue}` (generated via `scripts/build_flint_assets.py`); local source checkouts fall back to untracked `ui/dist/<client>/`. Compiled npm SDKs live in `ui/packages/` (untracked).
- `docs/` (English), `docs/ru/` (Russian), `reference/` (generated Go/SDK API docs), `site/` (VitePress bilingual site), `maintainers/` (internal maintainer docs).
- `examples/minimal/`: minimal single-file embedding demo. `examples/starter/`: full Laravel Go starter (shared binary & Docker image for web and queue workers).

## Build and Run

Run Make targets from the repository root:

- `make ui-build` builds local `ui/dist/` and `ui/sdk/` / `ui/packages/` after client changes.
- `make minimal-react` or `make minimal-vue` starts the embedded panel preview.
- `make starter-assets` then `make starter-init` initializes a fresh SQLite starter; run with `make starter-react` or `make starter-vue`.
- `make docs-check`, `make docs-build`, `make docs-test-site` check, build and test the bilingual VitePress site.

## Style and Testing

- Follow Go conventions and run `make fmt` (configured `gofumpt` + `gci` via `golangci-lint`). Never format `testdata/first-login/`.
- Use two-space indentation and PascalCase component filenames in React and Vue.
- Put Go tests in neighboring `*_test.go` files, UI unit tests in `ui/tools/*.test.ts`, and browser specs in `examples/starter/web/tests/*.spec.js`.
- Use `make check-fast` while editing, `make check` before finishing a task and `make verify-release` for a release. The release command includes the ordinary checks. No diff analysis or manual suite selection is required. A focused test is useful to reproduce a defect.
- New unit tests run in the fast suite by default. Put process, persistent database and browser scenarios in integration-only fixtures. See [CONTRIBUTING.md](CONTRIBUTING.md#build-and-check-flint).
- Verification never publishes. Publishing requires a separate, explicit maintainer request and a verified local report.
- The [local publisher](maintainers/local-release.md) uses strict, non-interactive GitHub SSH for Flint and flint-assets. Only npm uploads use the Keychain item `flint.npmjs.org` / `assurrussa`. Keep credentials out of builds, reports and CI. Public Go module checks use HTTPS.

## Commits and Pull Requests

- Use a short, imperative commit subject.
- Summarize behavior changes, checks actually run, linked issues and screenshots for visible UI changes. Use English UI captures (keep Russian localization captures separate, max 2 images).
- Never mention competing admin panels in public docs, code, comments or site fixtures (`site/public-docs.mjs` enforces this).

## Architectural Invariants

1. **Composable Laravel Go panel, not a replacement framework.**
   - Host applications keep their own routes, login, sessions, migrations, Mail, Notifications, queues and lifecycle. An explicit staff policy admits verified principals.
   - All panel routes derive from one `BasePath` (default `/admin`); host routes and external APIs stay separate; prefix changes never widen independent session cookies.
   - Optional modules explicitly own their routes, storage, navigation and services. Disabling a module removes access without destroying stored settings.
2. **Examples & boundaries.**
   - Keep one full starter in `examples/starter/` (one Go binary and Docker image for web + queue worker; demo features enabled by default with explicit opt-outs; resumable video is a starter module, not a Flint core dependency).
   - Keep `examples/minimal/` close to one file with one optional custom module; embedding Flint must not require the starter, GoUploads, npm, external providers or a second login.
   - `datagrid` and its React/Vue renderers remain standalone and extractable (no imports from panel, CRUD or application authorization).
3. **Resources, relationships, files & dynamic field policies.**
   - A typed Laravel Go model, explicit field declarations and a host policy suffice for index, detail and CRUD forms; keep validation, scopes, relationships and write lifecycle on the server.
   - `AuthorizeFields` and `AuthorizeRecordFields` are strictly narrowing and fail-closed, enforced uniformly across List/DataGrid, Detail, Create/Update, Independent Sections (signed snapshot), BatchEdit, Export/Import, History diffs and MCP.
   - Explicit resource `Connection` keeps ordinary CRUD, validation and hooks in one native Laravel transaction; session/RBAC storage stays on the app connection (never claim cross-database atomicity).
   - Declare relationships once on Laravel Go model fields; share upload defaults through named panel profiles; reuse registered Resource definitions and row policies for resumable uploads without per-resource transport allowlists.
   - Shared RichText editor for React and Vue persists validated document nodes (never executable HTML/scripts) and references post-authorized attachment IDs separately from body edits and file deletion.
4. **Authentication, RBAC, workflows & guest Inertia boundary.**
   - `views/app.html` is the only Flint HTML template (document chrome + Inertia mount only). Authenticated and independent guest screens render through React/Vue Inertia pages; never emit raw HTML, recovery codes, QR secrets, CSRF tokens or invitation proofs in Inertia page props or history (private document init data only).
   - Custom guest layouts wrap the built-in guest page via the slot registry and receive rendered children only.
   - Enabled modules validate required client pages/capabilities at startup (`flint-manifest.json`), with `APP_ENV=local` Vite HMR bypass when a `hot` file is active.
   - Administrator deletion is reversible (soft delete + session/access revocation; refuses removing current owners until ownership is explicitly removed; restore requires fresh login).
   - Administrator invitation acceptance uses native Laravel Workflows for orchestration while host state remains authoritative (URL proof never travels in HTTP URLs or workflow data; acceptance atomically creates an ordinary member, never an owner or session).
   - Role preview is opt-in and read-only, narrowing the single request-bound RCU decision without impersonation or preview flags leaking into ordinary CRUD/UI code; safe GET middleware requires `flint.AllowInPreview`.
   - Workflow monitoring reads the native Laravel journal with bounded summaries (never loads run payloads for aggregation).

## Skills

- [upgrading-laravel-go](.agents/skills/upgrading-laravel-go/SKILL.md) covers updates to `go.laravel.com`. Follow the upgrade guide bundled with the target module version.
