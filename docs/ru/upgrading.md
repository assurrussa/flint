# Обновление Flint

Инструкция описывает обновление приложения до предрелизного кандидата Flint
`v1.0.0-rc.3` и Laravel Go `v0.5.0`. Перед обновлением сделайте резервную копию
базы данных и зафиксируйте текущие версии зависимостей.

> **Граница ручной миграции с `v1.0.0-rc.1` (Laravel Go `v0.4.0`):**
> Опубликованный ранее тег `v1.0.0-rc.1` работал на Laravel Go `v0.4.0` и
> предшествовал появлению `flint-assets`, вынесенных модулей `integrations/*`,
> пакета `flint/mcp` и subpath `/controllers`. Переход с `v1.0.0-rc.1`
> выполняется вручную: сделайте резервную копию БД, обновите `go.laravel.com`
> до `v0.5.0`, переведите импорты и литералы на новый API и проверьте
> `flint:doctor --strict --json` до открытия трафика.

## 1. Зафиксируйте текущее состояние

```sh
go list -m github.com/assurrussa/flint go.laravel.com
go run . flint:doctor --json
go run . flint:upgrade --json
```

## 2. Обновите Go-модули

Обновляйте Laravel Go (`v0.5.0`), ядро `flint` и модуль предсобранных ассетов
`flint-assets` синхронно на канале `v1.0.0-rc.3`:

```sh
go get go.laravel.com@v0.5.0
go get github.com/assurrussa/flint@v1.0.0-rc.3
go get github.com/assurrussa/flint-assets@v1.0.0-rc.3
```

Пока тег `v1.0.0-rc.3` не опубликован, используйте локальный checkout или
подготовленный прокси-репозиторий (не используйте преждевременные команды
`@v1.0.0`). Если вы используете опциональные адаптеры (`gouploads`,
`mediaresizer`, `mcp`, `analytics`, `authhub`, `notifyhub`, `oidc`, `locks`),
обновите их до соответствующего тега `v0.1.0-rc.3`:

```sh
go mod tidy
go mod verify
```

### Основные изменения Go API в v1.0.0-rc.3

- **Laravel Go v0.5.0:** поддержка `go.laravel.com/lang` (`lang/*.json`) и
  адаптеров AI SDK (`ai.LaravelAgent`, `ai.LaravelPrompt`).
- **Единый `flint.Resource[T]`, корневые алиасы и разделение MCP:** опции модели
  задаются прямо в `flint.Resource[T]`; базовые типы (`flint.ResourceOperation`,
  `flint.OpList`..`flint.OpForceDelete`, `flint.AllRows`, `flint.ErrForbidden`,
  `flint.Presentation`, `flint.Choice`, `flint.Badge`, `flint.ProfileRole`)
  реэкспортированы в корень `flint`. Пакет `github.com/assurrussa/flint/mcp`
  содержит публичные проекции, контракты и типы `mcp.Developer*`, а
  `github.com/assurrussa/flint/integrations/mcp` (`v0.1.0-rc.3`) — опциональный
  stdio/Remote OAuth 2.1 сервер.
- **Семь подфасадов `*flint.Panel`:** используйте `panel.Records()`,
  `panel.Access()`, `panel.Auth()`, `panel.Operations()`, `panel.Appearance()`,
  `panel.History()` и `panel.Inbox()`.
- **Вынесенные ассеты:** внешние потребители встроенного UI передают
  `ClientFS: flintreact.FS()` или `flintvue.FS()` из
  `github.com/assurrussa/flint-assets/{react,vue}` (либо `os.DirFS(...)` для
  собственной сборки).
- **Вынесенные интеграции:** `authhub`, `notifyhub`, `oidc` и `locks`
  импортируются из `github.com/assurrussa/flint/integrations/<name>`.
- **Именованные поля структур:** используйте литералы с именованными полями для `flint.Config`,
  `flint.Resource[T]`, `flint.ModelOptions[T]`, `flint.Grid`, `flint.GridAction`,
  `flint.IndependentAuthConfig`, `resource.Mutation`, `resource.GridPresentation`
  и `resource.GridFilterLinks`.

## 3. Обновите кастомный React или Vue клиент

Если вы используете только `flint-assets`, этот шаг можно пропустить.

Для собственного клиентского каталога примените автоматическую миграцию с
устаревшего `file:flint-sdk.tgz` на npm-пакеты канала `next` (`1.0.0-rc.3`;
тег `latest` зарезервирован для стабильного `v1.0.0`), перенесите импорты
контроллеров и примитивов записи в subpath `/controllers` и пересоберите бандл:

```tsx
// Перенесено из корня '@assurrussa/flint-react' в '/controllers'
import { createWriteState, type WriteEngine } from '@assurrussa/flint-react/controllers'
```

Если код напрямую импортировал `computeChartGeometry`, `defaultChartValueFormat`
или `ChartGeometry` из корня `@assurrussa/flint-{react,vue}`, перенесите их
импорт в `@assurrussa/flint-react-components/ui` (или `vue-components/ui`).

```sh
go run . flint:upgrade --apply
cd flint-ui/react
npm install @assurrussa/flint-react@1.0.0-rc.3
npm run typecheck:extensions
npm run build
```

Для Vue укажите `flint-ui/vue` и `@assurrussa/flint-vue@1.0.0-rc.3`. Новые
клиентские каталоги поддерживают `npm run dev` (Vite HMR в `APP_ENV=local`) и
автообнаружение директорий `pagesDir`, `fieldsDir`, `cellsDir` и `widgetsDir`.

## 4. Политика матрицы обновлений (`upgradeFrom`)

Контракт `upgradeFrom` в `testdata/release/versions.json` принимает только
стабильные релизные теги того же мажорного ряда и до публикации `v1.0.0`
остаётся пустым (`[]`). Автоматическая матрица обновлений для последующих
кандидатов начинается с **опубликованного** `v1.0.0-rc.3` через явную
передачу `FLINT_TEST_UPGRADE_FROM`:

```sh
make test-upgrade-matrix FLINT_TEST_UPGRADE_FROM=v1.0.0-rc.3
```

Явные запуски с `FLINT_TEST_UPGRADE_FROM` проверяют обновление между RC-версиями
и не заменяют стабильные гарантии `upgradeFrom`, которые появятся начиная с
`v1.0.0`. Локальный перенос базовой ревизии между внутренними коммитами
проверяет только инструменты релиза на новой базе и **не доказывает**
обновление с опубликованного тега `v1.0.0-rc.3`.

## 5. Примените миграции и проверьте деплой

```sh
go run . migrate
go run . flint:doctor --strict --json
```

Перед переключением трафика проверьте:

1. Совпадение `sdkVersion`, `sdkFingerprint`, `contract` и `capabilities` в
   выводе `flint:doctor --json`.
2. Редирект гостя, вход сотрудника, отказ 403 для обычного пользователя,
   разрешённую запись, запрещённую запись и конфликт устаревшей ревизии.
3. Откат: в случае несовместимости откатывайте Go-бинарник, воркер очередей и
   каталог `dist/` целиком вместе. Откат бинарника не отменяет миграции БД —
   при необходимости восстанавливайте БД из резервной копии.
