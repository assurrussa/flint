# Кастомные страницы, поля, виджеты и Vite HMR

Когда встроенных экранов (Info, Grid, Form, CRUD) недостаточно, вы можете
добавить собственные React или Vue страницы, редакторы полей и виджеты дашборда
— сохраняя общую оболочку, навигацию, права доступа и хлебные крошки Flint.

## 1. Инициализация клиентского каталога

Создайте готовый клиентский каталог с настроенным `vite.config.ts` и `tsconfig.json`:

```sh
go run . flint:install --client=react --ui
cd flint-ui/react
npm install
npm run dev
```

Для Vue замените `react` на `vue`. В `flint.Config` укажите:

- Для локальной разработки (`APP_ENV=local`): `Vite: vite.New("flint-ui/react")` —
  Flint обнаружит `hot`-файл запущенного `npm run dev` и подключит настоящий
  Vite HMR с мгновенным обновлением React/Vue компонентов (даже если `dist/`
  ещё не собирался).
- Для продакшена: `ClientFS: os.DirFS("flint-ui/react/dist")` (или `embed.FS`).
  В продакшене HMR полностью отключён, и сервер проверяет SHA-256 целостность
  всех ассетов по `flint-manifest.json`.

## 2. Автоматическое обнаружение страниц, полей, ячеек и виджетов

Плагин `flintBuild` в `vite.config.ts` автоматически находит компоненты по
каталогам и перезагружает виртуальные модули при добавлении новых файлов в `dev`:

```ts
import { defineConfig } from 'vite'
import { flintBuild } from '@assurrussa/flint-react/build'

export default defineConfig(() => flintBuild('react', {
  pagesDir: './pages',     // pages/Analytics.tsx -> "Analytics"
  fieldsDir: './fields',   // fields/StockCodeField.tsx -> "app.field.stock-code"
  widgetsDir: './widgets', // widgets/RevenueWidget.tsx -> "app.widget.revenue"
  cellsDir: './cells',     // cells/StatusCell.tsx -> "app.cell.status"
}))
```

Для Vue замените `'react'` на `'vue'` и импортируйте `flintBuild` из
`@assurrussa/flint-vue/build`. Поддерживаются и явные карты (`pages`, `fields`,
`cells`, `slots`) для нестандартных идентификаторов и путей.

## 3. Генерация через Artisan CLI

Команды CLI создают одновременно Go-регистрацию и React/Vue-компонент:

```sh
go run . flint:make:page Analytics --auth=host --client=both
go run . flint:make:field StockCode --client=both
go run . flint:make:cell StatusBadge --client=both
go run . flint:make:widget Revenue --auth=rbac --client=both
```

## 4. Go-объявление кастомной страницы (`Page` и `PageWith`)

Используйте `flint.PageWith[T]` для строго типизированного загрузчика данных
(или `flint.Page` с `Load: func(*web.Request) (any, error)`):

```go
type AnalyticsData struct {
    Daily      []int  `json:"daily"`
    MetricsURL string `json:"metricsUrl"`
}

func AnalyticsPage(authorize func(*web.Request) error) flint.Module {
    return flint.PageWith(flint.PageOptions{
        ID:        "app.analytics",
        Path:      "/analytics",
        Component: "Analytics",
        Title:     "Аналитика",
        Icon:      "dashboard",
        Authorize: authorize,
    }, func(r *web.Request) (AnalyticsData, error) {
        return AnalyticsData{
            Daily:      loadVisits(r.Context()),
            MetricsURL: flint.PanelURL(r, "/analytics/metrics"),
        }, nil
    })
}
```

### Компонент страницы в React и Vue

Ниже приведены компилируемые примеры из `testdata/first-login/analytics/`.
Для раскладки и богатых контролов используйте `Columns`, `Stack`,
`DescriptionList`, `Card`, `FieldRenderer`, `panelRequest`, `notify` (с кнопкой
**Undo**) и `registerSearchCommands` для добавления команд в палитру `Cmd/Ctrl+K`.

**React (`pages/Analytics.tsx`):**

<!-- source: testdata/first-login/analytics/Analytics.tsx -->
```tsx
import type { PageProps } from '@assurrussa/flint-react'

type Counts = { daily: number[], metricsUrl: string }

export default function Analytics({ page, data }: PageProps<Counts>) {
  return <>
    <h1>{page.title}</h1>
    <ol aria-label="Daily visits">
      {data.daily.map((count, day) => <li key={day}>{count}</li>)}
    </ol>
  </>
}
```

**Vue (`pages/Analytics.vue`):**

<!-- source: testdata/first-login/analytics/Analytics.vue -->
```vue
<script setup lang="ts">
import type { PageProps } from '@assurrussa/flint-vue'

type Counts = { daily: number[], metricsUrl: string }
defineProps<PageProps<Counts>>()
</script>

<template>
  <h1>{{ page.title }}</h1>
  <ol aria-label="Daily visits">
    <li v-for="(count, day) in data.daily" :key="day">{{ count }}</li>
  </ol>
</template>
```

Страница с `Title` попадает в боковое меню автоматически; чтобы скрыть её из
навигации (например, детальную страницу), задайте `Hidden: true` и `Parent`.
Для передачи данных в слоты интерфейса (`flint.SlotDashboardBefore`,
`flint.SlotDashboardAfter`, `flint.SlotResourceFormAside` и др.) используйте
`flint.ShareSlot` в поле `Module.Share`.

## 5. Проверка перед продакшеном

```sh
npm run typecheck:extensions
npm run build
```

Затем выполните `go run . flint:doctor --strict --json`, чтобы убедиться, что
все зарегистрированные страницы и возможности присутствуют в собранном манифесте.
