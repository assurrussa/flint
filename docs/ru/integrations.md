# Опциональные интеграции (`integrations/*`)

Ядро `github.com/assurrussa/flint` не тянет внешние провайдеры SSO, облачные
API, протокол TUS или SDK сторонних сервисов. Все восемь адаптеров вынесены в
отдельные независимо версионируемые Go-модули под `integrations/` — подключайте
только то, что реально нужно проекту.

## Карта всех 8 модулей интеграций

| Модуль | Что добавляет | Когда подключать |
| --- | --- | --- |
| `integrations/oidc` | Стандартный OpenID Connect (Authorization Code + PKCE) для `IndependentAuth`. | Корпоративный SSO (Keycloak, Okta, Google Workspace, Azure AD и др.). |
| `integrations/authhub` | Интеграция с сервером AuthHub, ротацией refresh-токенов и live-сессиями. | Единый центр аутентификации и мгновенный отзыв сессий. |
| `integrations/gouploads` | Возобновляемые загрузки по протоколу TUS поверх полей ресурсов. | Крупные видео и файлы (десятки мегабайт — гигабайты). |
| `integrations/mediaresizer` | Транзакционная обработка, ресайз и генерация превью изображений. | Каталоги с автоматически пережимаемыми обложками и галереями. |
| `integrations/notifyhub` | Отправка писем аутентификации и Telegram-уведомлений через шлюз NotifyHub. | Централизованный транспорт уведомлений с квитанциями доставки. |
| `integrations/locks` | Распределённые блокировки поверх Redis (`locker.Store`). | Несколько реплик приложения, `--isolated` команды и синхронизация джоб. |
| `integrations/analytics` | Сбор и отображение отчётов Google Analytics / Search Console с кэшем в БД. | Встроенные маркетинговые и SEO-отчёты без внешних запросов в браузере. |
| `integrations/mcp` | Локальный `stdio` (`flint:mcp`) и Remote OAuth 2.1 MCP-сервер с `Proposals`. | Доступ AI-агентов к разрешённым ресурсам под контролем человека. |

## Установка согласованных версий

Устанавливайте ядро, ассеты и только нужные адаптеры из одного канала релизов
(предрелизный кандидат `v1.0.0-rc.4` для `flint` и `flint-assets`,
`v0.1.0-rc.4` для всех адаптеров; опубликованные ранее теги `v1.0.0-rc.1` /
`v0.1.0-rc.1` для `analytics`, `gouploads`, `mcp` и `mediaresizer` относятся к
предыдущей линейке на Laravel Go `v0.4.0`):

```sh
go get github.com/assurrussa/flint@v1.0.0-rc.4
go get github.com/assurrussa/flint-assets@v1.0.0-rc.4
go get github.com/assurrussa/flint/integrations/oidc@v0.1.0-rc.4
go get github.com/assurrussa/flint/integrations/locks@v0.1.0-rc.4
go mod tidy
```

## Границы и безопасность адаптеров

- **Изоляция зависимостей:** ядро `flint` и `examples/minimal` никогда не
  импортируют внешние SDK (`google.golang.org/api/*`, `go-oidc`, `gouploads`
  и т.д.) — команда `make check` проверяет границу зависимости от Analytics.
- **Чистое отключение:** удаление модуля адаптера из `flint.New(...)` убирает
  его маршруты и пункты меню, не разрушая сохранённые таблицы и данные.
- **Проверка готовности:** после подключения адаптеров выполните миграции и
  диагностику `go run . flint:doctor --strict --json`, чтобы проверить схемы
  БД, подключения и учётные данные провайдеров.

Подробные инструкции по каждому адаптеру см. в [Integrations (EN)](../integrations.md)
и файлах `README.md` внутри каталогов `integrations/*`.
