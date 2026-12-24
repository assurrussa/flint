# Мониторинг, журнал аудита, SQL Inspector и метрики

Flint предоставляет набор встроенных read-only модулей для эксплуатации и
отладки: мониторинг очередей, журнал Laravel Workflows, аудит событий, SQL
`Inspector` и экспорт метрик Prometheus (`telemetry`). Каждый модуль защищён
отдельным разрешением и не открывает данные обычным пользователям CRUD.

## Мониторинг очередей (`monitor.Queues`)

Отображает глубину и состояние явно перечисленных очередей Laravel Go (а также
опциональных кастомных источников `monitor.QueueSnapshotSource`), не регистрируя
собственных воркеров и не изменяя задания:

```go
queues := monitor.Queues(monitor.QueueOptions{
    Targets: []monitor.QueueTarget{
        {Connection: "default", Queue: "default", Title: "Основная очередь"},
        {Connection: "default", Queue: "flint-operations", Title: "Операции панели"},
    },
})
```

Доступ к странице регулируется глобальным правом `queues:view`.

## Мониторинг воркфлоу (`monitor.Workflows`)

Показывает сводки выполнений из нативного журнала Laravel Workflows с
ограниченными агрегатами (никогда не загружает полезную нагрузку запусков для
подсчётов):

```go
wf := monitor.Workflows(monitor.WorkflowConfig{
    Scenarios: map[string]monitor.WorkflowScenario{
        "admin.invitation": {Title: "Приглашения администраторов"},
    },
})
```

Права доступа разделены на просмотр запусков (`workflows:view`) и просмотр
безопасных кодов ошибок (`workflows:errors:view`).

## Журнал аудита (`history.AuditModule` и `flint.AuditLogFrom`)

Подключите `history.AuditModule()` (или `flint.AuditLogFrom(...)` для переключения
между журналом приложения и отдельными бизнес-БД), чтобы дать сотрудникам с
правом `audit.view` фильтрацию заголовков событий по ресурсу, записи,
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
статистику импорта. Отдавайте метрики на защищённом внутреннем маршруте
хоста через `telemetry.WritePrometheus(w, monitor, false)` (третий аргумент
указывает, экспортируются ли метрики воркера очередей).

Дополнительные детали — в [Queue monitor (EN)](../monitoring-and-observability.md),
[Workflow monitor (EN)](../monitoring-and-observability.md),
[Observability (EN)](../monitoring-and-observability.md) и [History and audit log (EN)](../actions-and-data.md).
