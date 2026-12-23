# Фоновые операции и центр уведомлений

Тяжёлые выгрузки CSV/XLSX и массовый импорт в Flint выполняются через штатные
очереди Laravel Go (`go.laravel.com/queue`), а результаты и системные события
доставляются сотруднику через личный центр уведомлений (`NotificationCenter`)
и персональные настройки каналов (`NotificationPreferences`).

## Подключение фоновых операций (`BackgroundOperations`)

Модуль `flint.BackgroundOperations(...)` добавляет экран **Мои операции**,
хранит историю задач, файлы выгрузок на приватном диске и повторно проверяет
права сотрудника перед запуском воркера и перед каждым скачиванием файла:

```go
ops := flint.BackgroundOperations(flint.OperationsConfig{
    Disk:  "private",
    Queue: "flint-operations",
})

panel := flint.New(flint.Config{
    ClientFS:  flintreact.FS(),
    LoginURL:  "/staff/sign-in",
    Authorize: authorizeStaff,
}, flint.Shell(ops, flint.NotificationCenter())...)
```

- Запускайте воркер очередью Laravel Go из того же бинарника:
  `go run . queue:work --queue=flint-operations`.
- Воркер не наследует HTTP-сессию браузера: перед выполнением он
  восстанавливает владельца операции, повторно проверяет актуальные права в
  основной БД и при отзыве доступа завершает задачу со статусом
  `flint.OperationFailed` (`code = "forbidden"`).
- Поставить экспорт в очередь программно можно через
  `panel.Operations().QueueExport(ctx, "orders", flint.QueueExportRequest{...})`.

## Центр уведомлений (`flint.NotificationCenter`)

`NotificationCenter` добавляет колокольчик в шапке панели с личным списком
событий, отметками о прочтении и безопасными переходами по ссылкам.
Отправлять уведомления из бизнес-логики хоста удобно через `panel.Inbox().Notify`
(внутри текущей транзакции БД) или `panel.Inbox().Queue` (через очередь).

Компилируемый пример из `testdata/docs/office/notifications.go`:

<!-- source: testdata/docs/office/notifications.go | func ExportReady -->
```go
func ExportReady(ctx context.Context, panel *flint.Panel, recipient flint.Principal, exportID string) error {
    return panel.Inbox().Notify(flint.WithPrincipal(ctx, recipient), flint.InboxMessage{
        IdempotencyKey: "posts.export." + exportID,
        Kind:           "posts.export.ready",
        Title:          "Post export ready",
        Message:        "Open your exports to download the file.",
    })
}
```

- `IdempotencyKey` защищает от дубликатов при повторной доставке задачи из очереди.
- На клиенте вызовите `refreshNotificationCenter()` после завершения собственной
  операции, чтобы сразу обновить счётчик непрочитанных без перезагрузки страницы.

## Персональные каналы (`flint.NotificationPreferences`)

Чтобы сотрудник сам выбирал канал доставки для каждого типа событий
(например, `flint.NotificationInbox`, `flint.NotificationMail`,
`flint.NotificationTelegram` или отключение через `flint.NotificationOff` для
необязательных событий), подключите `flint.NotificationPreferences(...)`.
Проверенные контакты передаются сервером через функцию `VerifiedContacts` и
никогда не вводятся напрямую через форму настроек.

Подробные сценарии перезапуска воркера и отзыва прав — в
[Background operations (EN)](../background-operations.md) и
[Notification center (EN)](../notification-center.md).
