# React and Vue components

Use the standalone `Form` and `DataGrid` inside a custom page or an
application that already has its own router. Both components accept data
from the caller. They require no panel session, CRUD endpoint or Inertia
visit. For an embedded panel that needs no frontend build, use the Go
[grid](grids.md) and [form](forms.md) handlers.

To try each control and copy a complete example, open the
[component gallery](component-gallery.md).

## Prepare the client

Use the small component archive if your application only needs these
controls. Each package contains JavaScript modules, CSS and TypeScript
declarations. Its only peer is the framework you use. You can keep the
application's router and bundler. The examples below use a bundler that
can import CSS.

From the directory with your `package.json` inside a Go application that
[depends on Flint](installation.md), choose one of these installs.

### Install for React

Use React 18.2 or 19 and your existing React DOM renderer.

```sh
npm install @assurrussa/flint-react-components
```

### Install for Vue

Use Vue 3.5 or a compatible 3.x release. The package ships compiled components.
Your app can keep its own Vue compiler for its pages.

```sh
npm install @assurrussa/flint-vue-components
```

Each standalone package exposes three subpath entries (plus `.` re-exporting all of them):

- `/datagrid` — `DataGrid`, `GridLayoutEditor`, and layout helpers
- `/form` — `Form`, `Wizard`, and form state helpers
- `/ui` — Inertia-free primitives (`Alert`, `Badge`, `Button`, `Checkbox`, `ChoicePicker`, `Drawer`, `FormField`, `Icon`, `IconButton`, `Input`, `Modal`, `Panel`, `Rating`, `Select`, `Tabs`, `Tooltip`, `TreePicker`)

Commit the selected archive and the npm manifests together. A frontend
without a Go module can copy the archive from the same Flint checkout.
For [updates](#update-a-standalone-package), give each archive a distinct filename.

### Keep the full panel SDK

If your project already uses the [panel SDK](sdk.md), keep that package.
The props and events are identical. Use these two imports in place of
the standalone imports in the [draft list](#try-a-draft-list).

**React inside a panel**

```tsx
import { Form, type FormField } from '@assurrussa/flint-react/form'
import { DataGrid } from '@assurrussa/flint-react/datagrid'
```

**Vue inside a panel**

```ts
import { Form, type FormField } from '@assurrussa/flint-vue/form'
import { DataGrid } from '@assurrussa/flint-vue/datagrid'
```

For a complete file, select **Form** or **DataGrid** in the
[gallery](component-gallery.md) and choose **Panel SDK** or
**Standalone components**. The standalone packages also export both
components at their root. Use the subpaths to import just one control.

<details lang="ru">
<summary>Как установить только таблицу и форму без Inertia</summary>

Скопируйте из `ui/sdk` архив `flint-react-components.tgz` или
`flint-vue-components.tgz` и установите его через npm. В архиве уже есть
стили и типы. Если приложение использует полный SDK Flint, подключите
`/datagrid` и `/form` из него.

</details>

For a `Modal` or `Drawer`, use the panel SDK and
[choose where focus goes after closing](component-gallery.md#return-focus-after-closing-a-modal-or-drawer).

## Try a draft list

Enter a title and select **Add draft**. An empty title displays an inline
error. A valid title adds a row. Reloading clears your changes. This
example keeps state inside the component and makes no network requests
when saving. For a persisted edit, use a server-validated request.

<!-- demo: drafts -->
![Adding a draft using the standalone Vue Form and DataGrid](draft-list-vue.png)

### React

Place this component in `DraftList.tsx` in the prepared React application.

<!-- source: testdata/docs/ui/DraftList.tsx -->
```tsx
import { useState } from 'react'
import { DataGrid } from '@assurrussa/flint-react-components/datagrid'
import { Form, type FormField } from '@assurrussa/flint-react-components/form'

const fields: FormField[] = [{ key: 'title', label: 'Post title', kind: 'text' }]
const columns = [{ key: 'title', label: 'Drafts' }]

export default function DraftList() {
  const [titles, setTitles] = useState(['A weekend by the coast'])
  const [title, setTitle] = useState('')
  const [error, setError] = useState('')
  const rows = titles.map((title, id) => ({ id: String(id), values: { title } }))

  function add() {
    if (!title.trim()) {
      setError('Enter a title.')
      return
    }
    setTitles([...titles, title.trim()])
    setTitle('')
    setError('')
  }

  return <>
    <Form fields={fields} values={{ title }} errors={{ title: error }}
      onChange={(_, value) => setTitle(String(value))} onSubmit={add}>
      <button type="submit">Add draft</button>
    </Form>
    <DataGrid columns={columns} rows={rows} emptyLabel="No drafts" />
  </>
}
```

### Vue

Place this component in `DraftList.vue` in the prepared Vue application.

<!-- source: testdata/docs/ui/DraftList.vue -->
```vue
<script setup lang="ts">
import { computed, ref } from 'vue'
import { DataGrid } from '@assurrussa/flint-vue-components/datagrid'
import { Form, type FormField } from '@assurrussa/flint-vue-components/form'

const fields: FormField[] = [{ key: 'title', label: 'Post title', kind: 'text' }]
const columns = [{ key: 'title', label: 'Drafts' }]
const titles = ref(['A weekend by the coast'])
const title = ref('')
const error = ref('')
const rows = computed(() => titles.value.map((title, id) => ({
  id: String(id), values: { title },
})))

function add() {
  if (!title.value.trim()) {
    error.value = 'Enter a title.'
    return
  }
  titles.value.push(title.value.trim())
  title.value = ''
  error.value = ''
}
</script>

<template>
  <Form :fields="fields" :values="{ title }" :errors="{ title: error }"
    @change="(_, value) => title = String(value)" @submit="add">
    <button type="submit">Add draft</button>
  </Form>
  <DataGrid :columns="columns" :rows="rows" empty-label="No drafts" />
</template>
```

## Connect the controls to your application

| Data or event | React | Vue |
| --- | --- | --- |
| Ordered fields | `fields={fields}` | `:fields="fields"` |
| String and boolean values | `values={values}` | `:values="values"` |
| One error string per key | `errors={errors}` | `:errors="errors"` |
| A field change | `onChange` | `@change` |
| Submit with the current values | `onSubmit` | `@submit` |
| Sort a column | `onSort` | `:on-sort` |
| Grid action | `onAction` | `:on-action` |
| Custom cell | `renderCell` | `#cell` slot |
| Row actions | `renderActions` | `#actions` slot |

`Form` renders a form element. Place a submit button inside it. Pass
`disabled` while awaiting a response. In a multi-field form, update
the key received by the change handler. Keep the rest of the values
and clear only the errors you have handled.

`DataGrid` receives `columns`, `rows` and `emptyLabel`. This append-only
example uses each insertion position as an ID. For mutable records use
stable server-issued IDs. The caller owns loading, sort, pagination and
action dispatch. Send only authorized data to the browser.

A change handler receives `(key, value)`. Submit uses the values held by
your component. For a validation response (422), set `errors` by field
key and keep the draft. For a stale write (409), keep the unsaved input
and let the user reload the current record. A sort handler receives
`{ key, direction }`. An action handler receives `(row, action)`. Check the
row and revision again on the server. See the [publication example](resource-actions.md).

### Styles

Both subpaths load their CSS. Keep CSS imports enabled in the bundler.
Set variables on a wrapper to adapt spacing and focus to your site.

```css
.drafts {
  --flint-form-gap: .75rem;
  --flint-control-height: 44px;
  --flint-focus: #2563eb;
}
```

### Update a standalone package

After updating the Go dependency, copy the matching archive and install it
under a new filename. npm can reuse an old lock entry when two archives
have the same path and package version. Run this in the client directory.
Set `client=vue` for Vue.

```sh
client=react
flint=$(go list -m -f '{{.Dir}}' github.com/assurrussa/flint)
version=$(go list -m -f '{{.Version}}' github.com/assurrussa/flint)
archive="flint-$client-components-$version.tgz"
cp "$flint/ui/sdk/flint-$client-components.tgz" "$archive"
npm install "./$archive"
npm ci
```

For a local checkout, use its commit in the filename. Verify the new
`resolved` and `integrity` entries in `package-lock.json` and run the app's
type check and build. Commit the archive and both npm manifests together.
For a panel client, [refresh its SDK and lockfile](upgrading.md#refresh-an-existing-custom-client).

Continue with [custom Inertia pages](custom-pages.md),
[grid layout and actions](datagrid.md#row-actions) or
[building an extension](extensions.md).
