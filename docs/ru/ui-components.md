# UI-компоненты, кастомные ячейки, графики и иконки

Все визуальные компоненты Flint реализованы с полным паритетом для React 19 и
Vue 3.5 и единым набором CSS-токенов со светлой и
тёмной темой. Их можно использовать как внутри админки, так и в обычном
веб-приложении без Inertia.

## Кастомные ячейки таблиц и карточек (`IndexComponent` / `DisplayComponent`)

Когда стандартного текстового форматирования `fields.DisplayUsing` недостаточно
и нужно отрендерить интерактивный бейдж, прогресс-бар или превью с иконкой,
подключите кастомный компонент отображения на поле:

```go
statusField := fields.Select("status", "Статус", orderStatuses,
    fields.Editable(),
    fields.IndexComponent("app.cell.order-status"),
)
```

- `fields.IndexComponent("app.cell.order-status")` заменяет рендер ячейки
  только в таблице списка (`IndexPage`).
- `fields.DisplayComponent("app.cell.order-status")` заменяет отображение и в
  списке, и на карточке просмотра (`Detail`).
- В клиентском каталоге файлы из `cellsDir: './cells'` обнаруживаются
  автоматически (`cells/OrderStatusCell.tsx` -> `app.cell.order-status`).

## Открытый реестр SVG-иконок

Помимо встроенного набора иконок, вы можете зарегистрировать собственные SVG-пути:

- **На сервере (едино для React и Vue):** передайте карту описаний `flint.IconSpec` в
  `flint.Config{Icons: map[string]flint.IconSpec{"invoice": {ViewBox: "0 0 24 24", Paths: []string{"M6 3h9l4 4v14H6z"}}}}`.
- **На клиенте:** вызовите `registerIcons({ invoice: { viewBox: '0 0 24 24', paths: ['M6 3h9l4 4v14H6z'] } })`
  из `@assurrussa/flint-react` или `@assurrussa/flint-vue` (либо из
  `-components/ui`).

## Графики `<Chart>`, карточки `<MetricCard>` и базовые примитивы

В ядро SDK и автономный subpath `./ui` входят компоненты без тяжёлых внешних
графических библиотек:

- **`<Chart>`** — интерактивные SVG-графики типов `line`, `bar`, `area` и
  `donut` с мульти-сериями, тултипами, легендой и автоматической поддержкой
  светлой/тёмной темы.
- **`<MetricCard>`** — KPI-карточка со значением, дельтой, тоном и иконкой.
  В Go-пакете `github.com/assurrussa/flint/dashboard` доступны декларативные
  агрегаты моделей `CountModel`, `SumModel`, `AvgModel`, `TrendCount` и
  `TrendSum` с периодами `Last7Days`, `Last30Days`, `Last90Days`, `ThisMonth`
  и бакетами `LastNDays`, `LastNWeeks`, `LastNMonths` (требуют явный `scope`).
- **Примитивы раскладки:** `Columns` (адаптивная сетка 1–4 колонки), `Stack` и
  `DescriptionList`.
- **Интерактивные примитивы и оверлеи:** `Card`, Top-Layer `Popover` /
  `DropdownMenu` (на нативном HTML `popover` с CSS Anchor Positioning и
  автопереворотом у края экрана), `EmptyState`, `Skeleton`, `Alert`, `Badge`,
  `Button`, `Drawer`, `Modal`, `Panel`, `Tabs`, `Tooltip`, `ChoicePicker`,
  `TreePicker`, `Rating`.
- **Редакторы для кастомных страниц (в основном SDK):** `FieldRenderer`,
  `MarkdownEditor`, `CodeEditor`, `ColorField`, `TagsField`, `KeyValueField`,
  `JSONRepeaterField` (с перетаскиванием строк и клавиатурным перемещением).
- **Уведомления с Undo, подтверждения и команды `Cmd+K`:** `notify({ type, message, action })`
  поддерживает кнопку отмены действия прямо в тосте, `confirmAction(...)`
  открывает диалог подтверждения, а `registerSearchCommands(...)` добавляет
  пользовательские команды в палитру поиска.

## Использование компонентов вне админки

Установите автономный пакет без зависимости от Inertia (`@assurrussa/flint-react-components`
или `@assurrussa/flint-vue-components`) и импортируйте только нужные точки входа:

### React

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

Попробовать каждый компонент интерактивно и скопировать готовый код React/Vue
можно в [галерее компонентов](../ui-components.md) (или в стартере на
`/admin/ui-gallery` при включённом `flint.UIGallery()`).
