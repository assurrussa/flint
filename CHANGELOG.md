# Flint changelog

## Unreleased

### Upgrading from v1.0.0-rc.1

- Back up Starter before running migrations. The editable sample catalog
  adds an empty English name column. Personal posts add an optional
  300-character summary and tag storage. Older forms preserve the summary.
  The optional client card adds three tables. Seed examples explicitly.
  See [translations](docs/translations.md), [tags](docs/relation-forms.md)
  and the [client card](docs/resource-forms.md#edit-a-client-card).
- Configure [length limits, placeholders and help](docs/resource-fields.md#text-length-and-help)
  per field. Existing resources keep their previous behavior. Use keyed
  literals for field, action, navigation, form, MCP and module configuration
  types that gained optional fields. Rebuild custom clients with the matching SDK.
- For [standalone forms](docs/standalone-forms.md), use `SelectionForm`
  when a field accepts multiple choices. `Form` retains its scalar contract.
- MCP grants accept a duration in days. Existing grants retain their deadlines.
  Review each resource, section, operation and field before enabling writes.
  Register host actions with `Config.WithSection`. The Starter requires
  a separate grant and approval for moving a personal post to the trash.
  Run migrations before enabling queued commands. The optional
  [assistant](docs/ai.md) has separate permissions and no default provider.
- Choose the record language separately from the panel language. An empty
  translation can show a labeled original, a missing value or a required
  field error. Saving a shared price leaves translations unchanged.
- Existing MCP grants cannot insert directly. Configure the operation and
  issue a new grant for the specific creation fields. Rebuild host sections
  with keyed literals before adding creation or aggregate callbacks.
- The local Starter assistant can draft post summaries and tags or preview
  a batch of product names. The demo uses deterministic examples. Laravel
  Go v0.4.0 does not include native localization or AI packages.

- [#340](https://github.com/assurrussa/flint/pull/340) adds
  `IndependentAuthConfig.SocialProviders` and `AdminSecurityConfig.EmailVerification`.
  Replace positional literals of these types with keyed fields before upgrading.
  Both features default to off. [Social login](docs/admin-auth.md#sign-in-with-laravel-social)
  requires an explicit account link. A matching email grants no access.
- For independent accounts, back up the database and run `go run . migrate`
  with verification off. The `2026_12_21_000001_flint_admin_verification`
  migration adds two columns even when verification is disabled. Upgrade all
  processes that create administrators and test mail delivery before
  [requiring verification](docs/admin-auth.md#verify-the-current-administrator-email).
- [#341](https://github.com/assurrussa/flint/pull/341) and
  [#342](https://github.com/assurrussa/flint/pull/342) show preparation and
  SQL timings in [Starter](docs/observability.md#read-the-resource-list).
  Local and development environments enable inspection by default for
  independent Flint administrators with Access and `inspector.view`.
  Query shapes also require `inspector.debug`. Production defaults to off.
  Use `FLINT_SQL_INSPECTOR=orders` to opt in for Demo orders only.
- Rebuild custom React and Vue clients with the matching SDK for the new
  sign-in screens and the fix that hides timings when leaving a page.

### Breaking changes

#### Panel configuration and model writes

- Between `a9e49f4a` and `6faa44f4`, Inspector and Wizard added optional
  fields to `flint.Config`, `flint.ModelOptions[T]` and `resource.Mutation`.
  A positional caller built on the first revision and failed on the second.
  [Name existing fields before upgrading](docs/upgrading.md#panel-model-and-mutation-literals).
  The keyed caller builds on both revisions without a data migration.

#### Independent account providers

- `IndependentAuthConfig` accepts a list of named `Providers`. Switch positional
  literals to keyed fields. An existing `SSO` setting keeps its original callback.
  [Back up and migrate account links](docs/admin-auth.md#upgrade-existing-sso-links)
  with old writers stopped. Existing SSO sessions require a fresh sign-in.

#### List options

- `resource.GridFilterLinks` gained an optional `Labels` field. Replace
  `resource.GridFilterLinks{key, values}` with
  `resource.GridFilterLinks{Key: key, Values: values}`. The keyed form
  builds both before and after this change. Existing URLs still work.

- [#318](https://github.com/assurrussa/flint/pull/318) added `FilterLinks`
  to `resource.GridPresentation`. A consumer using the positional literal
  `resource.GridPresentation{summary, layout, views, empty}` built at
  `7efbe1a0` and failed to compile at `965c7360`. The following replacement
  built at both revisions. No data migration is required.

  ```go
  resource.GridPresentation{
      SummaryFields: summary, Layout: layout, Views: views, EmptyState: empty,
  }
  ```

- Use [keyed struct literals](maintainers/api-compatibility.md#lists-and-sign-in-before-v1)
  for `flint.Grid` and `resource.RecordActionInfo`. A standalone grid can
  select `SummaryFields` for narrow screens. A versioned resource can put
  one command in the row with `Primary()`. Both settings are optional.

#### Panel routes introduced before v1

- Since [#270](https://github.com/assurrussa/flint/pull/270), callers may
  have stored `flint.Prefix` in a variable with an explicit function type.
  Change its return type from `[]flint.Route` to `flint.Routes` to support
  group policies. Direct calls and assignments to `Module.Routes` still work.
  Repeated `Can` checks now require every permission. Declare only the
  intended keys and keep query strings and dot segments out of route paths.
  See the [migration examples](maintainers/api-compatibility.md#panel-routes-before-v1).
- Use keyed literals for navigation and page options to accommodate the
  optional `Icon` field. A route using middleware in a read-only role
  preview now needs [explicitly safe guards](docs/access.md).
- Use keyed `flint.GridAction` literals for the new `Icon` and `Overflow`
  fields. `RenderGrid` sends only declared column keys from `GridRow.Values`.
  Put write metadata in the action body. Each `form.Select` choice needs
  a unique value and a nonempty label.
- Use keyed `flint.Grid` and `flint.GridColumn` literals to allow for new
  optional controls, pagination and value formatting. Empty cells now
  show a dash and booleans use translated Yes and No labels.
- Use [field constructors](docs/forms.md#choose-controls) or keyed
  `form.Field` literals. Standalone fields now support defaults, hints,
  read-only display and native email, number, date and time controls.
  Rebuild custom clients with the matching SDK before using these controls.

#### Upgrading from the API baseline `bd55f25`

- [#264](https://github.com/assurrussa/flint/pull/264) requires an explicit
  `--auth` for `flint:make:page` and `flint:make:widget`. Scripts that omit
  the flag now stop before writing files. To keep the panel-wide audience
  available through `f299e16`,
  change `flint:make:page Guide` to `flint:make:page Guide --auth=panel`
  and `flint:make:widget Stats` to `flint:make:widget Stats --auth=panel`.
  Choose `--auth=host` for a host policy or `--auth=rbac` for a registered
  Access permission. [Migration examples](maintainers/api-compatibility.md#page-and-widget-generators-before-v1)
  cover both clients. Existing generated files and data need no changes.
  `make test-generated-components` passed four Chromium scenarios across
  React and Vue, including denial of direct requests before loading data.
- [#262](https://github.com/assurrussa/flint/pull/262) rejects custom clients
  missing `slugEditor` at registration when an editable field uses the
  built-in Slug editor, including inside a section. For a Go-only upgrade
  with an older contract-9 build, run
  `go run github.com/assurrussa/flint/cmd/flint-ui -client react` (or `vue`)
  from the host, then [refresh the lockfile, build and deploy the complete client](docs/installation.md#match-a-custom-client-to-the-registered-resources).
  No schema change is needed for this check. In `make test-client-compatibility`
  both old builds from `5680d48` were rejected only when the editor was
  required. All six compatible combinations passed on React and Vue.

#### Earlier upgrades from #177 through `bd55f25`

For a host still on [#177](https://github.com/assurrussa/flint/pull/177)
(`089c9c990c6a`), apply these migrations first. Use the
[host upgrade checklist](docs/upgrade-from-177.md#release-checklist)
to verify the application's own policies and data.

- **Framework calls.** Upgrade Laravel Go 0.3.0 to 0.4.0 with Flint and
  [any adapters the host imports](docs/upgrade-from-177.md#optional-go-modules).
  Replace `q.WhereHas(name, match)` with `q.HasWhere(name, match)` and
  `model.Associate(&row, name, parent)` with `model.Associate(&row, parent, name)`.
  The [call-by-call migration](docs/upgrade-from-177.md#laravel-go-calls)
  also covers named attach/detach, validation and response cleanup.
- **Go literals and map keys.** Use keyed fields in [expanded resource and
  module types](docs/upgrade-from-177.md#flint-registrations-and-behavior),
  including `flint.Route`, `resource.Presentation` and `resource.FormPreview`.
  Change `flint.WorkspaceOptions{true}` to
  `flint.WorkspaceOptions{DashboardWidths: true}`. The new `Grids` map makes
  the options non-comparable. Compare the fields separately and key caches
  by a stable ID. Change `resource.GridPresentation{layout, views}` to
  [`resource.GridPresentation{Layout: layout, Views: views}`](docs/datagrid.md#empty-resource-lists).
- **Resource extensions.** A patch supplying the only scope or policy now
  fails registration. [Declare both on the model registration](docs/native-scopes.md#bind-a-mandatory-model-scope)
  with `Scope: visible, Authorize: allow`. Reserve `NarrowScope` and
  `AuthorizeAdd` for further restrictions. A nil builder matches no rows.
- **Standalone grid preferences.** Register previously arbitrary grid keys
  with their owning page, for example
  `Grids: map[string]string{"stock": "warehouse.overview"}`. Keep the same
  key when [reading and saving with the current page props](docs/workspace.md#standalone-tables-on-custom-pages).
- **Gallery edits.** Put parent and attachment resources on the same writer
  pool. Assign the same `ModelOptions.Connection` to both or keep both on
  the application connection. [Reordering requires the whole collection](docs/gallery.md#business-database).
- **Gallery TUS staging.** Replace multipart fallback with a TUS transfer
  followed by the receipt at the projected `uploadUrl`. Obtain fresh signed
  receipts for previously staged uploads. [Tracked claims](docs/gallery.md#resumable-staging)
  need a shared writer. Use multipart on separate pools.
- **Managed media.** Move the processor onto the resource writer or remove
  the field's `Processing` assignment. [Media Resizer admission](integrations/mediaresizer/README.md)
  fails when a job could commit separately from its record.
- **Live validation.** Requests with `Precognition: true` no longer invoke
  the normal write handler. Add [`Route.Precognition`](docs/precognition.md#custom-pages)
  beside `Handler` or enable [`fields.Precognition`](docs/precognition.md#model-forms)
  and send the selected model field as `{ value }`.
- **Section drafts.** Replace direct snapshot mutation with `setValue`.
  Supply a stable `targetKey` for records sharing a URL, initialize
  `loading` on manually built `StandaloneSectionState` values and return
  [complete values and a version](docs/upgrade-from-177.md#react-and-vue-clients).
- **Command retries.** Replace unconditional preview and retry controls
  with `canPreview` and `canRetry` checks. Respect `locked` and
  [reconcile a lost response](docs/command-editor.md#unknown-results-and-retries)
  before submitting another write.
- **Batch fills.** An empty selection now changes zero rows. Change
  `fillColumn(key, value, [])` to `fillColumn(key, value)` to fill
  [all eligible loaded rows](docs/batch-edit.md#group-fills-on-custom-pages).
- **Custom client assets.** Deploy the entire output of one build.
  Replacing individual chunks can fail [manifest verification](docs/extensions.md#check-the-deployed-client).
  Older compatible manifests without hashes still load.
- **Background jobs.** Before replacing the web process and workers, run
  `go run . migrate` to install the operation execution columns. Keep
  the same prefix. For separate import databases also follow the
  [per-writer deployment order](docs/background-operations.md#deployment-order).

The [existing-data checks](maintainers/consumer-upgrade.md#upgrade-the-go-module-and-sdk-on-existing-data)
passed on React and Vue with SQLite for `a130edd → bd55f25` (including
the operation migration) and `fd9e66c → d26490b` (Go-only). The
[earlier Catalog](maintainers/consumer-upgrade.md#test-an-existing-catalog-installation)
and both standalone DataGrid consumers also passed. These fixtures start
after #177 and cover only their own host configurations.

### Added

- [Boolean shortcuts](docs/datagrid.md#filter-a-boolean-field) use the
  field's badge labels by default. Set `GridFilterLinks.Labels` to change
  only the link text by value and language. Rebuild custom React and Vue
  clients with the matching SDK.
- [Status links](docs/datagrid.md#switch-between-order-statuses) let users
  switch between subsets of a resource without losing search or other filters.
  Set `FilterLinks` on a keyed `resource.GridPresentation`. Rebuild custom
  clients to render the links.
- An [optional Health example](docs/queue-monitor.md#check-the-queue-worker-and-scheduler)
  displays worker and scheduler signals with the age of the last report.
- [Profile an order list](maintainers/client-profile.md#profile-an-order-list)
  on PostgreSQL and MySQL with `make profile-orders`. The optional
  [`flint:doctor --index-prefix`](docs/cli.md#check-the-leading-columns-of-an-index)
  flag checks leading column names on the default writer. It creates no indexes
  and leaves the exit status of `--strict` unchanged.
- [Generate a first resource](docs/resource-modules.md#choose-fields-from-a-model) from an existing Go
  model with `flint:make:resource`. Preview read-only fields with `--suggest`,
  choose them with `--fields` and add the host's scope, permissions and write rules.
- Try the [component gallery](docs/component-gallery.md) on React or Vue.
  The [standalone entry points](docs/components.md) also ship as separate,
  optional packages for hosts that only need the table, form or grid layout
  editor.

- [Standalone grids](docs/grids.md#search-filter-and-sort-rows) can share
  the resource toolbar, filters, sort order, page sizes and time display.
  `Grid.ReadQuery` is optional. The application still scopes the query
  and handles every write. A successful row command can follow one
  paginator recovery link if the current page has become empty.

- [Named panel targets](docs/routing.md#generate-urls) reuse Laravel routes
  for links, row actions and forms. `GetGrid` and `GetForm` declare the two
  built-in pages. `KeepQuery` preserves selected list parameters on a
  round trip through a child page and its breadcrumb.
- [The host application guide](docs/host-application.md) covers `flint.Shell`,
  named Laravel routes, route groups, native middleware and policies, and
  `flint.Can`. The same route can supply a menu link, icon, breadcrumb,
  search result and dashboard shortcut. Dashboard builders supply widths
  unless the application chooses its own.
- [Host-owned forms and grids](docs/standalone-forms.md) work with ordinary
  Laravel Go handlers in both embedded clients. The new `form` package and
  React and Vue `/form` exports are also usable independently. Panel routes
  can declare their path, permission, menu and required page together.
  Route titles carry through to the grid and forms. One locale catalog
  covers navigation, controls and server messages. Row actions use the
  same icons and menu as the rest of the panel.
  The independent starter includes **My posts** when Access is enabled.
  Run migrations and rebuild any custom client before enabling it, or set
  `FLINT_DEMO_POSTS=false` to skip this optional example.
- [Release checks](maintainers/releasing.md) verify clean installs and collect
  per-command evidence for core and the [optional adapters](docs/integrations.md).
  The [recovery rehearsal](maintainers/consumer-upgrade.md#rehearse-an-upgrade-and-recovery)
  carries live React and Vue sessions and pending work across upgrades and
  restores isolated backups on SQLite, PostgreSQL and MySQL.
- Pages and widgets support `--client both`.
  [Resource generators](docs/resource-modules.md) support an existing
  model's `--revision-column` and a module with `--kind=resources`.
- The [installation guide](docs/installation.md) covers independent
  authentication, a host login and the initial Access grant.

### Changed

- In the independent starter, [Quick actions](docs/navigation-dashboard.md#arrange-the-dashboard-for-order-entry-or-processing)
  appear above **Orders by status** by default. Saved layouts keep their order.
- Both [administrator mail](docs/admin-auth.md#configure-mail-and-server-services)
  and [host OTP](docs/otp.md#choose-a-sender) prepare the built-in Laravel
  transport when a worker starts. An invalid sender address or missing
  Resend key stops startup before the first claim. Reload workers with
  fresh configuration after rotating provider settings.
- [Keyboard navigation](docs/accessibility.md) follows the visible controls.
  Active filters take less vertical space on narrow lists.

- React and Vue share a refreshed shell, navigation, forms, grids and
  notification inbox. The default Flint palette pairs teal actions with
  cool gray or deep blue surfaces. Wide lists align the outer columns with
  the toolbar. Other palettes, custom fills and named gradients retain
  their settings.
  [Project appearance](docs/workspace.md) adds gradient presets and optional
  motion. Use named fields for `appearance.Design` literals to accommodate
  the new optional `GradientSpeed` field. Existing settings need no migration.
- The independent starter [dashboard](docs/navigation-dashboard.md) links
  metrics to authorized lists and shows order status totals and recent
  orders to administrators with the appropriate access. Use named fields
  in `flint.WidgetItem` literals to accommodate optional `Details` translations.

- Gallery, RichText and ordinary resumable fields now use the same
  [settings selection](maintainers/upload-boundary.md) for registration and
  admission. Record and attachment authorization still run on each request.
  No client rebuild or data migration is needed for this refactor.

### Fixed

- [React Modal and Drawer](docs/component-gallery.md#return-focus-after-closing-a-modal-or-drawer)
  keep focus in the active field when a parent render supplies a new
  `focusFallback` callback. Closing or unmounting the dialog uses the latest
  fallback if the opener is gone.
- In both clients `usePanelRequest` clears its loading flag when the
  caller aborts. A late response cannot replace a newer request’s result
  or clear its loading indicator.

- A cancelled or failed return visit now leaves a confirmed save visible.
  Standalone forms, row actions and inline editors offer a read without
  replaying the mutation. Cancelling a list refresh before it starts
  releases the busy indicator in both clients.
- [Role preview](docs/access.md) preserves the original route's feature
  gate. GET routes with middleware stay out of preview unless the host marks
  each guard with `flint.AllowInPreview(guard)` after verifying it is safe
  for read-only requests. The live route keeps its existing behavior.
- An AuthHub token rotation can finish after a browser disconnect within
  the verification deadline. If verification still fails, Flint logs the
  request ID and offers [sign-in recovery](docs/admin-auth.md#recover-from-an-unavailable-sso-session).
  Custom clients should rebuild with the matching SDK to show the new
  recovery actions. No database migration is required for these changes.
