# Роли, права и предпросмотр роли

Когда собственной политики `Authorize` перестаёт хватать и нужно назначать
роли сотрудникам прямо из админки, подключите встроенный модуль `flint.Access(...)`.

## Подключение `flint.Access`

<!-- source: testdata/docs/guides/guides.go | func AccessPanel -->
```go
func AccessPanel(cfg flint.Config) *flint.Panel {
    return flint.New(cfg, flint.Shell(
        flint.IndependentAuth(),
        flint.Access(flint.AccessConfig{Administrators: true}),
        flint.RolePreview(),
    )...)
}
```

- `flint.Access(...)` добавляет таблицы ролей, назначений и экран управления
  ролями `/admin/access`. Флаг `Administrators: true` включает каталог
  администраторов (с мягким удалением, немедленным отзывом сессий и защитой от
  удаления последнего владельца).
- `flint.RolePreview()` включает опциональный режим безопасного предпросмотра
  панели глазами выбранной роли.

Для существующего сайта с хост-логином выдайте права первому менеджеру ролей
командой Artisan:

```sh
go run . flint:admin:access:bootstrap laravel 1
```

## Использование разрешений в маршрутах и ресурсах

Права доступа регистрируются автоматически из объявлений модулей:

```go
routes := flint.Prefix("/sales",
    flint.GetGrid("/", listSales).Menu("sales", "Продажи"),
    flint.Post("/export", exportSales).Can("sales.export").API(),
).Can("sales.view")
```

Внутри Go-обработчика проверяйте разрешение через `flint.Can(r.Context(), "sales.export")`
(или `flint.CheckPermission(r.Context(), "sales.export")`, если нужно различать отказ и
недоступность сервиса прав).

## Области действия (`AccessScopes` и `AccessScopeQuery`)

Роль можно назначать как глобально, так и в рамках конкретной области (например,
магазина, филиала или организации). Чтобы списки и операции ресурса проверяли
область действия до пагинации и подсчёта итогов, укажите пару функций на
ресурсе:

```go
AccessScopes: func(_ context.Context, row Order) ([]flint.ScopeRef, error) {
    return []flint.ScopeRef{{Kind: "org", ID: strconv.FormatInt(row.OrganizationID, 10)}}, nil
},
AccessScopeQuery: func(_ context.Context, grants []flint.ScopeRef) (*db.Query, error) {
    ids := make([]string, 0, len(grants))
    for _, g := range grants {
        if g.Kind == "org" {
            ids = append(ids, g.ID)
        }
    }
    return db.Table("orders AS s").
        WhereColumn("s.id", "=", "orders.id").
        WhereIn("s.organization_id", ids), nil
},
```

При попытке перенести запись в другую область сервер проверяет права на обе
области — исходную и целевую — внутри одной транзакции.

Ниже показан компилируемый пример проверки принадлежности события журнала
конкретной организации из `testdata/docs/orders/orders.go`:

<!-- source: testdata/docs/orders/orders.go | func scope -->
```go
func scope(id int64) string { return "organization/" + strconv.FormatInt(id, 10) }

// A direct journal read checks the original scope and current order ownership.
func orderJournal(current func(context.Context) Membership) *audit.Journal {
    type subject struct{ org, id int64 }
    visible := laravel.OnceFor(func(ctx context.Context, s subject) (bool, error) {
        return model.Query[Order]().WhereEq("organization_id", s.org).WhereEq("id", s.id).Exists(ctx)
    })
    return audit.New(audit.Config{Authorize: func(ctx context.Context, event audit.Entry) error {
        m := current(ctx)
        id, err := strconv.ParseInt(event.RecordID, 10, 64)
        if err != nil || !m.valid() || event.Resource != "orders" || event.Scope != scope(m.OrganizationID) {
            return audit.ErrForbidden
        }
        ok, err := visible(ctx, subject{m.OrganizationID, id})
        if err != nil {
            return err
        }
        if !ok {
            return audit.ErrForbidden
        }
        return nil
    }})
}
```

## Предпросмотр роли (Role Preview)

`flint.RolePreview()` позволяет администратору временно посмотреть панель так,
как её видит выбранная роль:

- **Строго read-only:** любая запись (POST/PUT/PATCH/DELETE), действия строк и
  формы мутаций блокируются на сервере; баннер сверху предлагает только кнопку
  **Выйти** (переключение на другую роль доступно после выхода).
- **Без имперсонации:** предпросмотр сужает решение RCU текущего запроса и не
  подменяет личность администратора.
- **Безопасные GET-middleware:** пользовательские middleware на GET-маршрутах
  пропускаются в предпросмотре только если хост явно пометил их через
  `flint.AllowInPreview(guard)`.

Полные детали аудита ролей, репликации и миграции — в [английском руководстве](../access.md).
