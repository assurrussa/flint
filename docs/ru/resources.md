# CRUD-ресурсы на моделях Laravel Go

Когда вам нужен стандартный список, карточка просмотра, создание, редактирование,
корзина, восстановление, история изменений и экспорт поверх модели Laravel Go,
достаточно объявить типизированный ресурс через `flint.Model` и передать его в
`flint.CRUD(...)`.

## Минимальная декларация ресурса

Модель и миграции остаются в коде приложения Laravel Go без каких-либо UI-методов
на структуре модели:

```go
func ProductResource() flint.Registration {
    return flint.Model(flint.Resource[Product]{
        Key:   "products",
        Title: "Товары",
        Fields: []flint.Field{
            fields.Text("sku", "Артикул", fields.Sortable(), fields.Searchable(), fields.Editable(), fields.Required()),
            fields.Text("name", "Название", fields.Sortable(), fields.Searchable(), fields.Editable(), fields.Required()),
            fields.Text("seller.name", "Продавец"),
            fields.Select("status", "Статус", []resource.Choice{
                {Value: "draft", Label: "Черновик"},
                {Value: "active", Label: "Активен"},
            }, fields.Editable()),
        },
        Concurrency: flint.Concurrency{RevisionColumn: "revision"},
    }, flint.ModelOptions[Product]{
        Scope: func(ctx context.Context, q *model.Builder[Product]) *model.Builder[Product] {
            return q.WhereEq("tenant_id", currentTenantID(ctx))
        },
        Authorize: func(ctx context.Context, op resource.Operation, row *Product) error {
            if !canManageProducts(ctx, op, row) {
                return resource.ErrForbidden
            }
            return nil
        },
    })
}
```

Зарегистрируйте ресурс в `flint.New`:

```go
panel := flint.New(cfg,
    flint.CRUD(ProductResource()),
    flint.Shell()...,
)
```

## Что работает из коробки

- **Нативные связи модели:** запись `fields.Text("seller.name", "Продавец")`
  или to-many `stores.name` автоматически использует уже объявленную связь
  Laravel Go с батч-подгрузкой (`eager loading`), без дублирования ключей.
- **Оптимистичные блокировки:** `Concurrency: flint.Concurrency{RevisionColumn: "revision"}`
  защищает от потери правок при одновременном редактировании двумя операторами.
- **Изолированная бизнес-БД:** укажите `Connection` в `ModelOptions`, чтобы
  создание, редактирование, валидация и хуки ресурса выполнялись в одной
  транзакции бизнес-БД, пока сессии и RBAC остаются в базе приложения.
- **Быстрый старт через CLI:** сгенерируйте заготовку из существующей модели:
  ```sh
  go run . flint:make:resource Product --model example.com/shop/models.Product --suggest
  ```

## Расширение ресурса

В `flint.Resource[T]` (или отдельном `flint.ModelOptions[T]`) декларативно подключаются:

- [Динамические права на поля](organization-fields.md) (`AuthorizeFields` / `AuthorizeRecordFields`).
- [Связи и менеджеры связей](relations.md) (`BelongsTo` с `+ Create`, `BelongsToMany` с редактируемыми `PivotFields`, `flint.Related`).
- [Поля, файлы и локализация](fields-and-files.md) (`KeyValue`, `Color`, `Markdown`, `Code`, `JSONRepeater`, `Tags`, `RichText`, загрузки и галереи).
- [Действия, пакетное редактирование, импорт/экспорт и аудит](actions-and-data.md) (`flint.Action`, `CommandEditor`, `BatchEdit`, CSV/XLSX, `History`).
- Формы по шагам, секции с независимым сохранением, live-валидация Precognition и реактивные черновики ([Form layouts](../resource-forms.md), [Reactive forms](../reactive-forms.md)).
