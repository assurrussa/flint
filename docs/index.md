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

- [Installation](installation.md) — Download and install the panel, choose React or Vue and set up your first login.
- [Build a posts panel](posts-tutorial.md) — Use your site login or a separate panel account to manage the same model.
- [Your first panel](first-panel.md) — Add a page to the sidebar with the embedded Inertia client.
- [Existing Laravel application](host-application.md) — Add an admin panel with reports for staff and keep the site's login page.
- [Configuration](configuration.md) — Choose the panel URL with BasePath, scope the session and switch clients.
- [Context7 and AI assistants](context7.md) — Look up public examples and check answers against the installed version.
- [Minimal runnable panel](../examples/minimal/README.md) — Start here in this repo: serve a host site and panel shell from one process without a database.
- [Full starter](../examples/starter/README.md) — Explore the full showcase app and E2E test stand (auth, RBAC, catalog, queues, uploads, realtime).

## Fundamentals

- [Architecture](architecture.md) — Decide which parts of the panel belong to each module and the host.
- [Routing](routing.md) — Group panel routes under a prefix and check permissions on direct visits.
- [Menus and breadcrumbs](navigation.md) — Organize sidebar links and give a hidden detail page a parent.
- [Requests and validation](requests.md) — Validate a typed request in the host handler and pass a DTO to a use case.
- [Authorization](authorization.md) — Check staff admission, direct URLs and access to individual records.
- [Modules](modules.md) — Register services, middleware and optional features with the host.
- [Laravel services](laravel-services.md) — Coordinate locks, database transactions and queued jobs.
- [Roles and permissions](access.md) — Assign roles and permissions, then preview a role with read-only access.
- [Order fields by role and organization](organization-fields.md) — Keep costs and margins private in forms, history and downloads.

## Interface

- [Standalone DataGrid](grids.md) — List posts without registering CRUD and show row actions as icons.
- [Standalone forms](forms.md) — Submit a form without a CRUD resource and display field errors from your handler.
- [Posts with your own handlers](standalone-forms.md) — List, create, edit, trash and restore posts in the panel with separate handlers.
- [DataGrid](datagrid.md) — Choose columns, sorting, filters and row selection for a list. Try the starter's order table.
- [Dashboard widgets and global search](dashboard.md) — Build a widget from application data, search authorized records and show flash messages.
- [Record navigation and widgets](navigation-dashboard.md) — Open recent records, use keyboard shortcuts and customize the dashboard.
- [Header shortcuts](header-links.md) — Link to a saved selection from the top bar.
- [Keyboard navigation and accessibility](accessibility.md) — Try a task with the keyboard and check both embedded clients.
- [Personal workspace](workspace.md) — Choose a language, personal theme, project appearance and table layout.
- [Notification center](notification-center.md) — Deliver persistent messages to each employee's inbox.
- [Notification preferences](notification-preferences.md) — Let an administrator choose which events also arrive by email.
- [Component gallery](component-gallery.md) — Try each public component and copy its React or Vue source.
- [React and Vue components](components.md) — Embed the Form and DataGrid in a client page.
- [Custom React and Vue pages](custom-pages.md) — Register a custom Inertia page with a React or Vue client and load its data from Go.

## Core CRUD & Fields

- [Your first resource](resources.md) — Connect a typed model, fields and a policy to CRUD screens.
- [Resource fields and presentation](resource-fields.md) — Choose inputs, format list values, use custom cells and open records in a drawer or modal.
- [Translated resource fields](translations.md) — Store multiple product names and choose how to handle missing translations.
- [Images and file uploads](resource-files.md) — Display a URL or store uploads on a Laravel disk.
- [Rich text and HTML](rich-text.md) — Choose an editor and control the storage format.
- [Model-backed catalog](../examples/laravel-resource/README.md) — Run the catalog with a native Laravel model and migrations.
- [Resource feature map](datagrid-resource-map.md) — Compare standalone lists with the features of a model resource.
- [Model scopes as filters](native-scopes.md) — Expose an existing model scope or multi-value WhereIn list as a filter.
- [Filtered links](resource-links.md) — Open a resource list with a selection already applied.

## Forms, Layouts & Relationships

- [Form layouts and sections](resource-forms.md) — Group fields into sections, tabs or a separate editor.
- [Live validation](precognition.md) — Validate one field on the server with Precognition.
- [Reactive forms](reactive-forms.md) — Update dynamic fields and recalculate totals from an unsaved order draft.
- [Relationships](relation-forms.md) — Configure BelongsTo with QuickCreate, BelongsToMany with editable PivotFields and dependent pickers.
- [Relation managers](relation-manager.md) — Manage child records and pivot attributes from their parent.
- [Tree picker](tree-picker.md) — Pick a value from a hierarchy.
- [Media gallery](gallery.md) — Browse photos and play videos on a record.

## Actions, Import/Export & History

- [Record and bulk actions](resource-actions.md) — Publish one resource record or run an operation on a selection.
- [Command editor](command-editor.md) — Review the effect of a server command before confirming it.
- [Batch editing](batch-edit.md) — Change several records in one table.
- [History and audit log](resource-history.md) — Inspect revisions and the changes recorded by the host.
- [Import CSV and XLSX](resource-import.md) — Map columns and preview rows before applying changes.
- [Export CSV and XLSX](resource-export.md) — Download filtered rows as a CSV file or an Excel workbook.
- [Background operations](background-operations.md) — Track queued work and retrieve completed files.
- [Versioned resources](resource-modules.md) — Generate a module for a model with a revision column.

## Authentication and security

- [Independent login, MFA and SSO](admin-auth.md) — Set up administrator sessions, two-factor authentication and single sign-on.
- [Administrator invitation workflow](admin-invitations.md) — Invite staff in independent login mode and handle acceptance, expiry and recovery.
- [Delegated staff profiles](staff-profiles.md) — Delegate profile updates to authorized staff.
- [One-time codes](otp.md) — Confirm a sensitive action with a single-use email code.

## Integrations

- [Choosing an integration](integrations.md) — Choose which features and supporting services an application needs.
- [File uploads](../integrations/gouploads/README.md) — Resume interrupted uploads to an authorized record.
- [Photo and video in the starter](../examples/starter/VIDEO.md) — Attach a photo or video file to a saved post and configure processing and playback.
- [Media Resizer](../integrations/mediaresizer/README.md) — Request image and video variants from Media Resizer.
- [Notification delivery](../integrations/notifyhub/README.md) — Connect Laravel notifications to NotifyHub.
- [AuthHub SSO](../integrations/authhub/README.md) — Connect independent panel accounts to an AuthHub identity server.
- [OpenID Connect SSO](../integrations/oidc/README.md) — Sign in independent administrators with a confidential OIDC provider.
- [Distributed locks](../integrations/locks/README.md) — Coordinate background jobs and invitation recovery leases over Laravel Redis.
- [Realtime updates](../realtime/README.md) — Authorize private and presence channels.
- [SQL Inspector and telemetry](observability.md) — Measure page preparation, table reads and queued imports.
- [Queue monitor](queue-monitor.md) — Inspect pending, delayed and reserved jobs. Check for missed heartbeats when the queue is empty.
- [Workflow monitor](workflow-monitor.md) — Read the native Laravel workflow journal.
- [AI drafts in the panel](ai.md) — Limit provider access to selected fields and review a suggested change before saving.
- [Developer MCP](developer-mcp.md) — Inspect page and form metadata from an IDE.
- [Local record tools](mcp.md) — Query permitted records from a local client.
- [Remote MCP](remote-mcp.md) — Grant remote access to selected records over HTTPS with OAuth.
- [MCP transport](../integrations/mcp/README.md) — Add the optional MCP adapter to a host.
- [Analytics](../integrations/analytics/README.md) — Read site reports after a Google outage or application restart.

## Recipes

- [Blog, CRM and shop](recipes.md) — Choose between an application handler and a model resource.
- [A grid outside the panel](../examples/datagrid-crud/README.md) — Run a standalone table in a separate frontend.
- [A Laravel cache driver](../examples/laravel-driver/README.md) — Read cached reports through the application's own driver.
- [Build an extension](extensions.md) — Package and verify a custom page, widget or field.
- [Share a catalog](catalog-package.md) — Reuse a module with resources and client extensions.
- [Share an entire panel](backoffice.md) — Distribute a panel and keep each application's policies local.

## API reference

- [Go API guide](go-api.md) — Find the import and entry point for a task.
- [Go packages](../reference/packages.md) — Browse declarations, methods and fields with links to source.
- [Client SDK](sdk.md) — Build a custom React or Vue client with `@assurrussa/flint-react` or `@assurrussa/flint-vue` and Vite HMR.
- [React exports](../reference/sdk/react.md) — Look up components, helpers and types in the React SDK.
- [Vue exports](../reference/sdk/vue.md) — Look up components, helpers and types in the Vue SDK.
- [Artisan CLI commands](cli.md) — Use Artisan to create accounts, inspect the client manifest and diagnose a deployment.

## Upgrading

- [Upgrading Flint](upgrading.md) — Update Flint, `flint-assets`, optional adapters and custom React or Vue clients.

Contributors can find the release procedure, historical notes and test
plans in the [contributor guide](../CONTRIBUTING.md#maintainer-notes).
