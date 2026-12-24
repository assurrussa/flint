# CRUD-ресурсы на моделях Laravel Go

Когда вам нужен стандартный список, карточка просмотра, создание, редактирование,
корзина, восстановление, история изменений и экспорт поверх модели Laravel Go,
достаточно объявить типизированный ресурс через `flint.Model` и передать его в
`flint.CRUD(...)`.

## Минимальная декларация ресурса

Модель и миграции остаются в коде приложения Laravel Go без каких-либо UI-методов
на структуре модели:

<!-- source: testdata/docs/guides/guides.go | func ProductResource -->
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
panel := flint.New(cfg, flint.Shell(
    flint.CRUD(ProductResource()),
)...)
```

## Что работает из коробки

- **Минимум импортов и бойлерплейта:** большинство ресурсов обходятся двумя
  импортами (`flint` и `flint/resource/fields`). Групповые хелперы
  `fields.EditableFields(...)` и `fields.Merge(...)` помечают редактируемые поля
  пакетом, `fields.ColSpan(2)` / `fields.ColSpanFull()` задают ширину колонки в
  форме, а `fields.Summarize(resource.SummarySum)` выводит серверную строку итогов.
- **Корзина и окончательное удаление:** `SoftDelete: true` поддерживает три
  режима фильтрации (`without` / `with` / `only`), встроенные структуры
  `SoftDeletes` и `SnapshotConcurrency()`; `ForceDelete: true` / `BulkForceDelete: true`
  открывают окончательное удаление уже помещённых в корзину записей под
  отдельной операцией `flint.OpForceDelete`.
- **Нативные связи модели:** запись `fields.Text("seller.name", "Продавец")`
  или to-many `stores.name` автоматически использует уже объявленную связь
  Laravel Go с батч-подгрузкой (`eager loading`), без дублирования ключей.
- **Оптимистичные блокировки:** `Concurrency: flint.Concurrency{RevisionColumn: "revision"}`
  защищает от потери правок при одновременном редактировании двумя операторами.
- **Изолированная бизнес-БД:** укажите `Connection` в `flint.Resource[T]`, чтобы
  создание, редактирование, валидация и хуки ресурса выполнялись в одной
  транзакции бизнес-БД, пока сессии и RBAC остаются в базе приложения.
- **Быстрый старт через CLI:** сгенерируйте заготовку из существующей модели:
  ```sh
  go run . flint:make:resource Product --model example.com/shop/models.Product --suggest
  ```

## Расширение ресурса

### 4-слойный жизненный цикл Eloquent CRUD

1. **Авторизация:** `flint.AuthorizeModel(flint.ModelPolicy[User, Product]{...})`
   адаптирует стандартные политики `go.laravel.com/auth` (`ViewAny`, `List`,
   `View(*T)`, `Create`, `Update(*T)`, `Delete(*T)`, `Restore(*T)`,
   `ForceDelete(*T)`, `Export`, `Import`). Для приложений без `access.Module`
   используйте `flint.AuthorizeOperations[T](ops, rules...)`.
2. **Валидация (полная и частичная):** `flint.ValidateForm` /
   `flint.ValidateRules` для полного create/update, и
   `flint.ValidatePatchForm` / `flint.ValidatePatchRules` в
   `ValidateUpdateWith` для независимых секций и пакетных правок (проверяются
   только изменённые поля при сохранении доступа к нетронутым полям).
3. **Отказ удаления:** возвращайте `flint.DeleteDenied("причина")` из
   `ValidateDelete` или хука `Deleting(ctx)` для понятного ответа HTTP 422.
4. **Флаги операций:** `fields.CreateOnly()` и `fields.UpdateOnly()` плюс
   встраиваемые структуры `db:",embed"`.

В `flint.Resource[T]` декларативно подключаются:

- [Динамические права на поля](organization-fields.md) (`AuthorizeFields` / `AuthorizeRecordFields`).
- [Связи и менеджеры связей](relations.md) (`BelongsTo` с `+ Create`, `BelongsToMany` с редактируемыми `PivotFields`, `flint.Related`).
- [Поля, файлы и локализация](fields-and-files.md) (`KeyValue`, `Color`, `Markdown`, `Code`, `JSONRepeater`, `Tags`, `RichText`, загрузки и галереи).
- [Действия, пакетное редактирование, импорт/экспорт и аудит](actions-and-data.md) (`flint.Action`, `CommandEditor`, `BatchEdit`, CSV/XLSX, `History`).
- Формы по шагам, секции с независимым сохранением, live-валидация Precognition и реактивные черновики ([Формы ресурсов](resource-forms.md), [Реактивные формы и Precognition](reactive-and-precognition.md)).
