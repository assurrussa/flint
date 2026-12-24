# Flint documentation

Flint adds an admin panel to a Laravel Go application. Mount it under
`/admin` or your own prefix. Keep your login, models and request handlers.
The embedded React and Vue clients can render the same pages from Go.

| What are you building? | Start here |
| --- | --- |
| A new app in 5 minutes (SQLite, no external DB) | [5-minute Quickstart](installation.md#new-project-without-a-site-login) |
| A back office for an existing Laravel Go site | [Mount a panel with your staff policy](host-application.md) |
| Minimal single-process preview from this repo | [examples/minimal](../examples/minimal/README.md) (`make minimal-react` / `make minimal-vue`) |
| Full showcase app and E2E test stand | [examples/starter](../examples/starter/README.md#run-the-example) |

For getting started, run [examples/minimal](../examples/minimal/README.md) and
follow the [posts tutorial](posts-tutorial.md) to create a draft, recover it
from the trash and publish it with a separate command. Then try a
[read-only report](grids.md#render-the-first-row), add a
[custom page](custom-pages.md), or explore
[examples/starter](../examples/starter/README.md) as the full showcase and
browser E2E stand.

## Getting started

- [Installation](installation.md) — Download and install the Flint admin panel, verify versions, choose React or Vue and set up your first login.
- [Existing Laravel application](host-application.md) — Add an admin panel with reports for staff and keep the site's login page.
- [Your first panel](first-panel.md) — Add a page to the sidebar with the embedded Inertia client.
- [Build a posts panel](posts-tutorial.md) — Use your site login or a separate panel account to manage the same model.
- [Configuration](configuration.md) — Choose the panel URL with BasePath, scope the session and switch clients.
- [Context7 and AI assistants](context7.md) — Look up public examples and check answers against the installed version.
- [Minimal runnable panel](../examples/minimal/README.md) — Serve a host site and panel shell from one process without a database.
- [Full starter](../examples/starter/README.md) — Explore the full showcase app and E2E test stand (auth, RBAC, catalog, queues, uploads, realtime).

## Fundamentals & security

- [Architecture](architecture.md) — Decide which parts of the panel belong to each module and the host.
- [Modules, lifecycle and slots](modules-and-slots.md) — Register services, extensions, header shortcuts, reusable catalogs and UI slots.
- [Routing](routing.md) — Group panel routes under a prefix and check permissions on direct visits.
- [Menus and breadcrumbs](navigation.md) — Organize sidebar links, recent records, shortcuts and hidden detail breadcrumbs.
- [Authorization and requests](authorization.md) — Check staff admission, typed Laravel Go request validation and record policies.
- [Roles and permissions](access.md) — Configure `access.Module`, assign roles and permissions, and preview roles read-only.
- [Order fields by role and organization](organization-fields.md) — Keep costs and margins private in forms, history and downloads.
- [Go API guide](go-api.md) — Find the modular Go subpackage and entry point for each task.

## Resources, forms & data

- [CRUD resources](resources.md) — Connect a typed model, 4-layer Eloquent CRUD lifecycle, policies and versioned modules.
- [Fields, translations and scopes](fields-and-files.md) — Inputs, `CreateOnly`/`UpdateOnly`, translations, model scopes and filtered links.
- [DataGrid and personal workspace](datagrid-advanced.md) — Columns, sorting, filters, row selection, language, theme and table layout.
- [Form layouts and sections](resource-forms.md) — Sections, tabs, independent editors, wizards and `ModeFullPage` show views.
- [Reactive forms and live validation](reactive-and-precognition.md) — Update dynamic fields on unsaved drafts and validate with Precognition.
- [Relationships, managers and tree pickers](relations.md) — `BelongsTo`, `BelongsToMany`, relation managers, tree pickers and model aggregates.
- [Files, galleries and rich text](files-and-richtext.md) — Uploads, media galleries, rich text documents and safe `link` marks.
- [Actions, batch edit, import, export and history](actions-and-data.md) — Record/bulk actions, command editor, batch editing, CSV/XLSX and audit history.
- [Model-backed catalog](../examples/laravel-resource/README.md) — Run the catalog with a native Laravel model and migrations.

## Interface, SDK & customization

- [Standalone DataGrid](grids.md) — Build a table without CRUD using row icons and Date, Checkbox and MultiSelect filters.
- [Standalone forms](forms.md) — Submit forms without CRUD using custom Laravel handlers to create, edit, trash and restore records.
- [Custom React and Vue pages](custom-pages.md) — Register custom Inertia pages with React or Vue and load data from Go.
- [UI components, dashboard and accessibility](ui-components.md) — Gallery, React/Vue widgets, model metrics/trends, global search and keyboard navigation.
- [Client SDK](sdk.md) — Build a custom React or Vue client with `@assurrussa/flint-react` or `@assurrussa/flint-vue`.
- [Go packages](../reference/packages.md) — Browse declarations, methods and fields with links to source.
- [React exports](../reference/sdk/react.md) — Look up components, helpers and types in the React SDK.
- [Vue exports](../reference/sdk/vue.md) — Look up components, helpers and types in the Vue SDK.
- [A grid outside the panel](../examples/datagrid-crud/README.md) — Run a standalone table in a separate frontend.

## Authentication, operations & integrations

- [Independent login, MFA and SSO](admin-auth.md) — Configure `adminauth.Module`, administrator sessions, MFA and single sign-on.
- [Invitations, staff profiles and OTP](admin-invitations-and-profiles.md) — Invitation workflows, delegated `profile.StaffModule` profiles and email OTP.
- [Background operations and notifications](background-operations.md) — Track queued `operations.Module` jobs, `inbox.Module` messages and Laravel services.
- [Choosing an integration](integrations.md) — Choose which optional adapters and supporting services an application needs.
- [MCP and developer metadata](mcp.md) — Local record tools, remote OAuth MCP and IDE metadata via `flint:mcp-dev`.
- [AI drafts in the panel](ai.md) — Limit provider access to selected fields and review suggested changes before saving.
- [Observability, queues and workflows](monitoring-and-observability.md) — SQL Inspector, telemetry, `monitor.Queues` and `monitor.Workflows`.
- [Realtime updates](realtime.md) — Protect Pusher private and presence channels with bounded RCU revocation.
- [File uploads](../integrations/gouploads/README.md) — Resume interrupted uploads to an authorized record.
- [Photo and video in the starter](../examples/starter/VIDEO.md) — Attach a photo or video file to a saved post and configure processing and playback.
- [Media Resizer](../integrations/mediaresizer/README.md) — Request image and video variants from Media Resizer.
- [Notification delivery](../integrations/notifyhub/README.md) — Connect Laravel notifications to NotifyHub.
- [AuthHub SSO](../integrations/authhub/README.md) — Connect independent panel accounts to an AuthHub identity server.
- [OpenID Connect SSO](../integrations/oidc/README.md) — Sign in independent administrators with a confidential OIDC provider.
- [Distributed locks](../integrations/locks/README.md) — Coordinate background jobs and invitation recovery leases over Laravel Redis.
- [Realtime gateway guide](../realtime/README.md) — Authorize private and presence channels over `gowebsocket`.
- [MCP transport](../integrations/mcp/README.md) — Add the optional MCP adapter to a host.
- [Analytics](../integrations/analytics/README.md) — Read site reports after a Google outage or application restart.
- [A Laravel cache driver](../examples/laravel-driver/README.md) — Read cached reports through the application's own driver.

## Recipes, CLI & upgrading

- [Recipes and reusable panels](recipes.md) — Choose between host handlers and resources, or distribute a reusable panel.
- [Artisan CLI commands](cli.md) — Use Artisan to create accounts, inspect the client manifest and diagnose a deployment.
- [Upgrading Flint](upgrading.md) — Migrate to the modular Go subpackages and update `flint-assets` and custom clients.

Contributors can find the release procedure, historical notes and test
plans in the [contributor guide](../CONTRIBUTING.md#maintainer-notes).
