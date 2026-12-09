# Repository Guidelines

## Project Structure

The root `flint` package assembles the panel. Built-in modules live in `internal/modules/` and share the web contract in `internal/panelweb/`. React and Vue sources live in `ui/src/react/` and `ui/src/vue/`, with shared client code in `ui/src/shared/`. Go embeds templates from `views/`, client bundles from `ui/dist/`, and SDK archives from `ui/sdk/`. `examples/minimal/` demonstrates embedding. `examples/starter/` provides the Laravel Go starter bootstrap, shared by the full Dokploy example.

## Build and Run

Run Make targets from the repository root.

- `make minimal-react` or `make minimal-vue` starts the embedded panel preview.
- Run `make starter-assets`, then `make starter-init` once for a fresh SQLite setup. Start the full example with `make starter-react` or `make starter-vue`.
- `make ui-build` regenerates the embedded bundles, SDK archives and scaffold lockfiles after client changes.

## Style and Testing

Use Go naming conventions and `make fmt` for the configured gofumpt and gci formatters. Use two-space indentation and PascalCase component filenames in the React and Vue clients.

Put Go `TestXxx` functions in neighboring `*_test.go` files, Node tests in `ui/tools/*.test.ts`, and Playwright specs in `examples/starter/web/tests/*.spec.js`. Use `make test` or `make test-ui` while iterating. Run `make check` for lint, tests, generated files, browser scenarios and the clean consumer. See [Build and check Flint](README.md#build-and-check-flint) for setup and database fixtures.

## Commits and Pull Requests

Use a short, imperative commit subject. In the PR, summarize the change, list checks run, link relevant issues and attach screenshots for visible UI changes.

## Mission and acceptance

Flint is a composable Laravel Go admin panel, not a replacement application framework. The primary consumer keeps its own site, authentication and Laravel lifecycle; an explicit staff policy admits verified principals to the panel.

- Keep one full Dokploy starter with one Go executable and demo features enabled by default so they can be tried immediately; give features explicit opt-outs. Keep the runnable embedding example in `examples/minimal/`, close to one main file, with one optional custom module. Embedding Flint must not require the demo app, GoUploads, npm, an external provider, or a second login.
- Optional modules explicitly own their routes, storage, navigation and services. A disabled feature must not give access or destroy stored settings. Native Laravel owns sessions, migrations, Mail, Notifications and queues wherever possible.
- Workflow monitoring uses the native Laravel journal. A bounded summary shows current counts for configured scenarios, never loads run payloads for aggregation, and is unavailable when the visible subset is decided by an opaque per-run policy. It does not own retention or execution.
- Keep each optional workflow in its own Go package under `workflows/<scenario>/`.
- Use native Laravel Go Workflows for opt-in, durable application processes. Administrator invitation workflows orchestrate notification handoff, waiting, and expiry; the host's invitation state and authorization remain authoritative. A resume signal cannot create a credential or grant a role. Check resuming after restart, expiry, and a wake without a committed decision.
- All panel routes derive from one configured base (default /admin); host routes and external APIs register separately. A prefix change does not widen independent session cookies.
- A custom admin page declares its route, title and optional parent together. The server derives authorized breadcrumbs, active section and return link; verify static and hidden detail pages under a custom panel prefix, retaining existing policies and the shared Inertia shell.
- A typed Laravel Go model, a short explicit field declaration, and a host policy should be enough for a normal resource index, details, and CRUD forms. Keep validation, scopes, relationships, and write lifecycle on the Laravel Go/server side. Compare both the simple model-backed CRUD and a standalone grid with no CRUD registration in React and Vue; distinguish verified features from gaps in the [DataGrid acceptance map](docs/datagrid.md#resource-acceptance).
- Declare relationships once in Laravel Go model fields. A resource list selects the text to show from a native relationship; do not duplicate keys, scopes, relationship types or eager-loading declarations for a standard related column.
- Share file defaults through named panel profiles, set a default file directory on the resource, and let a field override it on the server. Laravel owns disks; resumable uploads use an authorized existing record. Draft lifecycle belongs to the host app, not the panel.
- A host enables uploads on a resource by declaring the field, not by adding the resource or field to a transport allowlist. The full starter has one resumable upload module and no per-resource transport switches. Reuse registered Resource definitions, field profiles and row update policy at admission and completion. Verify a third resource with a different field key and limit without changing transport registration; reject oversized uploads before staging and reject receipts from a different actor, record or field.
- The starter's post attachments are separate Resource records related to a saved demo post. Use native Laravel model relations and private disk storage. Verify filtering, download/preview authorization and retained bytes after removing a link. Uploading or detaching a file must not rewrite the post body. Do not invent a generic media library.
- Use one shared RichText editor for React and Vue. Keep the compact toolbar as the default and opt into article tools in the starter. Persist tables and literal code as validated document nodes, never HTML or executable scripts. Let authors set the number of rows and columns; enforce the existing document budget instead of a narrow preset-only limit. Verify resizing a table, saving and reopening an article, and mobile overflow across supported databases.
- Let the editor upload a photo or video for a saved post without a page transition. Image preparation may keep the original bytes or crop an explicit selection. Declare an existing attachment resource once; reuse its create policy, file rules and Laravel disk. Do not build editor URLs or duplicate MIME allowlists in the starter. Store only stable, post-authorized attachment IDs in the body; a replacement must not rewrite old placements. Separate attachment creation, saving the body and deleting the underlying file. Verify access, save/reopen, original bytes and video Range support.
- In the full independent starter, owners can add and edit sellers, and create, edit, trash and restore demo products and posts without configuring uploads. Enable sample product photos and posts by default with opt-outs and keep seed execution explicit. Label uploaded-but-unattached files separately from saved attachments. Discarding an unsaved selection must not remove a saved file. Saved optional upload removal unlinks the object only on a versioned save; the host owns retention. Exercise the same forms on React and Vue. Resumable video is a module of the full starter, not a second executable or a Flint core dependency. Only the HTTP process starts its single GoUploads finalizer. Keep the spool persistent and separate from Laravel queue execution; verify resume through process replacement and that the opt-out leaves files intact.
- Keep the model-backed resource example separate from the standalone DataGrid demo. The model and migrations belong to the Laravel app; the Flint resource declares fields, sorting, filters and policy without adding UI methods on the model. Use the embedded client, not a second frontend build.
- DataGrid is a standalone, extractable module: its Go core and React/Vue renderers do not import the panel, CRUD, or application authorization. Laravel Go models are supported through an optional adapter; standalone lists do not register CRUD. Row actions are calculated on the server per row and mutation handlers authorize independently.
- The administrator directory uses the common Resource list and keeps account and RBAC operations in their authoritative services. Account removal must be reversible, revoke existing access on the server, refuse every current owner until ownership has been explicitly removed, and never remove the account physically. Restoring a regular account preserves its ordinary roles but requires a fresh login. Verify password, linked SSO, browser and realtime access as well as recovery.
- Prefer additive integration; preserve the preset, the published SDK contracts and deployment defaults. Validate contracts on React and Vue. Use SQLite, PostgreSQL and MySQL for affected storage semantics; distinguish skipped integration tests from verified results.
- Authenticated panel screens render through Inertia and the shared application root, not separate HTML versions for outdated bundles. An enabled module checks that the selected client declares its required pages at startup; rebuild custom clients with the current SDK. Authenticated account and security pages use the same Inertia components and receive typed form descriptions, never rendered HTML or CSRF tokens in props.
- Starter CLI acceptance: on a fresh starter using its defaults, migrate, run the actual interactive account command, and verify sign-in. Test command discovery separately and preserve explicit host-login mode.
- Acceptance: a consumer serves its own route and mounts Flint; guests and unauthorized users cannot enter; one custom module can be inserted and removed without rebuilding the frontend. Check real user flows and opt-in behavior, not just successful compilation.

- Role preview is opt-in and read-only. Use the actual Flint pages, backend authorization and ordinary Inertia layout, not a second role-rendering frontend. A role narrows the authenticated viewer’s access; do not impersonate another identity or run undeclared handlers. The optional module narrows the one request-bound RCU decision used by existing checks; it does not own a second policy or reload access storage. The optional module owns route selection and presentation; the normal registry, CRUD and other modules must never inspect preview state. Safe read declarations are opt-in metadata, not permission checks. Protect direct URLs and writes on the server. Ordinary UI pages render backend-provided actions; do not share a preview flag with them. The preview banner offers Exit only; select a different role after exiting. Verify real page data, both allowed and denied routes, rejected writes, and exit in React and Vue.

## Skills

- [upgrading-laravel-go](.agents/skills/upgrading-laravel-go/SKILL.md) covers updates to `go.laravel.com`. Follow the upgrade guide bundled with the target module version.

Administrator invitation acceptance: only an independent panel owner can issue an invitation. The URL proof never travels in an HTTP URL or in workflow data; acceptance atomically creates one ordinary member, never an owner or an authenticated session. Verify duplicate, expired and forged invitations, post-commit worker recovery, and that the normal login and MFA policy still apply.

Independent Flint guest sign-in, setup, MFA, recovery and invitation forms use the shared Inertia application document with a guest-only layout. `views/app.html` is the only Flint HTML view; it contains only document chrome and the Inertia mount, never individual page markup. Guest forms are rendered by the React/Vue guest page and require JavaScript. Keep them native submissions under their existing security routes. Returning a rendered form, recovery code, QR secret, CSRF token or invitation proof in the Inertia payload or serialized history is prohibited; deliver sensitive form material only as private document initialization data, separate from the Inertia page object. Do not replace host-owned login or session handling.

A custom guest layout wraps the built-in page through the client slot registry. It receives rendered children only, not form data; no alternate guest flow, Go configuration, or public credential-bearing props. Exercise the stock and custom shells on React and Vue.
