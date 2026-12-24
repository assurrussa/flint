# Динамические права на поля

Один ресурс `orders` может обслуживать менеджера, бухгалтера и партнёра без
дублирования модели и маршрутов. Политики `AuthorizeFields` и
`AuthorizeRecordFields` на `flint.Resource[T]` динамически скрывают
чувствительные поля (например, себестоимость и маржу) или переводят поля в
режим read-only для закрытых заказов.

## Инварианты безопасности (fail-closed)

- Динамическая политика может только **сужать** статические права поля
  (`Read`, `Create`, `Update`). Поле без `fields.Editable()` никогда не станет
  редактируемым.
- Ошибка функции политики или упоминание неизвестного ключа поля отклоняет запрос
  (fail-closed).
- Единый обработчик политик в ядре применяет ограничения во всех 8 точках:
  1. **Список / DataGrid:** скрытые поля не попадают в `SELECT`, колонки, поиск,
     сортировку и фильтры (прямой запрос `?sort=cost` отклоняется с HTTP 400).
  2. **Карточка / `panel.Records()`:** скрытые поля исключаются из ответа.
  3. **Формы Create / Update:** скрытые поля не уходят в схему, а подмена
     значения в POST/PATCH отвергается с HTTP 422; для read-only полей сервер
     возвращает ошибку `field_readonly`.
  4. **Независимые секции:** хэш текущих прав на поля зашивается в подписанный
     snapshot секции — отзыв права на поле инвалидирует старый черновик.
  5. **BatchEdit:** в матрице доступны только разрешённые для редактирования колонки.
  6. **Export / Import:** скрытые поля исключаются из CSV/XLSX и запрещены к
     маппингу при импорте.
  7. **История / сравнения версий:** скрытые поля маскируются и запрещены к восстановлению.
  8. **MCP (local и remote):** итоговый доступ равен пересечению MCP-гранта с
     `AuthorizeFields` и `AuthorizeRecordFields`.

## Пример: менеджер vs бухгалтер на одном ресурсе

<!-- source: testdata/docs/guides/guides.go | func OrderFieldsResource -->
```go
func OrderFieldsResource() flint.Registration {
    return flint.Model(flint.Resource[Order]{
        Key:   "orders",
        Title: "Заказы",
        Fields: []flint.Field{
            fields.Text("customer", "Клиент", fields.Sortable(), fields.Searchable()),
            fields.Text("note", "Комментарий", fields.Editable(), fields.HideOnIndex()),
            fields.Integer("cost", "Себестоимость", fields.Editable(), fields.Sortable()),
            fields.Integer("margin", "Маржа"),
            fields.Boolean("settled", "Закрыт"),
        },
        Concurrency: flint.Concurrency{RevisionColumn: "revision"},
        Scope:       scopeByOrganization,
        Authorize:   allowOrderOperation,
        AuthorizeFields: func(ctx context.Context) (resource.FieldPolicy, error) {
            switch currentRole(ctx) {
            case "accountant":
                return resource.AllFields(), nil
            case "manager":
                return resource.AllFields().Hide("cost", "margin"), nil
            default:
                return resource.NoFields(), resource.ErrForbidden
            }
        },
        AuthorizeRecordFields: func(_ context.Context, row Order) (resource.FieldPolicy, error) {
            if row.Settled {
                return resource.AllFields().ReadOnly("cost"), nil
            }
            return resource.AllFields(), nil
        },
    })
}
```

В этом примере:

- Менеджер вообще не видит `cost` и `margin` ни в таблице, ни в карточке, ни в
  экспорте, ни в истории изменений.
- Бухгалтер видит и редактирует `cost` на открытом заказе, а после выставления
  `row.Settled == true` поле `cost` автоматически становится read-only на сервере
  и в UI.

Полный запускаемый пример с тестами на SQLite, React и Vue находится в
[testdata/docs/orders/orders.go](../../testdata/docs/orders/orders.go) и
[английском руководстве](../organization-fields.md).
