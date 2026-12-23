# Мониторинг, журнал аудита, SQL Inspector и метрики

Flint предоставляет набор встроенных read-only модулей для эксплуатации и
отладки: мониторинг очередей, журнал Laravel Workflows, аудит событий, SQL
`Inspector` и экспорт метрик Prometheus (`telemetry`). Каждый модуль защищён
отдельным разрешением и не открывает данные обычным пользователям CRUD.

## Мониторинг очередей (`flint.QueueMonitor`)

Отображает глубину и состояние явно перечисленных очередей Laravel Go (а также
опциональных кастомных источников `flint.QueueSnapshotSource`), не регистрируя
собственных воркеров и не изменяя задания:

```go
queues := flint.QueueMonitor(flint.QueueMonitorOptions{
    Targets: []flint.QueueMonitorTarget{
        {Connection: "default", Queue: "default", Label: "Основная очередь"},
        {Connection: "default", Queue: "flint-operations", Label: "Операции панели"},
    },
})
```

Доступ к странице регулируется глобальным правом `flint.QueuesView` (`queues.view`).

## Мониторинг воркфлоу (`flint.WorkflowMonitor`)

Показывает сводки выполнений из нативного журнала Laravel Workflows с
ограниченными агрегатами (никогда не загружает сырые payload-данные для
подсчётов):

```go
wf := flint.WorkflowMonitor(flint.WorkflowMonitorConfig{
    Scenarios: []flint.WorkflowMonitorScenario{
        {Type: "admin.invitation", Label: "Приглашения администраторов"},
    },
})
```

Права доступа разделены на просмотр запусков (`flint.WorkflowsView`) и просмотр
текстов ошибок (`flint.WorkflowsErrorsView`).

## Журнал аудита (`flint.AuditLog` и `flint.AuditLogFrom`)

Подключите `flint.AuditLog()` (или `flint.AuditLogFrom(...)` для переключения
между журналом приложения и отдельными бизнес-БД), чтобы дать сотрудникам с
правом `flint.AuditView` фильтрацию заголовков событий по ресурсу, записи,
каналу и датам UTC. Журнал скрывает недоступные субъекты, не выводит сырые
метаданные и работает через те же политики в Go (`panel.History().AuditEvents`).

## SQL Inspector (`github.com/assurrussa/flint/inspector`)

Пакет `inspector` добавляет диагностическую панель запросов, маршрутов и
таймингов для локальной разработки и контролируемой отладки:

- Режимы работы: `inspector.Off`, `inspector.Basic`, `inspector.Detailed`,
  `inspector.Debug`.
- Встроенная привязка к текущей странице (flash-данные не утекают между
  разными вкладками) и строгий допуск через `inspector.Access`.

## Метрики Prometheus (`github.com/assurrussa/flint/telemetry`)

Подключите `telemetry.New(telemetry.Config{Mode: telemetry.Basic})` (или
`telemetry.Extended`), чтобы собирать тайминги запросов, попадания в кэш и
статистику импорта. Отдавайте метрики на защищённом внутреннем эндпоинте
хоста через `telemetry.WritePrometheus(w, monitor.Snapshot())`.

Дополнительные детали — в [Queue monitor (EN)](../queue-monitor.md),
[Workflow monitor (EN)](../workflow-monitor.md),
[Observability (EN)](../observability.md) и [History and audit log (EN)](../resource-history.md).
