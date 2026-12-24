# Реактивные формы, повторители и Precognition

В Flint вся логика зависимых полей, вычисляемых значений, встроенных дочерних
строк и живой проверки ввода остаётся на сервере Go. Клиент (React 19 или Vue
3.5) лишь отправляет текущий черновик на предпросмотр и применяет полученные
правила.

## Условная видимость и обязательность (`resource.When`)

Описывайте зависимости между полями через декларативные правила
`resource.FieldRules` (`VisibleWhen`, `RequiredWhen`, `EditableWhen`):

```go
isDelivery := resource.Equal("fulfillment", "delivery")
isPickup := resource.In("fulfillment", "pickup", "locker")

rules := map[string]resource.FieldRules{
    "shipping_address": {VisibleWhen: isDelivery, RequiredWhen: isDelivery},
    "pickup_point":     {VisibleWhen: isPickup, RequiredWhen: isPickup},
}
```

Доступные предикаты: `resource.Equal`, `resource.NotEqual`, `resource.In`,
`resource.NotIn`, `resource.Empty`, `resource.NotEmpty`, а также комбинаторы
`resource.All(...)` и `resource.Any(...)`. При сохранении сервер заново
вычисляет те же правила — скрытые поля отбрасываются и не могут быть
подменены прямым JSON-запросом.

## Вычисляемые поля, динамические списки и зависимые связи

Подключите серверные реакции в поле `Reactive` ресурса:

- **`flint.Computed[T, V]`** — вычисляет производное значение из указанных
  полей черновика (виртуальное для отображения или сохраняемое через `Persist`).
- **`flint.DynamicChoices[T]`** — пересчитывает список доступных вариантов
  для `fields.DynamicSelect` при изменении родительских полей.
- **`flint.DependentRelation[T, R]`** — дополнительно сужает SQL-ограничение
  связи `BelongsTo` или `BelongsToMany` (например, товары выбранного продавца).

```go
total := flint.Computed("total", []string{"items"},
    func(_ context.Context, draft flint.Draft[Order]) (int64, error) {
        var sum int64
        for _, item := range draft.Candidate.Items {
            sum += item.Qty * item.UnitPrice
        }
        return sum, nil
    },
)

shippingMethods := flint.DynamicChoices("shipping_method", []string{"country"},
    func(_ context.Context, draft flint.Draft[Order]) ([]resource.Choice, error) {
        return methodsForCountry(draft.Candidate.Country), nil
    },
)
```

## Встроенный повторитель дочерних строк (`flint.Repeater`)

Для редактирования дочерней коллекции `has_many` (например, позиций заказа) в
одной транзакции с родителем используйте `flint.Repeater[Parent, Child]`:

```go
items := flint.Repeater[Order, OrderItem]("items", "Позиции заказа").
    Reorderable("position").
    Authorize(authorizeOrderItem).
    Fields(
        fields.Text("title", "Товар", fields.Editable(), fields.Required()),
        fields.Integer("qty", "Кол-во", fields.Editable(), fields.Required()),
        fields.Integer("unit_price", "Цена", fields.Editable(), fields.Required()),
    )
```

В интерфейсе React и Vue для `Repeater` и `JSONRepeaterField` поддерживается
перетаскивание строк за ручку `⠿` (HTML5 drag-and-drop) вместе с доступным
клавиатурным перемещением «Вверх / Вниз» и живыми объявлениями для
скринридеров.

## Живая валидация Laravel Precognition

Чтобы проверять уникальность слага, SKU или email по мере ввода без сохранения
записи, включите Precognition на поле модели или на собственном маршруте:

- **На поле ресурса:** добавьте `fields.Precognition()` к текстовому полю —
  клиент отправит легковесный preflight-запрос с заголовком `Precognition: true`
  и покажет серверную ошибку валидации (422) прямо под полем, не вызывая запись
  в БД.
- **На собственном маршруте:** передайте обработчик в `Route.Precognition`
  (обычные POST/PATCH-маршруты без явного opt-in отклоняют запросы с
  `Precognition: true` по умолчанию).
- **Из кастомной страницы:** передайте `precognition: ['email']` в
  `panelRequest(url, { method: 'POST', body, precognition: ['email'] })`.

Подробнее — в [Reactive forms (EN)](../reactive-and-precognition.md) и
[Precognition (EN)](../reactive-and-precognition.md).
