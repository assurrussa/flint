# Маршрутизация

Все маршруты внутри модулей Flint объявляются относительно `Config.BasePath`
(по умолчанию `/admin`). Маршруты публичного сайта и внешних API продолжают
регистрироваться напрямую в роутере Laravel Go.

## Объявление маршрутов

Используйте конструкторы `flint.Get`, `flint.Post`, `flint.Put`, `flint.Patch`,
`flint.Delete`, а также специализированные хелперы для встроенных экранов:

- `flint.GetGrid(path, handler)` — GET-страница встроенного `DataGrid` (`flint.GridPage`).
- `flint.GetForm(path, handler)` — GET-страница встроенной формы (`flint.FormPage`).
- `flint.Inertia(path, component)` — статическая кастомная Inertia-страница без дополнительного обработчика.

```go
routes := flint.Prefix("/orders",
    flint.GetGrid("/", listOrders).
        Name("office.orders.index").
        Menu("orders", "Заказы").
        KeepQuery("status", "sort"),
    flint.Get("/{id}", showOrder).
        Name("office.orders.show").
        Renders("App/OrderShow").
        Child("orders", "orders.show", "Карточка заказа"),
    flint.Post("/{id}/approve", approveOrder).API(),
).Policy(canViewOrders)
```

## Группировка и кумулятивные проверки

`flint.Prefix(prefix, routes...)` возвращает копию среза `flint.Routes`, поэтому
базовый набор маршрутов можно безопасно переиспользовать:

- `.Policy(check)` на группе выполняется **перед** локальной политикой каждого
  маршрута. Отказ на любом шаге возвращает 403.
- `.Can("orders.view")` на группе и `.Can("orders.approve")` на конкретном
  маршруте **суммируются** — пользователь должен обладать обоими разрешениями.
- `.WithMiddleware(guards...)` добавляет стандартные middleware Laravel Go
  после middleware модуля. Если в проекте включён read-only
  [предпросмотр роли](access.md#предпросмотр-роли-role-preview), безопасные для
  чтения GET-middleware необходимо явно пометить `flint.AllowInPreview(guard)`.

## Внутренние API-маршруты (`.API()`)

Пометка `.API()` отключает сборку Inertia-документа, навигации и общих пропсов
панели, но сохраняет допуск в панель, политики, права, middleware и проверку
CSRF. Используйте `.API()` для JSON-маршрутов, скачивания файлов и
autocomplete-поиска внутри админки.

## Именованные маршруты и генерация URL

Задавайте прикладные имена маршрутов через `.Name(...)` (префикс `flint.`
зарезервирован за ядром):

- Внутри панели стройте ссылки через `flint.PanelURL(r, "/orders")` или
  `flint.To(r, "office.orders.show", "id", id)`.
- Для мутаций (формы, POST/PATCH/DELETE-действия) используйте
  `flint.PanelMutationURL(r, "/orders/42/approve")` — в режиме read-only
  предпросмотра роли эта функция вернёт пустую строку и корректно скроет
  недоступную мутацию.
- `.KeepQuery("status", "sort")` сохраняет выбранные параметры списка при
  переходе на дочернюю страницу через `flint.To` и при возврате назад по
  хлебным крошкам.
