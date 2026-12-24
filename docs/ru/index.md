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
> (38 глав, симметричных 1-в-1 с [английским руководством](../index.md)).
> Автогенерируемый справочник сигнатур Go и SDK доступен в
> [справочнике пакетов](../../reference/packages.md).

## Быстрый старт

- [Установка и быстрый старт](installation.md) — Подключение Flint на SQLite за 5 минут, таблица совместимости версий, `cmd/flint` и первый вход.
- [Существующий сайт на Laravel Go](host-application.md) — Встраивание панели рядом с вашим сайтом, сохранение сессии и политика допуска сотрудников.
- [Первая страница на Go](first-panel.md) — Добавление страницы в боковое меню со встроенным Inertia-клиентом без сборки фронтенда.
- [Сквозной туториал: от миграции до теста](posts-tutorial.md) — Полный цикл создания ресурса каталога: миграция, модель, политика, действие и тест.
- [Конфигурация](configuration.md) — Настройка `BasePath`, `ClientFS`, `Vite`, префикса таблиц, локализации и `flint:doctor`.
- [Context7 и AI-ассистенты](context7.md) — Поиск актуальных примеров Flint и проверка ответов по установленной версии модуля.

## Основы и безопасность

- [Архитектура и границы](architecture.md) — Распределение ответственности между Laravel Go, хост-приложением и модулями Flint.
- [Модули, жизненный цикл и слоты](modules-and-slots.md) — Состав `flint.Module`, `panel.Run`, 13 позиций слотов и `ShareSlot`.
- [Маршрутизация](routing.md) — Группы `Prefix`, именованные маршруты, `API()`, `KeepQuery` и проверка прав на прямых URL.
- [Меню и хлебные крошки](navigation.md) — Группы в сайдбаре, иконки, скрытые дочерние страницы и автоматическая ссылка возврата.
- [Авторизация и политики](authorization.md) — Проверка допуска сотрудников, политики маршрутов и защита записей на сервере.
- [Роли, права и предпросмотр роли](access.md) — Модуль `access.Module`, `AccessScopes`, `AccessScopeQuery` и read-only Role Preview.
- [Динамические права на поля](organization-fields.md) — Видимость и редактируемость полей по роли и записи через `AuthorizeFields` и `AuthorizeRecordFields`.
- [Программный Go API панели](go-api.md) — Модульные пакеты `access`, `adminauth`, `profile`, `operations`, `history`, `inbox`, `monitor` и `dashboard`.

## Ресурсы, формы и данные

- [CRUD-ресурсы на моделях](resources.md) — 4-слойный жизненный цикл CRUD, `ModelPolicy`, `ValidatePatchForm`, корзина и `ForceDelete`.
- [Поля, фильтры, файлы и локализация](fields-and-files.md) — `CreateOnly`/`UpdateOnly`, `KeyValue`, `Color`, `Markdown`, `Tags`, `WhereIn` и `lang/*.json`.
- [Продвинутый DataGrid: пагинация, Workspace и итоги](datagrid-advanced.md) — Курсорная пагинация, `Workspace`, `Table Summaries` и 3-режимная корзина `SoftDelete`.
- [Формы ресурсов: вкладки, секции, ColSpan и Wizard](resource-forms.md) — `ColSpan`, вкладки, независимые секции, `Wizard` и полностраничный `ModeFullPage`.
- [Реактивные формы, повторители и Precognition](reactive-and-precognition.md) — Правила `When`, `Computed`, `DynamicChoices`, `Repeater` с DnD и живая валидация Precognition.
- [Связи, Pivot-поля и полиморфизм](relations.md) — `BelongsTo`, `BelongsToMany`, `MorphToSelect` и агрегаты `WithCount`/`WithSum`/`WithAvg`.
- [Файлы, профили загрузок, галереи и RichText](files-and-richtext.md) — `UploadProfiles`, `Gallery`, TUS/GoUploads и `RichText` с безопасными ссылками.
- [Действия, пакетное редактирование и аудит](actions-and-data.md) — `Action`, `FormAction`, `.Effect`, `CommandEditor`, `BatchEdit`, CSV/XLSX и аудит с откатом.

## Интерфейс, SDK и кастомизация

- [Автономный DataGrid](grids.md) — Таблицы, фильтры `Date`/`Checkbox`/`MultiSelect`, сортировка, итоги и действия строк.
- [Автономные формы](forms.md) — Формы на собственных обработчиках Laravel с `r.Validate[T]()` через `GetForm` и `RenderForm`.
- [Кастомные страницы React и Vue](custom-pages.md) — `PageWith`, auto-discovery (`pagesDir`, `fieldsDir`, `cellsDir`, `widgetsDir`) и Vite HMR.
- [UI-компоненты, ячейки и графики](ui-components.md) — `Columns`, `Stack`, `FieldRenderer`, оверлеи, `<Chart>` и метрики `dashboard.CountModel`/`TrendCount`.
- [Клиентский SDK и автономные пакеты](sdk.md) — Пакеты `@assurrussa/flint-react` и `@assurrussa/flint-vue`, экспорт `RowActions` и Tailwind v4.

## Аутентификация, операции и интеграции

- [Независимый вход, MFA и SSO](admin-auth.md) — `adminauth.Module`, MFA, `authmail` (SMTP/Resend/SES), OIDC и AuthHub.
- [Приглашения, профили сотрудников и OTP](admin-invitations-and-profiles.md) — Приглашения на Laravel Workflows, `profile.FieldsFromForm`, `profile.StaffModule` и OTP.
- [Фоновые операции и центр уведомлений](background-operations.md) — Очереди экспорта/импорта (`operations.Module`), `inbox.Module` и каналы уведомлений.
- [Опциональные интеграции (`integrations/*`)](integrations.md) — Обзор и подключение всех 8 модулей: `oidc`, `authhub`, `gouploads`, `mediaresizer`, `notifyhub`, `locks`, `analytics`, `mcp`.
- [MCP-интеграция и Proposals](mcp.md) — Локальный `stdio` MCP, Remote OAuth 2.1 MCP, двухфазные `Proposals` и `flint:mcp-dev`.
- [AI-черновики и переводы](ai.md) — Безопасные AI-инструменты с `.Review()` и `.ReviewBatch()` поверх `go.laravel.com/ai`.
- [Мониторинг, аудит и метрики](monitoring-and-observability.md) — `monitor.Queues`, `monitor.Workflows`, `AuditLog`, SQL `Inspector` и Prometheus-метрики.
- [Обновления в реальном времени (Realtime)](realtime.md) — WebSocket-уведомления с независимой проверкой сессии и ограниченным окном отзыва прав RCU.

## Эксплуатация и рецепты

- [Практические рецепты](recipes.md) — `ExtendResource`, два хоста над одним бэкофисом и отдельная бизнес-БД `Connection`.
- [Команды Artisan CLI](cli.md) — Автономный `cmd/flint`, `flint:install`, `flint:make:*`, `flint:admin:*`, `flint:doctor` и `flint:upgrade`.
- [Обновление Flint](upgrading.md) — Миграция на модульные Go-подпакеты, обновление `flint-assets`, адаптеров и кастомных клиентов.
