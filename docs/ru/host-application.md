# Существующий сайт на Laravel Go

Flint проектировался в первую очередь для встраивания в живое приложение на
Laravel Go. Сайт сохраняет свои маршруты, контроллеры, вход, сессии,
валидацию и жизненный цикл `laravel.Options`.

## Подключение оболочки `flint.Shell()`

Установите модули из раздела [Установка](installation.md), сохраните свой
механизм сессионной аутентификации и зарегистрируйте панель с политикой допуска сотрудников:

<!-- source: testdata/docs/guides/guides.go | func HostPanel -->
```go
func HostPanel(clientFS fs.FS, admit func(context.Context, flint.Principal) error, modules ...flint.Module) *flint.Panel {
    return flint.New(flint.Config{
        Client:    flint.React,
        ClientFS:  clientFS,
        BasePath:  "/office",
        LoginURL:  "/staff/sign-in",
        Authorize: admit,
    }, flint.Shell(modules...)...)
}
```

Передайте функции файловую систему клиента, политику допуска и модули сайта.

```go
panel := HostPanel(flintreact.FS(), policies.PanelPrincipal, reports.Module())
return panel.Run(bootstrap.Options())
```

Что происходит на каждом запросе под `/office`:

1. **Гость** без сессии получает редирект на `LoginURL` (`/staff/sign-in`).
   Смена `BasePath` не меняет маршрут входа сайта. После успешного входа можно
   перенаправить сотрудника на `panel.URL("/")`.
2. **Обычный пользователь сайта** (например, клиент интернет-магазина), для
   которого `Authorize(ctx, principal)` вернул `resource.ErrForbidden`,
   получает HTTP 403.
3. **Подтверждённый сотрудник** попадает в панель и видит только разрешённые
   разделы, виджеты и маршруты.

`flint.Shell()` не создаёт таблиц в БД и включает только базовую оболочку
(дашборд, сайдбар, хлебные крошки, поиск по навигации). Чтобы добавить CRUD по
моделям, подключите `flint.CRUD(...)` или начните с `flint.StandardModules()`.

![Дашборд минимального хост-приложения](../host-dashboard-react.png)

## Объявление модуля раздела в одном месте

Обычные обработчики Laravel Go подключаются через `flint.Module`:

```go
func Module() flint.Module {
    const id = "reports.sales"
    return flint.Module{
        ID: id,
        Navigation: []flint.Navigation{
            flint.MenuGroup("reports", "Отчёты"),
        },
        Routes: flint.Prefix("/sales",
            flint.Get("/", index).Name("office.sales").Renders(flint.InfoPage).
                Menu(id, "Продажи").Under("reports").Icon("document"),
            flint.Get("/{id}/totals", totals).API(),
        ).Policy(viewSales),
        Widgets: []flint.DashboardWidget{
            dashboard.Actions("shortcuts", "Быстрые ссылки").Items(
                dashboard.Link(id, "Продажи"),
            ),
        },
    }
}

func index(r *web.Request) *web.Response {
    return flint.Info(r, "", "Выберите период отчёта.")
}
```

Ключевые свойства такой декларации:

- `Policy(viewSales)` одновременно защищает прямой URL, скрывает пункт меню и
  группу `reports` (если внутри не осталось видимых пунктов), убирает ссылку из
  поиска и виджета на дашборде.
- `Name("office.sales")` регистрирует обычный именованный маршрут Laravel Go —
  из кода основного сайта можно ссылаться на него через `urls.Route(r, "office.sales")`.
- `API()` отдаёт чистый ответ обработчика (JSON, файл) без обёртки Inertia, но с
  полным сохранением допуска, политик, middleware и CSRF.

## Сохранение собственного `laravel.Run`

Если хост сам управляет `laravel.Run(options)`, просто добавьте панель в список
пакетов:

```go
options := bootstrap.Options()
options.Packages = append(options.Packages, panel)
laravel.Run(options)
```

Если включены фоновые сервисы панели (`flint.Access`, почтовая очередь
независимого входа или SSO), предпочтительнее `panel.Run(options)` либо вызов
`panel.RunServerRuntime` поверх `app.Serve` ([подробнее о жизненном цикле](modules-and-slots.md#жизненный-цикл-и-panelrun)).

## Кэширование проверок в рамках запроса

Чтобы политика списков не опрашивала БД на каждую строку, используйте
`laravel.OnceFor(loadStaff)` по паре `(principal.Namespace, principal.Subject)`:
справочник загрузится один раз на HTTP-запрос, а проверка доступа по каждой
записи останется независимой.

## Когда добавлять роли (`flint.Access`)

На старте достаточно собственной политики `Authorize` и `.Policy(...)`. Когда
появится потребность управлять ролями и правами прямо из интерфейса админки,
подключите [модуль ролей и прав](access.md) и переведите маршруты на `.Can("sales.view")`.
