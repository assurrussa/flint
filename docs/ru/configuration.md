# Конфигурация

Поведение панели задаётся структурой `flint.Config` при вызове `flint.New(cfg, modules...)`.
Всегда используйте именованные поля структуры, чтобы будущие опциональные поля
не ломали сборку.

## Основные поля `flint.Config`

```go
cfg := flint.Config{
    Client:          flint.React,          // flint.React (по умолчанию) или flint.Vue
    ClientFS:        flintreact.FS(),      // предсобранный flint-assets или os.DirFS("flint-ui/react/dist")
    Vite:            vite.New("flint-ui/react"), // опционально: HMR в APP_ENV=local
    BasePath:        "/office",            // единый префикс панели (по умолчанию "/admin")
    LoginURL:        "/staff/sign-in",     // адрес входа сайта (в режиме хост-логина)
    Authorize:       authorizeStaff,       // политика допуска подтверждённого Principal
    TablePrefix:     "flint_",             // префикс служебных таблиц Flint (зафиксируйте до миграций)
}
```

### Единый префикс (`BasePath`)

Все маршруты панели, ссылки навигации, ассеты и (в независимом режиме)
маршруты входа строятся от `BasePath`:

- Пустое значение означает `/admin`.
- Смена префикса на `/office` переносит все маршруты панели, не затрагивая
  маршруты основного сайта и не расширяя область действия cookie независимой
  сессии.
- Внутри обработчиков стройте ссылки через `flint.PanelURL(r, "/orders")` или
  `flint.To(r, "route.name", ...)` вместо ручной склейки строк.

### Источник клиентских ассетов (`ClientFS` и `Vite`)

Flint поддерживает три режима загрузки фронтенда:

1. **Предсобранный клиент (без Node.js):** импортируйте
   `github.com/assurrussa/flint-assets/react` или `.../vue` и передайте
   `ClientFS: flintreact.FS()`.
2. **Свой собранный клиент:** укажите `ClientFS: os.DirFS("flint-ui/react/dist")`
   или встроенный `embed.FS` с содержимым `dist/` (где лежит `flint-manifest.json`).
3. **Локальная разработка с Vite HMR:** в `APP_ENV=local` передайте
   `Vite: vite.New("flint-ui/react")` и запустите `npm run dev` внутри клиентского каталога.
   Пока активен `hot`-файл Vite, Flint запускается даже без собранного `dist/`.
   В продакшене режим HMR всегда выключен (fail-closed).

### Локализация интерфейса (`flint.Locale`)

По умолчанию панель поддерживает английский (`en`) и русский (`ru`) языки.
Русский словарь на клиенте загружается лениво отдельным чанком, поэтому
англоязычные пользователи не скачивают его на холодном старте.

Чтобы ограничить список языков (включая экран входа `GuestPage`) или
переопределить отдельные строки с сервера, подключите модуль `flint.Locale`:

```go
panel := flint.New(cfg,
    flint.Locale(flint.LocaleOptions{
        Default: "ru",
        Supported: []flint.LocaleSpec{
            {Code: "ru", Label: "Русский", ShortLabel: "RU"},
            {Code: "en", Label: "English", ShortLabel: "EN"},
        },
        Messages: map[string]map[string]string{
            "ru": {"Dashboard": "Обзор"},
        },
    }),
    flint.Dashboard(),
)
```

Если в `Supported` указан только один язык, переключатель языков на экране
входа автоматически скрывается. На Laravel Go `v0.5.0` Flint также загружает
приложенческие переводы из стандартных файлов `lang/*.json` через
`go.laravel.com/lang`; явные ключи из `LocaleOptions.Messages` перекрывают
встроенный словарь. Для добавления собственных SVG-иконок с сервера передайте
их в `flint.Config{Icons: map[string]flint.IconSpec{...}}`.

### Диагностика перед деплоем (`flint:doctor`)

Проверьте конфигурацию, миграции, подключения к БД, манифест ассетов и
готовность модулей одной командой:

```sh
go run . flint:doctor --strict --json
```

Команда возвращает структурированный отчёт по проверкам (`ok`, `warn`, `fail`)
и метаданные сборки (`goModuleVersion`, `sdkVersion`, `sdkFingerprint`,
`contract`, `capabilities`, `verifiedAssets`). Подробнее — в [справочнике CLI](cli.md).
