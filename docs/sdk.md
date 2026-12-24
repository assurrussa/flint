# Client SDK

Prebuilt React and Vue clients are available via
`github.com/assurrussa/flint-assets/{react,vue}`. Use a custom client when
you need your own Inertia pages, field components, widgets or slots.
The host builds the selected SDK with its own extension code.
Try the [component gallery](component-gallery.md) to copy a working example.

For a form or table in an existing application, [install the standalone
components](components.md#prepare-the-client). They require only React or
Vue and the ability to import CSS.

## Pick an entry point

In the documentation search, include the client name to find its export.
Try `React Button` or `Vue DataGrid`. If two entry points export the same
name, include the subpath. For example, `Vue form.FormField` finds the
field type for a standalone form.

| Entry | React | Vue | Purpose |
| --- | --- | --- | --- |
| Package root | [flint-react](../reference/sdk/react.md) | [flint-vue](../reference/sdk/vue.md) | Panel components, hooks or composables, requests and notifications |
| `/controllers` | [createWriteState](../reference/sdk/react.md#controllerscreatewritestate) | [createWriteState](../reference/sdk/vue.md#controllerscreatewritestate) | Framework-free controller factories, write-engine primitives and pure helpers |
| `/form` | [Form](../reference/sdk/react.md#formform) | [Form](../reference/sdk/vue.md#formform) | Controlled fields and submission events |
| `/datagrid` | [DataGrid](../reference/sdk/react.md#datagriddatagrid) | [DataGrid](../reference/sdk/vue.md#datagriddatagrid) | Table, selection controls supplied by the caller and layout |
| `/build` | [flintBuild](../reference/sdk/react.md#buildflintbuild) | [flintBuild](../reference/sdk/vue.md#buildflintbuild) | Vite setup, capabilities and extension metadata |

The complete package names are `@assurrussa/flint-react` and
`@assurrussa/flint-vue`. Both packages publish compiled ESM modules, CSS
and `.d.ts` declarations to npm with SemVer peer ranges (`vite: ^8.0.0`,
`react: ^18.2.0 || ^19.0.0`, `vue: ^3.5.0`). For applications that need no
custom frontend code, import the prebuilt embedded bundle from
`github.com/assurrussa/flint-assets/react` or `github.com/assurrussa/flint-assets/vue`
and pass `.FS()` to `flint.Config.ClientFS`.

## Prepare and build

Use Node 24 in the host's Go module. For React, run the following.

```sh
go run . flint:prepare-ui
cd flint-ui/react
npm install
npm run dev      # local Vite HMR when APP_ENV=local and Config.Vite is set
npm run build    # production dist/ with SHA-256 flint-manifest.json
```

For Vue, run the standalone scaffold or pass `--client=vue` to `flint:install`:

```sh
go run github.com/assurrussa/flint/cmd/flint prepare-ui --client=vue
cd flint-ui/vue
npm install
npm run dev      # local Vite HMR when APP_ENV=local and Config.Vite is set
npm run build    # production dist/ with SHA-256 flint-manifest.json
```

The generated `vite.config.ts` enables auto-discovery for `pagesDir: './pages'`,
`fieldsDir: './fields'` (`app.field.<kebab>`), `cellsDir: './cells'`
(`app.cell.<kebab>`), and `widgetsDir: './widgets'` (`app.widget.<kebab>`).
During `npm run dev`, `flintBuild` writes a Vite `hot` file and watches those
directories so new pages, fields, cells and widgets reload without rebuilding
`dist/`. Outside `APP_ENV=local` (or without an active `hot` file), Flint
strictly verifies `dist/flint-manifest.json` and every asset hash.

In the host, set `cfg.Client` to `flint.React` or `flint.Vue` and supply a
filesystem rooted at the **contents** of the matching `dist` directory (from
the host root with the Go `os` package imported):

```go
cfg.Client = flint.React
cfg.ClientFS = os.DirFS("flint-ui/react/dist")
```

In production embed or deploy the `dist` directory with the server, including
`flint-manifest.json` and every hashed asset.

## Coexisting with Tailwind CSS v4

Flint declares its CSS cascade layers in the following order at the top of
`style.css` and standalone component stylesheets:

```css
@layer theme, base, datagrid, flint.tokens, flint.base, flint.layout, flint.components, flint.utilities, components, utilities;
```

Tailwind CSS v4's `@layer theme` and `@layer base` (Preflight) sit below
`flint.components`, so Preflight does not reset Flint buttons, borders or
inputs. Tailwind's `@layer components` and `@layer utilities` sit above
`flint.components`, so utility classes work directly on custom pages and
component overrides without `!important`. Unlayered host styles take
precedence, and `flintBuild` splits pages and heavy editors such as
`richtext-tiptap` and `tus-upload` into lazy chunks.

## Choose how to extend the UI

| Goal | Host responsibility | Client API |
| --- | --- | --- |
| Add a work page | Register the component name, props and policy | [Page discovery and layouts](custom-pages.md) |
| Show a list and form in your own app | Fetch authorized rows and handle submission | [Runnable Form and DataGrid example](components.md) |
| Save only one part of a draft | Select writable fields, policy and conflict checks | [Section editor](resource-forms.md#independent-drafts-on-a-custom-page) |
| Confirm a command | Authorize the operation again on receipt | [Command editor](command-editor.md) |
| Pick related records | Scope initial labels and search | [ChoicePicker](relation-forms.md#use-the-picker-on-a-custom-page) or [TreePicker](tree-picker.md) |
| Display a custom metric | Check the viewer and load typed data | [Widget registration](extensions.md#generate-a-page-or-dashboard-widget) |
| Replace a header control | Pass only public authorized props | [Slots](modules.md#share-a-header-control) |

Keep shared business rules and permission checks in Go. Use the
[panel request helpers](custom-pages.md#connect-actions-to-the-shell)
for protected interactions. Call `notify` for temporary feedback, and
use the [inbox](notification-center.md) for events that need durable history.

## Style custom pages and reuse primitives

Use `--flint-*` variables for the current theme. Both `@assurrussa/flint-react`
and `@assurrussa/flint-vue` export identical layout primitives (`Columns`,
`Stack`, `DescriptionList`), rich form editors (`FieldRenderer`,
`MarkdownEditor`, `CodeEditor`, `ColorField`, `TagsField`, `KeyValueField`,
`JSONRepeaterField`), Top-Layer overlays (`Popover`, `DropdownMenu`,
`RowActions` using native `popover` with CSS Anchor Positioning and JS flip
fallback), and client command-palette registration (`registerSearchCommands`).
Open the [component gallery](component-gallery.md) for interactive controls,
example markup and keyboard behavior. A custom sidebar receives
`sidebarCollapsed` in its slot props; keep an accessible name on each
destination when the sidebar only shows icons.

### Customize a resource record preview

Register a slot named `flint.resource.<resource key>.detail` in the same
client build. For example, `flint.resource.categories.detail` replaces the
content of the Categories **View** dialog. Flint retains its header,
close controls and focus behavior; without a slot the regular field list shows.

The React or Vue component receives `RecordDetailProps`: the row's `id`
and its readable, display-ready `values`. Use your own component markup
for layout, links, or structured content. Stored values are data, not HTML;
do not render them as raw markup. The slot does not fetch additional data
or grant access to hidden fields.

### Action feedback

Flint's Go handlers own the type, title, and localized text of built-in operation notifications. An explicit Refresh delivers its notification with the updated Inertia list. With server-side sessions, the resource editor uses Inertia redirects and one-time flash data, with field errors on the form page. The editor uses the JSON action contract with cookie sessions or when session middleware is unavailable. Table deletion and project appearance saves deliver their operation notifications in JSON. Hosts with custom client bundles should rebuild with the current SDK to receive server-driven notifications.

React and Vue render the same payload, including through a custom notification provider. A failure to reach the server uses a catalog supplied as an Inertia once prop. The panel loads a fresh catalog when the locale revision changes and uses it across visits. A confirmed deletion followed by a failed reload keeps its confirmed status and prompts the user to refresh. Diagnostics retain their separate permission checks.

Flint compares decoded model fields and normalized appearance settings after applying authorization and revision checks. A valid request with the current values succeeds quietly and keeps the existing revision.

Successful changes to the personal color mode or interface language are reflected directly in the panel. The panel shows a notification if saving or applying the preference fails.

Both SDKs export `confirmAction({ title, confirmLabel, danger })` and
`notify({ type, title?, message, action? })` for custom components. Await
confirmation before performing a destructive action. Notification types are
`success`, `info`, `warning`, and `error`. Pass `action: { label: 'Undo', onSelect }`
for inline **Toast Undo** actions inside the toast card (also supported inside
modal dialogs via `feedbackWithin`).

The built-in confirmation and notification providers are enabled by default. Custom apps can replace either one with `mountFlint({ feedback: { confirm, notify } })`. A custom confirmation provider receives an `AbortSignal` so it can close its dialog on navigation. Set either provider to `false` to disable it. Disabled confirmation declines the action, and validation remains visible in the form when cards are disabled.

In React and Vue, custom `notify` providers can key queued notices by
`notification.operationId`. Pass an optional `feedback.dismissOperation(id)`
to remove the matching notice when a result arrives, My operations displays
the job, or Flint clears notices. Ignore IDs that have already timed out.

## Check compatibility

Run `go run . flint:doctor --json` in the host once it starts. Check the
client, SDK fingerprint, manifest contract, capabilities and bundle version.
When an old client lacks an enabled page or required control, startup may
fail before the console can run. Update `@assurrussa/flint-{react,vue}`, [refresh the
lockfile](upgrading.md#refresh-an-existing-custom-client) and rebuild.
Never add a capability by editing the manifest.

Custom bundles use client contract 9 with additive boolean `capabilities`
flags (`actionEffects`, `tableSummaries`, `softDeleteModes`, `morphToSelect`,
`slugEditor`, `relationForms`, and more). Prepare the SDK and rebuild `dist`
whenever enabling a feature that requires a new capability. Form controls
follow the action URLs provided by the server.

A client source change in the Flint repository requires `make ui-build`.
The [React](../reference/sdk/react.md) and [Vue](../reference/sdk/vue.md)
indexes list the exported names, public types, pages, slots and enabled
capabilities for this checkout.
