# Обновление Flint

Инструкция описывает обновление приложения до предрелизного кандидата Flint
`v1.0.0-rc.3` и Laravel Go `v0.5.0`. Перед обновлением сделайте резервную копию
базы данных и зафиксируйте текущие версии зависимостей.

> **Граница ручной миграции с `v1.0.0-rc.1` (Laravel Go `v0.4.0`):**
> В RC.1 уже были отдельные модули analytics, gouploads, mcp и mediaresizer.
> К RC.3 в отдельные модули вынесены также authhub, locks, notifyhub и oidc.
> Сделайте резервную копию БД, обновите Laravel Go до `v0.5.0`, подключите
> `flint-assets`, обновите импорты Go и SDK. До открытия трафика выполните
> `go run . flint:doctor --strict --json`.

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
- **Модульная декомпозиция корневого пакета (RC.4):** доменные модули вынесены
  в отдельные подпакеты без циклов импортов: `access` (`Module`, `Config`,
  `Preview`, `Policies`, `ScopeRef`), `adminauth` (`Module`, `Config`,
  `SecurityConfig`, `SSOProvider`), `profile` (`Module`, `StaffModule`,
  `FieldsFromForm`), `operations` (`Module`, `Config`, `Export`, `Import`,
  `ExportFile`), `history` (`AuditModule`, `For`, `AuditSource`), `inbox`
  (`Module`, `Preferences`, `Message`, `Kind`), `monitor` (`Queues`,
  `QueueTarget`, `Workflows`, `ModelFields`), `dashboard` (`Widget`,
  `CountModel`, `SumModel`, `AvgModel`, `TrendCount`, `TrendSum`), `authmail`.
- **Единый `flint.Resource[T]` и разделение MCP:** опции модели
  задаются прямо в `flint.Resource[T]` (без `ModelOptions`). Пакет `github.com/assurrussa/flint/mcp`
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
  `flint.Resource[T]`, `flint.Grid`, `flint.GridAction`,
  `adminauth.Config`, `resource.Mutation`, `resource.GridPresentation`
  и `resource.GridFilterLinks`.

### Вызовы монитора процессов

В RC.3 у `monitor.WorkflowConfig` удалены методы `List`, `Detail` и
`Summary`. Обновите и вызовы с выводом типа результата через `:=`.
Внутренние функции Flint недоступны внешнему Go-приложению.

Для интерфейса оператора зарегистрируйте [`monitor.Workflows(cfg)`](monitoring-and-observability.md)
вместе с Access. Включайте `DefaultJournalSummary` только для встроенного
SQL-журнала без префикса таблиц и без `AllowRun`.

Если данные нужны в Go, используйте методы `List`, `Find` и `Entries`
нативного хранилища Laravel. Сохраните ограничения по сценариям и отдельным
запускам. Не выводите содержимое задач и исходные ошибки.
Прямой замены `Summary` нет. Для кода, который читал `rows[i].Total`,
[пример для приложения](../../testdata/docs/guides/workflow.go) считает
запуски одного сценария за указанный интервал, включая обе границы.
Сначала проверьте право оператора на общую статистику приложения,
затем передайте подключение журнала. Если нужен `AllowRun`, сохраните
это ограничение и отключите сводку.

<!-- source: testdata/docs/guides/workflow.go | func WorkflowTotal -->
```go
func WorkflowTotal(ctx context.Context, cfg monitor.WorkflowConfig, journal *db.DB, name string, from, through time.Time) (int, error) {
    if _, ok := cfg.Scenarios[name]; !ok || !cfg.DefaultJournalSummary || cfg.AllowRun != nil {
        return 0, access.ErrDenied
    }
    q := db.Table("workflow_runs").On(journal.Writer()).
        WhereEq("workflow", name).WhereGe("created_at", from).WhereLe("created_at", through)
    if journal.Dialect() == db.MySQL || journal.Dialect() == db.MariaDB {
        q = q.WhereRaw("cast(workflow as binary) = cast(? as binary)", name)
    }
    return q.Count(ctx)
}
```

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

Список `upgradeFrom` в `testdata/release/versions.json` принимает только
стабильные теги той же основной версии. До первого стабильного выпуска он
остаётся пустым. Локальная матрица по умолчанию начинает с коммита `d8ec20ff`.

После публикации RC.3 загрузите его тег и выполните команду из более поздней
ревизии той же серии. Этот отдельный сценарий использует локальный тег Git
и собирает SDK исходной и целевой версий независимо.

```sh
make test-upgrade-matrix FLINT_TEST_UPGRADE_FROM=v1.0.0-rc.3
```

Исходный RC.3 или более поздний кандидат должен быть предком целевой ревизии.
Целью может быть следующий кандидат той же серии или стабильный `v1.0.0`.
Для цели с тегом версия SDK определяется по тегу. Без тега по умолчанию
используется стабильная версия SDK. Для локального кандидата задайте
`FLINT_CANDIDATE_RC` и `FLINT_SDK_VERSION` **целевой** версии. Перед проверкой
стабильной версии снимите оба переопределения. Этот сценарий не расширяет
гарантии `upgradeFrom` и не проверяет доступность пакетов в реестрах.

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
