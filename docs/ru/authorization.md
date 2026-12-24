# Авторизация и политики

Безопасность в Flint строится по принципу **fail-closed на сервере**: каждая
точка входа (страница, JSON API, действие строки, импорт/экспорт, MCP)
проверяет права независимо от того, какие кнопки были скрыты в интерфейсе.

## Три уровня проверки

1. **Допуск в панель (`Config.Authorize`):** выполняется на каждый запрос под
   `BasePath`. Принимает `(ctx context.Context, principal flint.Principal) error`.
   Возврат `resource.ErrForbidden` отдаёт HTTP 403.
2. **Доступ к маршруту (`.Policy(...)` / `.Can(...)`):** проверяется как при
   формировании меню/хлебных крошек/виджетов, так и при прямом переходе по URL.
3. **Доступ к конкретным данным (`Scope`, `Authorize`, `AuthorizeFields`, `AuthorizeRecordFields`):**
   ограничивает выборку строк в БД, разрешённые операции над записью и видимость
   отдельных полей.

## Проверка подтверждённого `flint.Principal`

Никогда не читайте идентификатор пользователя из тела запроса или формы. Внутри
политик и обработчиков получайте подтверждённую личность из контекста:

```go
func authorizeStaff(ctx context.Context, principal flint.Principal) error {
    if principal.Subject == "" {
        return resource.ErrForbidden
    }
    isStaff, err := staffRepo.IsActive(ctx, principal.Namespace, principal.Subject)
    if err != nil {
        return err
    }
    if !isStaff {
        return resource.ErrForbidden
    }
    return nil
}
```

Связывайте прикладные записи с парой `(principal.Namespace, principal.Subject)`,
а не с email — это защищает от коллизий между независимыми аккаунтами Flint,
пользователями сайта и внешними SSO-провайдерами.

## Разграничение ошибок 403 и 503

- Верните `resource.ErrForbidden` (или `flint.ErrAccessDenied`), чтобы явно
  отказать пользователю (HTTP 403).
- Если справочник пользователей или база прав временно недоступны, верните
  реальную ошибку — Flint вернёт HTTP 503 (или 500) и **никогда** не пропустит
  запрос по умолчанию.

## Обязательные проверки для каждой мутации

При написании собственных POST/PUT/PATCH/DELETE-обработчиков:

- Проверяйте доступ к конкретному `id` из пути или тела запроса на сервере.
- Валидируйте входной JSON средствами Laravel Go / хоста (клиентская
  валидация и `ReadOnly()` поля — это только UX).
- Для ресурсов используйте `Concurrency: flint.Concurrency{RevisionColumn: "revision"}`,
  чтобы предотвращать перезапись чужих изменений (HTTP 409 Conflict).
