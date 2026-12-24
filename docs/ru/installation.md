# Установка и быстрый старт

Руководство рассчитано на предрелизный кандидат Flint `v1.0.0-rc.3`, Go `1.27.5` и
Laravel Go `v0.5.0` (более ранний опубликованный тег — `v1.0.0-rc.1` для
Laravel Go `v0.4.0`). Выберите подходящий сценарий старта:

| Компонент | Проверенная версия |
| --- | --- |
| Go | `1.27.5` |
| Laravel Go (`go.laravel.com`) | `v0.5.0` |
| Node.js (для кастомного клиента) | `24` |
| Vite (для кастомного клиента) | `8` (`^8.0.0`) |

| Задача | Что потребуется |
| --- | --- |
| [Новый проект за 5 минут (SQLite)](#новый-проект-без-логина-на-сайте) | Git и Go (без Node.js и без внешнего PostgreSQL) |
| [Встроить в существующий сайт](#существующий-сайт-с-политикой-сотрудников) | Текущая сессия Laravel, страница входа и политика допуска |
| [Посмотреть панель локально](#локальный-предпросмотр-из-репозитория) | Git, Go, Node.js 24 и Make |

React используется по умолчанию; переключение на Vue не меняет Go-код ресурсов
и страниц. Предсобранные клиенты React 19 и Vue 3.5 поставляются отдельным
Go-модулем `github.com/assurrussa/flint-assets` без внешних зависимостей, поэтому
для Go-only проектов сборка фронтенда не требуется.

## Локальный предпросмотр из репозитория

Чтобы быстро оценить интерфейс без интеграции в свой проект:

```sh
git clone https://github.com/assurrussa/flint.git
cd flint
make deps ui-build
make minimal-vue
```

После публикации тега `v1.0.0-rc.3` можно добавить `--branch v1.0.0-rc.3` в
`git clone`. Для React выполните `make minimal-react`. В консоли появятся
локальный адрес и
временный пароль. Полный демо-проект с ролями, каталогом, очередями и загрузками
описан в [examples/starter](../../examples/starter/README.md#run-the-example).

### Как проверить изменения в исходниках

В корне репозитория Flint запускайте `make check-fast` во время разработки.
Перед отправкой изменений выполните `make check`. Он проверяет SQLite и
оба клиента, React и Vue, в Chromium. Для изменений кода CI запускает
быстрые тесты. От изменённых файлов зависит, нужны ли сборка и тесты
скриптов. Перед выпуском сопровождающий запускает `make verify-release`
локально для полной проверки баз данных, браузерных сценариев и установки.
Подробнее см. [проверки Starter](../../examples/starter/README.md#check-a-starter-change)
и [правила CI](../../CONTRIBUTING.md#what-ci-checks).

## Новый проект без логина на сайте

За пять минут вы запустите панель с независимым входом на локальной базе SQLite.
В примере используются Go 1.27.5 и шаблон Laravel Go `v0.5.0`.

```sh
git clone --branch v0.5.0 --depth 1 https://github.com/laravel/go.git shop
cd shop
cp .env.example .env
```

Пропишите SQLite и драйвер сессий в `.env`:

```dotenv
APP_URL=http://127.0.0.1:8000
DATABASE_URL=sqlite:./database/shop.sqlite
SESSION_DRIVER=database
```

Зарегистрируйте `sqlite.Driver` в `bootstrap/app.go` (шаблон `laravel/go` по
умолчанию подключает только PostgreSQL):

```go
package bootstrap

import (
    "go.laravel.com/db"
    "go.laravel.com/db/postgres"
    "go.laravel.com/db/sqlite"
)
// В Options(): Drivers: []db.Driver{sqlite.Driver, postgres.Driver},
```

После подключения драйвера SQLite выполните `go mod tidy`, чтобы загрузить
его зависимости. Затем один раз сгенерируйте ключ приложения.

```sh
go mod tidy
go run . key:generate
```

Установите модули Flint и `flint-assets` в каталоге проекта.

```sh
go get github.com/assurrussa/flint@v1.0.0-rc.3
go get github.com/assurrussa/flint-assets@v1.0.0-rc.3
go list -m github.com/assurrussa/flint go.laravel.com
```

Ожидаемые версии: `github.com/assurrussa/flint v1.0.0-rc.3` и
`go.laravel.com v0.5.0`. `v1.0.0-rc.3` — целевой предрелизный кандидат (в
отличие от уже опубликованного тега `v1.0.0-rc.1` для Laravel Go `v0.4.0`, где
ещё не было модуля `flint-assets`; до публикации тега используйте локальный
checkout или прокси). Опциональные адаптеры (GoUploads, MediaResizer, MCP,
Analytics, AuthHub, OIDC, NotifyHub, Locks) устанавливаются отдельно на теге
`v0.1.0-rc.3` ([подробнее об интеграциях](integrations.md)).

### Регистрация панели с независимым входом

Создать стартовый файл `internal/panel/panel.go` можно ещё до подключения Flint
в `main.go` с помощью автономного CLI:

```sh
go run github.com/assurrussa/flint/cmd/flint install --client=react --auth=independent
```

Или подключите предсобранный клиент `flintreact.FS()` (или `flintvue.FS()`)
напрямую в `main.go`:

<!-- source: testdata/first-login/main.go | package main -->
```go
package main

import (
    "log"
    "os"

    "app/bootstrap"

    "github.com/assurrussa/flint"
    "github.com/assurrussa/flint/adminauth"
    flintreact "github.com/assurrussa/flint-assets/react"
    flintvue "github.com/assurrussa/flint-assets/vue"
)

func main() {
    client := flint.Client(os.Getenv("FLINT_CLIENT"))
    assets := flintreact.FS()
    if client == flint.Vue {
        assets = flintvue.FS()
    }
    panel := flint.New(flint.Config{
        Client:   client,
        ClientFS: assets,
        BasePath: os.Getenv("FLINT_BASE_PATH"),
    }, adminauth.Module(), flint.Dashboard())
    if err := panel.Run(bootstrap.Options()); err != nil {
        log.Fatal(err)
    }
}
```

Выполните миграции, создайте первого владельца и запустите сервер:

```sh
mkdir -p database
go mod tidy
go run . migrate
go run . flint:admin:create owner@example.test
SERVER_HOST=127.0.0.1 go run . serve
```

Откройте `http://127.0.0.1:8000/admin` и войдите на `/admin/login`. Первый
созданный администратор автоматически получает права владельца
([подробнее о независимом входе](admin-auth.md)).

Пример выше поддерживает оба клиента. Чтобы переключиться на Vue и изменить
префикс, остановите сервер и запустите его с новыми параметрами.

```sh
FLINT_CLIENT=vue FLINT_BASE_PATH=/office SERVER_HOST=127.0.0.1 go run . serve
```

Форма входа автоматически переместится на `/office/login`.

## Существующий сайт с политикой сотрудников

Если у сайта уже есть собственная форма входа и сессия Laravel Go, не
подключайте `adminauth.Module()`. Передайте в `flint.Config` маршрут входа
сайта (`LoginURL`) и политику допуска (`Authorize`):

```go
panel := flint.New(flint.Config{
    Client:    flint.React,
    ClientFS:  flintreact.FS(),
    BasePath:  "/admin",
    LoginURL:  "/staff/sign-in",
    Authorize: authorizeStaff,
}, flint.Shell()...)
if err := panel.Run(bootstrap.Options()); err != nil {
    log.Fatal(err)
}
```

`flint.Shell()` добавляет дашборд, боковое меню, хлебные крошки и глобальный
поиск без создания новых таблиц в БД. Подробнее — в разделе
[Существующий сайт на Laravel Go](host-application.md).

## Кастомный фронтенд и Vite HMR

Когда проекту нужны собственные React/Vue страницы, поля или виджеты, создайте
клиентский каталог одной командой:

```sh
go run github.com/assurrussa/flint/cmd/flint install --client=react --ui
cd flint-ui/react
npm install
npm run dev
```

Для Vue передайте `--client=vue` (после подключения Flint та же команда доступна
через `go run . flint:install --client=vue --ui`). В режиме `APP_ENV=local`
передайте в `flint.Config` поле `Vite: vite.New("flint-ui/react")` — Flint
автоматически подхватит активный Vite dev-сервер с HMR без предварительной
сборки `dist/`. Перед деплоем выполните:

```sh
npm run typecheck:extensions
npm run build
```

Передайте собранный `dist/` в `Config.ClientFS` (через `os.DirFS` или
`embed.FS`) и проверьте готовность к продакшену:

```sh
go run . migrate
go run . flint:doctor --strict --json
```

## Диагностика частых проблем

| Симптом | Причина | Решение |
| --- | --- | --- |
| `no client assets configured` при старте | Не передан `Config.ClientFS` вне исходников Flint | Подключите `flintreact.FS()` / `flintvue.FS()` или `os.DirFS("flint-ui/react/dist")`. |
| Редирект на несуществующий `/login` | Не указан `Config.LoginURL` | Задайте маршрут входа вашего сайта в `LoginURL`. |
| Авторизованный пользователь видит 403 | Политика `Authorize` отклонила `flint.Principal` | Проверьте `Namespace`, `Subject` и проверку роли сотрудника в политике хоста. |
| `flint:admin:create is unavailable` | Включён режим логина хоста | Войдите через сайт или подключите `adminauth.Module()` и прогоните миграции. |
| Ошибка старта с кастомным клиентом | В `flint-manifest.json` нет нужной страницы или редактора | Обновите `@assurrussa/flint-{react,vue}@1.0.0-rc.3` (`@next` для предрелизов) и пересоберите `dist/`. |
