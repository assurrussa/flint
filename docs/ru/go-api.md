# Программный Go API панели

Все операции панели доступны не только через браузер, но и напрямую из кода
приложения Laravel Go — в фоновых воркерах, консольных командах Artisan,
собственных HTTP-обработчиках и тестах. Каждая операция выполняется через
типизированные под-фасады на `*flint.Panel` с проверкой тех же политик и
ограничений выборки, что действуют в веб-интерфейсе.

## Контекст приложения и личность (`Principal`)

Внутри зарегистрированного приложения Laravel Go панель можно получить из
контекста через `flint.From(ctx)`. Для сокращения числа импортов корень `flint`
реэкспортирует основные типы ресурсов (`flint.ResourceOperation`, `flint.OpList`..`flint.OpForceDelete`,
`flint.AllRows`, `flint.ErrForbidden`, `flint.ErrNotFound`, `flint.ErrInvalidQuery`,
`flint.Presentation`, `flint.FormLayout`, `flint.Choice`, `flint.Badge`,
`flint.SummaryKind`, `flint.TrashedMode`). Перед вызовом любой операции
привяжите подтверждённую личность (`flint.Principal`) к контексту приложения с
помощью `flint.WithPrincipal`:

```go
func productDetail(
    ctx context.Context,
    app *laravel.App,
    panel *flint.Panel,
    principal flint.Principal,
    id string,
) (resource.RecordDetail, error) {
    ctx = flint.WithPrincipal(app.Context(ctx), principal)
    return panel.Records().Read(ctx, "products", id)
}
```

Передавайте `Principal` только из доверенного серверного источника (сессия,
подписанный токен, системный оператор). Конструктор `flint.Principal` сам по
себе не проверяет подлинность пользователя; при отсутствии личности методы
возвращают `flint.ErrUnauthenticated`, а при отказе политики —
`resource.ErrForbidden`.

## Карта под-фасадов `*flint.Panel`

| Под-фасад | Основные методы | Когда использовать |
| --- | --- | --- |
| `panel.Records()` | `List`, `Read`, `Count`, `Create`, `ReadForUpdate`, `Update`, `ApplyImport` | Чтение, создание и обновление записей CRUD-ресурсов с соблюдением `Scope`, `Authorize`, `AuthorizeFields` и ревизий. |
| `panel.Access()` | `Check`, `CanManage`, `Change`, `CreateRole`, `AssignRole` | Проверка разрешений `flint.Access` в обработчиках и программное управление ролями с контролем поколения RCU. |
| `panel.Auth()` | `MailReady`, `ReadySSO`, `RealtimeIdentity`, `ReadRealtimeSession`, `ReportRecovery` | Диагностика почтовой очереди независимой аутентификации, SSO-провайдеров и realtime-сессий. |
| `panel.Operations()` | `QueueExport`, `OpenExport`, `List`, `MarkRead`, `Dismiss` | Постановка фоновых экспортов в очередь, проверка прав при скачивании и управление списком операций сотрудника. |
| `panel.Appearance()` | `Read`, `Save` | Чтение и обновление палитры/оформления проекта с оптимистичной проверкой ревизии (`*appearance.ConflictError`). |
| `panel.History()` | `Read`, `Compare`, `PreviewRestore`, `AuditEvents` | Чтение версий записи, сравнение ревизий, предпросмотр отката и выборка журнала аудита. |
| `panel.Inbox()` | `Notify`, `Queue`, `Contact`, `ResolvePreference` | Доставка личных уведомлений в центр уведомлений (внутри текущей транзакции БД или через очередь Laravel). |

## Чтение и обновление настроек оформления

Под-фасад `panel.Appearance()` использует тот же compare-and-swap сценарий,
что и экран настроек в браузере:

```go
func changePalette(
    ctx context.Context,
    app *laravel.App,
    panel *flint.Panel,
    principal flint.Principal,
    palette string,
) (appearance.Outcome, error) {
    ctx = flint.WithPrincipal(app.Context(ctx), principal)
    project, err := panel.Appearance().Read(ctx)
    if err != nil {
        return appearance.Outcome{}, err
    }
    project.Palette = palette
    return panel.Appearance().Save(ctx, project)
}
```

Если другой администратор успел сохранить настройки раньше, `Save` вернёт
ошибку `*appearance.ConflictError` с актуальным состоянием в `Current`.

## Доставка уведомлений в личный центр (`Inbox`)

Если подключён модуль `flint.NotificationCenter(...)`, привяжите к контексту
**получателя** и вызовите `panel.Inbox().Notify` (синхронно, участвует в
текущей транзакции БД) или `panel.Inbox().Queue` (через очередь Laravel):

```go
func notifyRecipient(ctx context.Context, panel *flint.Panel, recipient flint.Principal) error {
    ctx = flint.WithPrincipal(ctx, recipient)
    return panel.Inbox().Notify(ctx, flint.InboxMessage{
        IdempotencyKey: "export-monthly-orders-2026-12",
        Kind:           "export.ready",
        Title:          "Отчёт готов",
        Message:        "Экспорт заказов за месяц завершён.",
    })
}
```

## Использование в собственных маршрутах

Внутри HTTP-обработчиков панели доступны компактные хелперы для текущего
запроса:

- `flint.PrincipalFrom(ctx)` — извлекает текущего подтверждённого `Principal`.
- `flint.Can(r.Context(), "orders.export")` и `flint.CheckPermission(r.Context(), "orders.export")` —
  проверяют разрешение текущего пользователя.
- `flint.PanelURL(r, "/orders")` и `flint.PanelMutationURL(r, "/orders/1/approve")` —
  формируют корректные ссылки с учётом `BasePath`.
- `flint.EditSections(r, "orders", id, "billing", "delivery")` — загружают
  независимые секции формы ресурса для кастомной страницы.

Полный список всех публичных пакетов и сигнатур доступен в
[английском справочнике Go API](../go-api.md) и
[индексе пакетов](../../reference/packages.md).
