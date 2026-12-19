# React and Vue components

Use the standalone `Form` and `DataGrid` inside a custom page or an
application that already has its own router. Both components accept data
from the caller. They require no panel session, CRUD endpoint or Inertia
visit. For an embedded panel that needs no frontend build, use the Go
[grid](grids.md) and [form](forms.md) handlers.

## Prepare the client

[Prepare the matching Flint SDK](installation.md#choose-how-to-extend-the-panel)
from the application's Go module. The imports below come from the packaged
SDK archive. Choose one client. Use the subpath imports to load the controls
and their styles without importing the panel application.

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
import { DataGrid } from '@assurrussa/flint-react/datagrid'
import { Form, type FormField } from '@assurrussa/flint-react/form'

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
import { DataGrid } from '@assurrussa/flint-vue/datagrid'
import { Form, type FormField } from '@assurrussa/flint-vue/form'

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
