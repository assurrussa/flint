# Обновление Flint

Инструкция описывает обновление приложения до Flint `v1.0.0` и Laravel Go `v0.5.0`.
Перед обновлением сделайте резервную копию базы данных и зафиксируйте текущие
версии зависимостей.

## 1. Зафиксируйте текущее состояние

```sh
go list -m github.com/assurrussa/flint go.laravel.com
go run . flint:doctor --json
go run . flint:upgrade --json
```

## 2. Обновите Go-модули

Обновляйте ядро `flint` и модуль предсобранных ассетов `flint-assets` синхронно:

```sh
go get github.com/assurrussa/flint@v1.0.0
go get github.com/assurrussa/flint-assets@v1.0.0
```

Если вы используете опциональные адаптеры (`gouploads`, `mediaresizer`, `mcp`,
`analytics`, `authhub`, `notifyhub`, `oidc`, `locks`), обновите их до
соответствующего тега `v0.1.0`:

```sh
go mod tidy
go mod verify
```

### Основные изменения Go API в v1.0.0

- **Laravel Go v0.5.0:** поддержка `go.laravel.com/lang` (`lang/*.json`) и
  адаптеров AI SDK (`ai.LaravelAgent`, `ai.LaravelPrompt`).
- **Единый `flint.Resource[T]`, корневые алиасы и разделение MCP:** опции модели
  задаются прямо в `flint.Resource[T]`; базовые типы (`flint.ResourceOperation`,
  `flint.OpList`..`flint.OpForceDelete`, `flint.AllRows`, `flint.ErrForbidden`,
  `flint.Presentation`, `flint.Choice`, `flint.Badge`) реэкспортированы в корень
  `flint`. Пакет `github.com/assurrussa/flint/mcp` содержит публичные проекции и
  контракты, а `github.com/assurrussa/flint/integrations/mcp` — опциональный
  stdio/Remote OAuth 2.1 сервер.
- **Вынесенные ассеты:** внешние потребители встроенного UI передают
  `ClientFS: flintreact.FS()` или `flintvue.FS()` из
  `github.com/assurrussa/flint-assets/{react,vue}`.
- **Вынесенные интеграции:** `authhub`, `notifyhub`, `oidc` и `locks`
  импортируются из `github.com/assurrussa/flint/integrations/<name>`.
- **Именованные поля структур:** используйте литералы с именованными полями для `flint.Config`,
  `flint.Resource[T]`, `flint.ModelOptions[T]`, `flint.Grid`, `flint.GridAction`,
  `flint.IndependentAuthConfig`, `resource.Mutation`, `resource.GridPresentation`
  и `resource.GridFilterLinks`.

## 3. Обновите кастомный React или Vue клиент

Если вы используете только `flint-assets`, этот шаг можно пропустить.

Для собственного клиентского каталога примените автоматическую миграцию с
устаревшего `file:flint-sdk.tgz` на npm-пакеты и пересоберите бандл:

```sh
go run . flint:upgrade --apply
cd flint-ui/react
npm install @assurrussa/flint-react@latest
npm run typecheck:extensions
npm run build
```

Для Vue укажите `flint-ui/vue` и `@assurrussa/flint-vue@latest`. Новые
клиентские каталоги поддерживают `npm run dev` (Vite HMR в `APP_ENV=local`) и
автообнаружение директорий `pagesDir`, `fieldsDir`, `cellsDir` и `widgetsDir`.

## 4. Примените миграции и проверьте деплой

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
