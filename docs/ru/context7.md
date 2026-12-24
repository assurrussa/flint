# Flint и Context7 для AI-ассистентов

Передайте вашему AI-ассистенту идентификатор библиотеки
[`/assurrussa/flint`](https://context7.com/assurrussa/flint). Он соответствует
модулю `github.com/assurrussa/flint` для Laravel Go. По нему можно запрашивать
инструкции по установке, примеры и сигнатуры API ещё до запуска приложения.

## Подключение ассистента

Откройте [инструкцию Context7 для вашего клиента](https://context7.com/docs/overview).
Размещённый MCP-сервер находится по адресу `https://mcp.context7.com/mcp`.
Например, для Codex команда
[настройки Context7](https://context7.com/docs/clients/codex) открывает вход и
обновляет локальную конфигурацию клиента:

```sh
npx ctx7 setup --codex
```

Если Context7 уже подключён, убедитесь, что клиенту доступны инструменты
`resolve-library-id` и `query-docs`. Самой панели Flint и приложению Laravel
настройка Context7 не нужна. Ключи API храните только в секретах клиента.
Никогда не передавайте в запрос ключи, cookie сессий или данные записей.

## Как формулировать запрос

Укажите конкретную задачу и ту часть приложения, которую нужно сохранить.
Например, запрос для [формы поста на собственном обработчике](forms.md):

```text
Use Context7 /assurrussa/flint for Laravel Go.
Show a standalone form for editing a post under /office.
I already have a PATCH handler that validates a typed request and calls
a use case. Register that handler and show how field errors reach the form.
Cite the Flint guide and verify the Go signature.
```

Корректный ответ использует [`flint.RenderForm`](../../reference/go/flint.md#renderform)
с путём относительно `BasePath`. Валидация и авторизация записи остаются в
[обработчике Laravel Go](authorization.md).

| Вопрос по архитектуре | С какой главой сверить ответ |
| --- | --- |
| Как пускать сотрудников по существующему логину сайта? | [Политика и сессия хоста](host-application.md) |
| Как скрыть форму, но сохранить хлебные крошки? | [Дочерние маршруты](navigation.md) |
| Как показать иконки действий в отдельной таблице? | [Автономный DataGrid](grids.md) |
| Как безопасно включить предпросмотр роли? | [Роли и предпросмотр](access.md) |
| Какие экспорты доступны во Vue-компоненте? | [Экспорты Vue SDK](../../reference/sdk/vue.md) |

При прямом вызове MCP сначала найдите **Flint for Laravel Go** и проверьте
путь модуля в описании, затем вызывайте `query-docs` с полученным `libraryId`
и точным вопросом (например, указав `flint.RenderGrid` вместо общего «table»).

## Выберите вопрос

Выберите тему и язык ответа. Карточка показывает формулировку вопроса и формирует
промпт с идентификатором `/assurrussa/flint`, английским поиском и желаемым
языком ответа.

<!-- demo: context7 -->
![Подбор вопроса Context7 для поиска действий строки поста](../context7-questions.png)

## Проверка установленной версии

В каталоге хост-приложения проверьте фактически подключённую ревизию:

```sh
go list -m github.com/assurrussa/flint go.laravel.com
go doc github.com/assurrussa/flint.RenderForm
```

Context7 индексирует публичную документацию ветки `main` асинхронно. Старое
приложение может иметь другие сигнатуры — сверяйтесь с
[ревизией установки](installation.md) и [руководством по обновлению](upgrading.md).

## Границы доступа для ассистента

| Задача | Инструмент | Что видит ассистент |
| --- | --- | --- |
| Публичное API Flint | [Context7](https://context7.com/assurrussa/flint) | Опубликованные главы, примеры и справочник |
| Метаданные страниц и форм конкретного проекта | [Developer MCP](mcp.md) | Только метаданные через `flint:mcp-dev` |
| Чтение разрешённых записей от имени сотрудника | [Локальный или удалённый MCP](mcp.md) | Авторизованные хостом данные по отдельным ключам |

## Работа без живого индекса

Если поиск недоступен или устарел, откройте нужную главу на
[сайте документации](https://assurrussa.github.io/flint/) и нажмите
**Копировать для AI** (или **Markdown**). Ассистенты с доступом по URL могут
читать [оглавление `llms.txt`](https://assurrussa.github.io/flint/llms.txt) и
[полный справочник `llms-full.txt`](https://assurrussa.github.io/flint/llms-full.txt).
