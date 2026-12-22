# Документация Flint

Flint добавляет модульную Inertia-админку в приложение на Laravel Go. Панель
монтируется по префиксу `/admin` (или вашему `BasePath`). Хост-приложение
сохраняет владение маршрутами сайта, аутентификацией, моделями, валидацией и
бизнес-логикой, а клиенты React 19 и Vue 3.5 рендерят единый серверный контракт.

| С чего начать? | Рекомендуемый путь |
| --- | --- |
| Новое приложение за 5 минут (SQLite, без PostgreSQL) | [Быстрый старт и установка](installation.md#новый-проект-без-логина-на-сайте) |
| Админка внутри существующего сайта на Laravel Go | [Подключить к существующему сайту](host-application.md) |

> [!NOTE]
> Русский раздел охватывает все ключевые сценарии от установки до продакшена.
> Дополнительные узкоспециализированные гайды и автогенерируемый справочник API
> доступны в [английской документации](../index.md) и
> [справочнике пакетов](../../reference/packages.md).

## Быстрый старт

- [Установка и быстрый старт](installation.md) — Подключение Flint на SQLite за 5 минут, `flint-assets`, выбор React или Vue и первый вход.
- [Существующий сайт на Laravel Go](host-application.md) — Встраивание панели рядом с вашим сайтом, сохранение сессии и политика допуска сотрудников.
- [Первая страница на Go](first-panel.md) — Добавление страницы в боковое меню со встроенным Inertia-клиентом без сборки фронтенда.
- [Конфигурация](configuration.md) — Настройка `BasePath`, `ClientFS`, `Vite`, префикса таблиц и диагностика `flint:doctor`.

## Основы

- [Архитектура и границы](architecture.md) — Распределение ответственности между Laravel Go, хост-приложением и модулями Flint.
- [Маршрутизация](routing.md) — Группы `Prefix`, именованные маршруты, `API()`, `KeepQuery` и проверка прав на прямых URL.
- [Меню и хлебные крошки](navigation.md) — Группы в сайдбаре, иконки, скрытые дочерние страницы и автоматическая ссылка возврата.
- [Авторизация и политики](authorization.md) — Проверка допуска сотрудников, политики маршрутов и защита записей на сервере.
- [Роли, права и предпросмотр роли](access.md) — Модуль `flint.Access`, разрешения, области действия и безопасный read-only Role Preview.
- [Динамические права на поля](organization-fields.md) — Видимость и редактируемость полей по роли и записи через `AuthorizeFields` и `AuthorizeRecordFields`.
- [Программный Go API панели](go-api.md) — Под-фасады `Records()`, `Access()`, `Auth()`, `Operations()`, `Appearance()`, `History()` и `Inbox()`.

## Ресурсы и данные

- [CRUD-ресурсы на моделях](resources.md) — Подключение типизированной модели Laravel Go, полей, скоупов, ревизий, корзины и восстановления.
- [Поля, фильтры, файлы и локализация](fields-and-files.md) — `KeyValue`, `Color`, `Markdown`, `Code`, `JSONRepeater`, `Tags`, `WhereIn`, загрузки и `lang/*.json`.
- [Связи, Pivot-поля и быстрое создание](relations.md) — `BelongsTo` с `+ Create`, зависимые списки, `Tree`, `BelongsToMany` с `PivotFields` и `flint.Related`.
- [Действия, пакетное редактирование и аудит](actions-and-data.md) — `Action`, `CommandEditor`, `BatchEdit`, импорт/экспорт CSV/XLSX и история с откатом.

## Интерфейс и расширение

- [Автономный DataGrid](grids.md) — Таблицы, фильтры, сортировка и действия строк через `GetGrid` и `RenderGrid` без регистрации CRUD.
- [Автономные формы](forms.md) — Формы на собственных POST/PUT-обработчиках Laravel через `GetForm` и `RenderForm`.
- [Кастомные страницы React и Vue](custom-pages.md) — Собственные Inertia-страницы, auto-discovery (`pagesDir`, `fieldsDir`, `widgetsDir`, `cellsDir`) и Vite HMR.
- [UI-компоненты, ячейки и графики](ui-components.md) — Кастомные ячейки, открытые SVG-иконки, `<Chart>`, `<MetricCard>`, примитивы и автономные пакеты.
- [Клиентский SDK и автономные пакеты](sdk.md) — Пакеты `@assurrussa/flint-react` и `@assurrussa/flint-vue`, subpath-точки входа и Tailwind v4.

## Безопасность и эксплуатация

- [Независимый вход, MFA и SSO](admin-auth.md) — Отдельный каталог администраторов, двухфакторная аутентификация, приглашения, OIDC и AuthHub.
- [Команды Artisan CLI](cli.md) — `flint:install`, `flint:make:*`, `flint:admin:*`, `flint:doctor` и `flint:upgrade`.
- [Обновление Flint](upgrading.md) — Обновление Go-модуля, `flint-assets`, адаптеров и кастомных React/Vue клиентов.
