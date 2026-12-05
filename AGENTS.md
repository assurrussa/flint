# Flint

## Mission and acceptance

Flint is a composable Laravel Go admin panel, not a replacement application framework. The primary consumer keeps its own site, authentication and Laravel lifecycle; an explicit staff policy admits verified principals to the panel.

- Keep one full Go/Dokploy starter for trying and deploying features. Keep the runnable minimal integration separate, close to one main file, with one optional custom module. Do not require the demo app, npm, an external provider or a second login to embed the stock panel.
- Optional modules explicitly own their routes, storage, navigation and services. A disabled feature must not give access or destroy stored settings. Native Laravel owns sessions, migrations, Mail, Notifications and queues wherever possible.
- All panel routes derive from one configured base (default /admin); host routes and external APIs register separately. A prefix change does not widen independent session cookies.
- Prefer additive integration; preserve the preset, the published SDK contracts and deployment defaults. Validate contracts on React and Vue. Use SQLite, PostgreSQL and MySQL for affected storage semantics; distinguish skipped integration tests from verified results.
- Acceptance: a consumer serves its own route and mounts Flint; guests and unauthorized users cannot enter; one custom module can be inserted and removed without rebuilding the frontend. Check real user flows and opt-in behavior, not just successful compilation.

- Role preview is opt-in and read-only. Use the actual Flint pages, backend authorization and ordinary Inertia layout, not a second role-rendering frontend. A role narrows the authenticated viewer’s access; do not impersonate another identity or run undeclared handlers. The optional module narrows the one request-bound RCU decision used by existing checks; it does not own a second policy or reload access storage. The optional module owns route selection and presentation; the normal registry, CRUD and other modules must never inspect preview state. Safe read declarations are opt-in metadata, not permission checks. Protect direct URLs and writes on the server. Ordinary UI pages render backend-provided actions; do not share a preview flag with them. The preview banner offers Exit only; select a different role after exiting. Verify real page data, both allowed and denied routes, rejected writes, and exit in React and Vue.

## Skills

- [upgrading-laravel-go](.agents/skills/upgrading-laravel-go/SKILL.md) covers updates to `go.laravel.com`. Follow the upgrade guide bundled with the target module version.
