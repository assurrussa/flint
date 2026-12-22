# Первая страница на Go

В этом примере добавим раздел **Поддержка** в боковое меню с хлебными крошками
и текстом от сервера. Весь код пишется на Go и сразу работает в React и Vue без
сборки фронтенда.

## 1. Объявите модуль со страницей

Создайте `support.go` рядом с `main.go`:

```go
package main

import (
    "go.laravel.com/web"

    "github.com/assurrussa/flint"
)

func support() flint.Module {
    return flint.Module{
        ID: "office.support",
        Routes: flint.Routes{
            flint.Get("/support", help).
                Renders(flint.InfoPage).
                Menu("support", "Поддержка").
                Icon("document"),
        },
    }
}

func help(r *web.Request) *web.Response {
    return flint.Info(r, "", "По вопросам доступа обращайтесь в службу поддержки.")
}
```

Разбор цепочки:

- `flint.Get("/support", help)` регистрирует GET-маршрут относительно `BasePath`.
- `Renders(flint.InfoPage)` сообщает клиенту, какой встроенный Inertia-экран
  нужен, и проверяет его наличие на старте.
- `Menu("support", "Поддержка")` добавляет пункт в сайдбар и задаёт заголовок.
- Пустой заголовок в `flint.Info(r, "", ...)` автоматически переиспользует
  название пункта меню.

## 2. Подключите модуль в `flint.Shell`

В режиме существующего сайта:

```go
panel := flint.New(flint.Config{
    Client:    flint.React,
    ClientFS:  flintreact.FS(),
    LoginURL:  "/staff/sign-in",
    Authorize: authorizeStaff,
}, flint.Shell(support())...)
if err := panel.Run(bootstrap.Options()); err != nil {
    log.Fatal(err)
}
```

В режиме независимого входа передайте оба модуля в `flint.Shell`:

```go
modules := flint.Shell(flint.IndependentAuth(), support())
panel := flint.New(cfg, modules...)
```

## 3. Проверьте результат

Запустите `go run . serve` и откройте `/admin/support`:

1. Гость перенаправляется на вход.
2. Обычный пользователь сайта (в режиме хоста) получает 403.
3. Сотрудник видит пункт **Поддержка** в сайдбаре, хлебные крошки и текст
   страницы в общем layout панели.
4. Если убрать `support()` из `flint.Shell(...)` и перезапустить сервер,
   маршрут, пункт меню и результат поиска исчезнут синхронно.

Дальше переходите к [маршрутизации и группам](routing.md),
[автономным таблицам DataGrid](grids.md), [формам без CRUD](forms.md) или
[model-backed ресурсам](resources.md).
