# Клиентский SDK и автономные компоненты

Flint публикует четыре скомпилированных npm-пакета (ESM + `.d.ts` + CSS, без
исходников `.tsx`/`.vue` и без требования `allowImportingTsExtensions` в
`tsconfig.json`):

| Пакет | Назначение |
| --- | --- |
| `@assurrussa/flint-react` | Полный SDK для кастомного React 19 клиента панели |
| `@assurrussa/flint-vue` | Полный SDK для кастомного Vue 3.5 клиента панели (100% паритет с React) |
| `@assurrussa/flint-react-components` | Автономные UI-примитивы, DataGrid и Form для обычных React-приложений без Inertia |
| `@assurrussa/flint-vue-components` | Автономные UI-примитивы, DataGrid и Form для обычных Vue-приложений без Inertia |

Peer-зависимости открыты по SemVer: `vite: ^8.0.0`, `react: ^18.2.0 || ^19.0.0`,
`vue: ^3.5.0`.

## Точки входа основных SDK

Оба пакета `@assurrussa/flint-react` и `@assurrussa/flint-vue` предоставляют
следующие точки входа:

- Корневой экспорт `.`: компоненты панели (`Shell`, `ProfileForm`,
  `GalleryEditor`, `BatchEditor`, `SectionEditor`, `TreePicker`),
  хуки/композаблы (`useWriteState`, `useSectionEditor`, `useCommandEditor`,
  `useDraftGuard`, `useLocale`, `usePanelRequest`), `FieldRenderer`, богатые
  редакторы, запросы, уведомления и контракты.
- `@assurrussa/flint-react/controllers` (или `vue`): фабрики контроллеров без
  привязки к фреймворку (`createWriteState`, `createSectionEditorState`,
  `createCommandEditorState`, `createBatchEditor`, `createGalleryEditor`,
  `createProfileForm`, `createTreePicker`), примитивы записи и фокуса
  (`claimPendingWrite`, `classifyWriteReply`, `hasOverlappingWrite`,
  `pendingWritesSnapshot`, `subscribePendingWrites`, `focusFirstInvalid`,
  `restoreFocus`) и чистые вспомогательные функции (`batchEditRowLabel`,
  `formatBatchValue`, `diffProfileValues`, `formatProfileValue`,
  `groupProfileFields`, `buildVisibleTreeRows`, `selectedTreeIds`).
- `@assurrussa/flint-react/form` (или `vue`): контролируемая `Form`.
- `@assurrussa/flint-react/datagrid` (или `vue`): презентационный рендерер `DataGrid`.
- `@assurrussa/flint-react/build` (или `vue`): Vite-плагин `flintBuild`.

## Точки входа пакетов компонентов

Оба пакета `@assurrussa/flint-{react,vue}-components` предоставляют 4 subpath-точки
входа, не зависящие от Inertia и ядра панели:

- `@assurrussa/flint-react-components/ui` (или `vue`): 27 UI-примитивов и
  компонентов раскладки (`Alert`, `Badge`, `Button`, `Card`, `Chart`, `Checkbox`,
  `ChoicePicker`, `Columns`, `DescriptionList`, `Drawer`, `DropdownMenu`,
  `EmptyState`, `FormField`, `Icon`, `IconButton`, `Input`, `MetricCard`,
  `Modal`, `Panel`, `Popover`, `Rating`, `Select`, `Skeleton`, `Stack`, `Tabs`,
  `Tooltip`, `TreePicker`), открытые SVG-иконки (`registerIcons`) и автономные
  хелперы `notify` (с поддержкой кнопки **Undo**) / `confirmAction`.
- В основных SDK `@assurrussa/flint-{react,vue}` дополнительно доступны
  `FieldRenderer`, богатые редакторы (`MarkdownEditor`, `CodeEditor`,
  `ColorField`, `TagsField`, `KeyValueField`, `JSONRepeaterField`),
  Top-Layer меню `Popover`/`DropdownMenu`/`RowActions` без обрезки внутри
  таблиц и регистрация команд палитры `Cmd/Ctrl+K` через `registerSearchCommands`.
- `@assurrussa/flint-react-components/datagrid` (или `vue`): презентационный рендерер
  `DataGrid` со стилями и элементами управления; сортировку, фильтрацию,
  пагинацию и авторизацию обеспечивает хост-приложение.
- `@assurrussa/flint-react-components/form` (или `vue`): контролируемая `Form`,
  `FormField`, `SelectionForm`.
- Корневой экспорт `.` — все компоненты и типы вместе.

```tsx
import { Button, Badge, Panel } from '@assurrussa/flint-react-components/ui'
import { DataGrid } from '@assurrussa/flint-react-components/datagrid'
import { Form } from '@assurrussa/flint-react-components/form'
```

```vue
<script setup lang="ts">
import { Button, Badge, Panel } from '@assurrussa/flint-vue-components/ui'
import { DataGrid } from '@assurrussa/flint-vue-components/datagrid'
import { Form } from '@assurrussa/flint-vue-components/form'
</script>
```

## Совместимость с Tailwind CSS v4

Стили Flint используют явный порядок CSS Cascade Layers:

```css
@layer theme, base, datagrid, flint.tokens, flint.base, flint.layout, flint.components, flint.utilities, components, utilities;
```

Благодаря этому Tailwind Preflight (`@layer base`) не ломает отступы и границы
компонентов Flint, а ваши утилитарные классы Tailwind (`@layer utilities`)
переопределяют стили Flint без `!important`. Достаточно импортировать
`@import "tailwindcss";` вместе со стилями Flint.

## Обновление SDK

При обновлении версии Flint в `go.mod` синхронизируйте npm-пакет на том же
канале (для предрелизного кандидата `1.0.0-rc.3` используется dist-tag `next`;
`@latest` зарезервирован для стабильного `v1.0.0`):

```sh
go run . flint:upgrade --apply
cd flint-ui/react
npm install @assurrussa/flint-react@1.0.0-rc.3
npm run typecheck:extensions
npm run build
```

Для Vue укажите `flint-ui/vue` и `@assurrussa/flint-vue@1.0.0-rc.3`.

Полный перечень экспортов доступен в справочниках
[React SDK](../../reference/sdk/react.md) и [Vue SDK](../../reference/sdk/vue.md),
подробный гид по примитивам и кастомным ячейкам — в
[UI-компонентах и ячейках](ui-components.md), а интерактивные примеры — в
[галерее компонентов](../component-gallery.md).
