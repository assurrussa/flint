# Client SDK

The Go package includes both production clients. Use a custom client when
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
| `/form` | [Form](../reference/sdk/react.md#formform) | [Form](../reference/sdk/vue.md#formform) | Controlled fields and submission events |
| `/datagrid` | [DataGrid](../reference/sdk/react.md#datagriddatagrid) | [DataGrid](../reference/sdk/vue.md#datagriddatagrid) | Table, selection controls supplied by the caller and layout |
| `/build` | [flintBuild](../reference/sdk/react.md#buildflintbuild) | [flintBuild](../reference/sdk/vue.md#buildflintbuild) | Vite setup, capabilities and extension metadata |

The complete package names are `@assurrussa/flint-react` and
`@assurrussa/flint-vue`. The generated client installs a local
`flint-sdk.tgz` from the host's Go dependency. Keep the SDK version,
Go revision and deployed asset version distinct.

## Prepare and build

Use Node 24 in the host's Go module. For React, run the following.

```sh
go run github.com/assurrussa/flint/cmd/flint-ui -client react
cd flint-ui/react
npm ci
npm run typecheck:extensions
npm run build
```

For Vue use the Vue client directory and flag.

```sh
go run github.com/assurrussa/flint/cmd/flint-ui -client vue
cd flint-ui/vue
npm ci
npm run typecheck:extensions
npm run build
```

In the host, set `cfg.Client` to `flint.React` or `flint.Vue`. Supply a
filesystem rooted at the **contents** of the matching `dist` directory.
For example, from the host root with the Go `os` package imported, a local
React build uses the following settings.

```go
cfg.Client = flint.React
cfg.ClientFS = os.DirFS("flint-ui/react/dist")
```

In production embed or deploy the directory with the server. Include
the manifest and every hashed asset. Register the matching pages and
components before directing traffic to the new version.

<details lang="ru">
<summary>Как собрать клиент React или Vue из модуля Go</summary>

Из корня приложения запустите
`go run github.com/assurrussa/flint/cmd/flint-ui -client vue`. Для React замените
`-client vue` на `-client react`. Подключите соответствующий пакет
`@assurrussa/flint-vue` или `@assurrussa/flint-react` из архива SDK. Проверьте сборку и
укажите каталог `dist` в `ClientFS`.

</details>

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

## Check compatibility

Run `go run . flint:doctor --json` in the host once it starts. Check the
client, SDK fingerprint, manifest contract, capabilities and bundle version.
When an old client lacks an enabled page or required control, startup may
fail before the console can run. Use the standalone tool, [refresh the
lockfile](upgrading.md#refresh-an-existing-custom-client) and rebuild.
Never add a capability by editing the manifest.

A client source change in the Flint repository requires `make ui-build`.
The [React](../reference/sdk/react.md) and [Vue](../reference/sdk/vue.md)
indexes list the exported names, public types, pages, slots and enabled
capabilities for this checkout.
