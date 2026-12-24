# Документация Flint

Flint добавляет модульную Inertia-админку в приложение на Laravel Go. Панель
монтируется по префиксу `/admin` (или вашему `BasePath`). Хост-приложение
сохраняет владение маршрутами сайта, аутентификацией, моделями, валидацией и
бизнес-логикой, а клиенты React 19 и Vue 3.5 рендерят единый серверный контракт.

| С чего начать? | Рекомендуемый путь |
| --- | --- |
| Новое приложение за 5 минут (SQLite, без PostgreSQL) | [Быстрый старт и установка](installation.md#новый-проект-без-логина-на-сайте) |
| Админка внутри существующего сайта на Laravel Go | [Подключить к существующему сайту](host-application.md) |
| Минимальный запуск из репозитория | [examples/minimal](../../examples/minimal/README.md) (`make minimal-react` / `make minimal-vue`) |
| Сквозной пример от миграции до теста | [Сквозной туториал](posts-tutorial.md) |
| Полный демо-проект и E2E-стенд | [examples/starter](../../examples/starter/README.md#run-the-example) |

> [!NOTE]
> Для первого знакомства используйте [examples/minimal](../../examples/minimal/README.md)
> и [сквозной туториал](posts-tutorial.md); [examples/starter](../../examples/starter/README.md)
> служит полным витринным приложением и стендом для E2E-проверок.
> Русский раздел — самодостаточный практический курс по всему стеку Flint
> `v1.0.0-rc.3` (предрелизный кандидат; 37 глав от установки до MCP, AI, очередей и интеграций).
> Автогенерируемый справочник сигнатур Go и SDK доступен в
> [справочнике пакетов](../../reference/packages.md) и [английском руководстве](../index.md).

## Быстрый старт

- [Установка и быстрый старт](installation.md) — Подключение Flint на SQLite за 5 минут, `cmd/flint`, `flint-assets` и первый вход.
- [Существующий сайт на Laravel Go](host-application.md) — Встраивание панели рядом с вашим сайтом, сохранение сессии и политика допуска сотрудников.
- [Первая страница на Go](first-panel.md) — Добавление страницы в боковое меню со встроенным Inertia-клиентом без сборки фронтенда.
- [Сквозной туториал: от миграции до теста](posts-tutorial.md) — Полный цикл создания ресурса каталога: миграция, модель, политика, действие и тест.
- [Конфигурация](configuration.md) — Настройка `BasePath`, `ClientFS`, `Vite`, префикса таблиц, локализации и `flint:doctor`.

## Основы и безопасность

- [Архитектура и границы](architecture.md) — Распределение ответственности между Laravel Go, хост-приложением и модулями Flint.
- [Модули, жизненный цикл и слоты](modules-and-slots.md) — Состав `flint.Module`, `panel.Run`, 13 позиций слотов и `ShareSlot`.
- [Маршрутизация](routing.md) — Группы `Prefix`, именованные маршруты, `API()`, `KeepQuery` и проверка прав на прямых URL.
- [Меню и хлебные крошки](navigation.md) — Группы в сайдбаре, иконки, скрытые дочерние страницы и автоматическая ссылка возврата.
- [Авторизация и политики](authorization.md) — Проверка допуска сотрудников, политики маршрутов и защита записей на сервере.
- [Роли, права и предпросмотр роли](access.md) — Модуль `flint.Access`, `AccessScopes`, `AccessScopeQuery` и read-only Role Preview.
- [Динамические права на поля](organization-fields.md) — Видимость и редактируемость полей по роли и записи через `AuthorizeFields` и `AuthorizeRecordFields`.
- [Программный Go API панели](go-api.md) — Под-фасады `Records()`, `Access()`, `Auth()`, `Operations()`, `Appearance()`, `History()` и `Inbox()`.

## Ресурсы, формы и данные

- [CRUD-ресурсы на моделях](resources.md) — Подключение модели Laravel Go, `EditableFields`, ревизий, корзины и `ForceDelete`.
- [Поля, фильтры, файлы и локализация](fields-and-files.md) — `KeyValue`, `Color`, `Markdown`, `Code`, `JSONRepeater`, `Tags`, `WhereIn` и `lang/*.json`.
- [Продвинутый DataGrid: пагинация, Workspace и итоги](datagrid-advanced.md) — Курсорная пагинация, `Workspace`, `Table Summaries` и 3-режимная корзина `SoftDelete`.
- [Формы ресурсов: вкладки, секции, ColSpan и Wizard](resource-forms.md) — `ColSpan`, вкладки, независимое сохранение секций (`flint.Inline`) и пошаговый `Wizard`.
- [Реактивные формы, повторители и Precognition](reactive-and-precognition.md) — Правила `When`, `Computed`, `DynamicChoices`, `Repeater` с DnD и живая валидация Precognition.
- [Связи, Pivot-поля и полиморфизм](relations.md) — `BelongsTo` с `+ Create`, `BelongsToMany` с `PivotFields`, `MorphToSelect` и `flint.Related`.
- [Файлы, профили загрузок, галереи и RichText](files-and-richtext.md) — `UploadProfiles`, `Gallery`, TUS/GoUploads и безопасный редактор `RichText`.
- [Действия, пакетное редактирование и аудит](actions-and-data.md) — `Action`, `FormAction`, `.Effect`, `CommandEditor`, `BatchEdit`, CSV/XLSX и аудит с откатом.

## Интерфейс, SDK и кастомизация

- [Автономный DataGrid](grids.md) — Таблицы, фильтры, сортировка, итоги и действия строк через `GetGrid` и `RenderGrid`.
- [Автономные формы](forms.md) — Формы на собственных обработчиках Laravel с `r.Validate[T]()` через `GetForm` и `RenderForm`.
- [Кастомные страницы React и Vue](custom-pages.md) — `PageWith`, auto-discovery (`pagesDir`, `fieldsDir`, `cellsDir`, `widgetsDir`) и Vite HMR.
- [UI-компоненты, ячейки и графики](ui-components.md) — `Columns`, `Stack`, `FieldRenderer`, Top-Layer оверлеи, ячейки, SVG-иконки и `<Chart>`.
- [Клиентский SDK и автономные пакеты](sdk.md) — Пакеты `@assurrussa/flint-react` и `@assurrussa/flint-vue` с полным паритетом React/Vue и Tailwind v4.

## Аутентификация, операции и интеграции

- [Независимый вход, MFA и SSO](admin-auth.md) — Отдельный каталог администраторов, MFA, `authmail` (SMTP/Resend/SES), OIDC и AuthHub.
- [Приглашения, профили сотрудников и OTP](admin-invitations-and-profiles.md) — Приглашения на Laravel Workflows, `ProfileFieldsFromForm`, `StaffProfiles` и `flint/otp`.
- [Фоновые операции и центр уведомлений](background-operations.md) — Очереди экспорта/импорта (`BackgroundOperations`), `NotificationCenter` и каналы уведомлений.
- [Опциональные интеграции (`integrations/*`)](integrations.md) — Обзор и подключение всех 8 модулей: `oidc`, `authhub`, `gouploads`, `mediaresizer`, `notifyhub`, `locks`, `analytics`, `mcp`.
- [MCP-интеграция и Proposals](mcp.md) — Локальный `stdio` MCP, Remote OAuth 2.1 MCP, двухфазные `Proposals` и `flint:mcp-dev`.
- [AI-черновики и переводы](ai.md) — Безопасные AI-инструменты с `.Review()` и `.ReviewBatch()` поверх `go.laravel.com/ai`.
- [Мониторинг, аудит и метрики](monitoring-and-observability.md) — `QueueMonitor`, `WorkflowMonitor`, `AuditLog`, SQL `Inspector` и Prometheus-метрики.
- [Обновления в реальном времени (Realtime)](realtime.md) — WebSocket-уведомления с независимой проверкой сессии и ограниченным окном отзыва прав RCU.

## Эксплуатация и рецепты

- [Практические рецепты](recipes.md) — `ExtendResource`, два хоста над одним бэкофисом и отдельная бизнес-БД `Connection`.
- [Команды Artisan CLI](cli.md) — Автономный `cmd/flint`, `flint:install`, `flint:make:*`, `flint:admin:*`, `flint:doctor` и `flint:upgrade`.
- [Обновление Flint](upgrading.md) — Обновление Go-модуля, `flint-assets`, адаптеров и кастомных React/Vue клиентов.
