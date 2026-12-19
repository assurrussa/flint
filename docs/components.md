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
flint=$(go list -m -f '{{.Dir}}' github.com/assurrussa/flint)
cp "$flint/ui/sdk/flint-react-components.tgz" .
npm install ./flint-react-components.tgz
```

### Install for Vue

Use Vue 3.5 or a compatible 3.x release. The package ships compiled components.
Your app can keep its own Vue compiler for its pages.

```sh
flint=$(go list -m -f '{{.Dir}}' github.com/assurrussa/flint)
cp "$flint/ui/sdk/flint-vue-components.tgz" .
npm install ./flint-vue-components.tgz
```

Commit the selected archive and the npm manifests together. A frontend
without a Go module can copy the archive from the same Flint checkout.
Repeat the copy and install when updating. Run `npm ci` in a clean checkout
to verify the lockfile.

### Keep the full panel SDK

If your project already uses the [panel SDK](sdk.md), keep that package.
In the examples below, replace `flint-react-components` with `flint-react`
or `flint-vue-components` with `flint-vue`. The `/form` and `/datagrid`
entry points have the same props and events. You only need one package.

<details lang="ru">
<summary>Как установить только таблицу и форму без Inertia</summary>

Скопируйте из `ui/sdk` архив `flint-react-components.tgz` или
`flint-vue-components.tgz` и установите его через npm. В архиве уже есть
стили и типы. Если приложение использует полный SDK Flint, подключите
`/datagrid` и `/form` из него.

</details>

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

Continue with [custom Inertia pages](custom-pages.md),
[grid layout and actions](datagrid.md#row-actions) or
[building an extension](extensions.md).
