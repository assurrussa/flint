# Практические рецепты: расширение ресурсов, общий бэкофис и отдельные БД

В этой главе собраны три частых архитектурных сценария, которые возникают по
мере роста проекта на Flint.

## 1. Расширение чужого ресурса (`flint.ExtendResource`)

Если базовый ресурс `orders` зарегистрирован в общем пакете, а другой модуль
приложения хочет добавить к нему колонку, фильтр или серверное действие без
изменения исходного пакета, передайте патч через `Module.ResourcePatches`:

```go
func BillingOrderExtras() flint.Module {
    patch := flint.ExtendResource[Order]("orders", func(x *flint.ResourceExtension[Order]) {
        x.Fields = append(x.Fields, fields.Text("invoice_number", "Номер счёта", fields.Searchable()))
        x.Actions = append(x.Actions, sendReceiptAction)
    })
    return flint.Module{
        ID:              "billing.order_extras",
        ResourcePatches: []flint.ResourcePatch{patch},
    }
}
```

- Патч типобезопасен (`[Order]` проверяется при компиляции панели) и действует
  по принципу fail-closed: если ключ `"orders"` не зарегистрирован, запуск
  завершится ошибкой (вызовите `.Optional()` на патче, чтобы разрешить
  отсутствие целевого ресурса).
- Патчи не ослабляют существующие `Scope`, `Authorize` и `AuthorizeFields`.

## 2. Два хоста над одним бэкофисом

Один и тот же Go-модуль с ресурсами, виджетами и страницами можно подключать в
разные приложения Laravel Go (например, витрину магазина и внутренний портал
склада) с разными политиками доступа и префиксами (`BasePath: "/office"` и
`BasePath: "/warehouse"`):

- Вынесите модуль в отдельный Go-пакет, принимающий зависимости через структуру
  конфигурации (подключение к БД, политики допуска, ограничение выборки записей).
- Не зашивайте префикс `/admin` в ссылки и кнопки — используйте
  `flint.PanelURL(r, ...)`, `flint.PanelMutationURL(r, ...)` и `flint.To(r, ...)`.
- Зарегистрируйте отдельный экземпляр `*flint.Panel` для каждого
  `*laravel.App`: операции `panel.Records()` и `panel.Appearance()` строго
  привязаны к своему экземпляру приложения.

## 3. Отдельная бизнес-БД (`Resource.Connection`)

Когда бизнес-таблицы каталога или биллинга лежат в отдельной базе данных, а
учётные записи администраторов, сессии и роли `access.Module` — в базе
приложения, задайте `Connection` прямо на ресурсе:

```go
res := flint.Resource[Order]{
    Key:        "orders",
    Title:      "Заказы",
    Connection: catalogDB,
    Fields:     orderFields,
    Scope:      orderScope,
    Authorize:  authorizeOrder,
}
```

Границы транзакций при работе с `Connection`:

- Обычные операции CRUD, валидация, связи (`BelongsTo`, `BelongsToMany`,
  `MorphToSelect`), `SoftDelete` / `ForceDelete`, `History` и синхронный
  импорт выполняются в одной транзакции на `catalogDB`.
- Сессии, таблица ролей `access.Module` и фоновые очереди остаются на основном
  подключении приложения; межбазовой атомарности между разными БД нет.
- Если на ресурсе включён `History`, выполните `journal.Migrations()` и на
  `catalogDB`, а в `flint.AuditLogFrom(...)` добавьте отдельный `history.AuditSource`
  для чтения журнала из бизнес-БД.

Дополнительные сценарии — в [Two hosts, one back office (EN)](../recipes.md),
[Sharing extensions (EN)](../modules-and-slots.md) и [Recipes (EN)](../recipes.md).
