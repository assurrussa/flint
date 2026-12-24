# Обновления в реальном времени (Realtime / WebSocket)

Пакет `github.com/assurrussa/flint/realtime` подключает WebSocket-уведомления
и живое обновление состояния панели поверх `gowebsocket` с жёстким контролем
срока действия сессии и ограниченным окном отзыва прав RCU.

## Архитектура безопасности Realtime

Обычная долгоживущая WebSocket-связь опасна тем, что после отзыва роли или
блокировки администратора клиент может продолжать получать события. В Flint
это закрыто на трёх уровнях:

1. **Независимая проверка сессии:** для `IndependentAuth` используйте
   `panel.Auth().SessionMiddleware`, `panel.Auth().RealtimeIdentity` и
   `panel.Auth().ReadRealtimeSession`. Сессия проверяется при установке
   соединения и при каждом продлении аренды.
2. **Ограниченное окно отзыва прав (RCU):** `realtime.New(...)` проверяет
   `MaxRevocationDelay` (по умолчанию `realtime.DefaultMaxRevocationDelay`) и
   `RenewalReserve` через `panel.Access().ValidateRevocationDelay(...)`. При
   истечении свежести снимка или отзыве права доставка событий по каналу
   прекращается немедленно.
3. **Проверка каждого события (`SocketDeliver`):** перед отправкой события в
   сокет адаптер вызывает `panel.Access().Evaluate(...)` с контекстом сокета и
   именем события, гарантируя, что отозванное право или перенесённая область
   доступа не приведут к утечке.

## Базовое подключение

```go
rt, err := realtime.New(realtime.Config{
    Panel:              panel,
    AppID:              "shop",
    MaxRevocationDelay: realtime.DefaultMaxRevocationDelay,
    AppContext:         app.Context,
    Identity:           panel.Auth().RealtimeIdentity,
    ReadSession:        panel.Auth().ReadRealtimeSession,
    Channel:            resolveChannelAccess,
    RegisterBinding:    registerSocketBinding,
    NotifyInvalidation: notifySocketInvalidation,
})
```

В многорепликовом кластере включите `RedisConnection` в `flint.AccessConfig` —
изменения ролей и блокировки администраторов будут рассылаться между репликами
по pub/sub, а канал `panel.Access().WatchChanges(ctx)` позволит мгновенно
инвалидировать затронутые сокеты по `PrincipalKey`.

Подробнее о протоколе контроля соединений и примерах запуска — в
[realtime/README.md](../../realtime/README.md) и [Access (EN)](../access.md).
