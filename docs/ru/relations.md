# Связи моделей, Pivot-поля и быстрое создание

В Flint связи объявляются один раз на модели Laravel Go (`belongs_to`,
`belongs_to_many`, `has_many`, `has_one`). Панель переиспользует эти объявления
для батч-подгрузки в списках, серверного поиска в формах, валидации внутри
транзакции и управления связанными таблицами.

## Связь `BelongsTo` и модальное окно `+ Create`

Для выбора одной связанной записи объявите `flint.BelongsTo` в `Relations`
вашего ресурса. Опция `fields.SearchChoicesBy("name")` включает серверный поиск
по столбцу связанной модели, а `.WithQuickCreate("sellers", "name", "email")`
добавляет кнопку **+ Create** прямо рядом с селектом:

```go
seller := flint.BelongsTo[Product](
    "seller", "Продавец", "seller", availableSellers,
    func(s Seller) string { return s.Name },
    fields.Editable(), fields.Required(), fields.SearchChoicesBy("name"),
).WithQuickCreate("sellers", "name", "email")
```

Как работает `WithQuickCreate`:

- Сервер проверяет право `resource.Create` на целевом ресурсе `sellers`. Если
  права нет или активен режим `RolePreview`, кнопка скрывается, а прямой
  POST-запрос отклоняется с HTTP 403.
- Вложенное модальное окно использует штатные `AuthorizeFields`, правила валидации и
  транзакцию целевого ресурса.
- После успешного создания новая запись автоматически выбирается в основной
  форме без потери несохранённого черновика.

## Зависимые списки и иерархии (`Tree`)

Когда набор доступных элементов зависит от другого поля в черновике формы
(например, товары выбранного продавца), подключите `flint.DependentRelation` в
`Reactive`:

```go
reactive := []flint.Reaction[Collection]{
    flint.DependentRelation("products", []string{"seller"}, productsBySeller),
}
```

Для древовидных справочников (категории, подразделения) используйте
`fields.Tree` с опциями `fields.TreeLeafOnly()`, `fields.TreeMaxDepth(4)`,
`fields.TreeOrderBy("name")` и `fields.TreeSearchColumn("name")` — подробнее в
[английском гайде Tree Picker](../relations.md).

## Связь `BelongsToMany` с редактируемыми `PivotFields`

Если связующая таблица (join table) хранит дополнительные атрибуты — например,
роль участника в проекте и срок действия доступа — объявите их методом
`.PivotFields(...)` на `flint.BelongsToMany`:

```go
members := flint.BelongsToMany[Project](
    "members", "Участники", "members", availableUsers,
    func(u User) string { return u.Name },
    fields.Editable(), fields.SearchChoicesBy("name"),
).MinItems(1).MaxItems(20).
    AllowAttach(canLinkMember).
    AllowDetach(canLinkMember).
    PivotFields(
        fields.Select("role", "Роль в проекте", memberRoles, fields.Editable(), fields.Required()),
        fields.Date("expires_at", "Доступ до", fields.Editable(), fields.Nullable()),
    ).Build()
```

Безопасность и консистентность pivot-полей:

- **Динамические права на поля:** `AuthorizeFields` и `AuthorizeRecordFields`
  управляют pivot-полями по составным ключам (`members.role`,
  `members.expires_at`).
- **Оптимистичные блокировки:** значения pivot-полей входят в подписанный
  snapshot и увеличивают числовую ревизию родительской записи даже при
  изменении только атрибутов связи.
- **Аудит и транзакции:** добавление, обновление и удаление строк в связующей
  таблице выполняются в одной транзакции БД вместе с родительской записью и
  фиксируются в журнале истории.

## Менеджеры связей (`flint.Related`)

Когда связанными записями удобнее управлять отдельной вкладкой на карточке уже
сохранённого родителя (с собственным поиском, фильтрами, созданием и
редактированием pivot-атрибутов без пересохранения родительской формы),
используйте `flint.Related`:

```sh
go run . flint:make:relation-manager OrderItems --relation items --target order-items
```

`flint.Related` поддерживает `has_many`, `belongs_to_many` (включая
`.PivotFields(...)` для редактирования атрибутов связи прямо в таблице дочерней
вкладки) и полиморфные коллекции `morph_many` (тег модели
`model:"morph_many,name=<prefix>"`, с автоматическим заполнением обоих
полиморфных ключей при `AllowCreate()`). В режиме `RolePreview` все операции
прикрепления, открепления и обновления pivot-полей автоматически блокируются на
сервере.

## Полиморфный селектор (`flint.MorphToSelect`)

### Декларативные агрегаты связей

Объявляйте поля только для чтения на модели через тег `model` — Flint
автоматически добавит подзапросы `WithCount`, `WithExists`, `WithSum`,
`WithAvg`, `WithMin` и `WithMax` в выборку:

```go
type Order struct {
    ItemsCount int      `model:"count=items"`
    HasPaid    bool     `model:"exists=payments"`
    TotalSpent *float64 `model:"sum=orders.total"`
}
```

Агрегатные поля строго read-only (нельзя включать `Editable`, `Sortable`,
`Filterable`, `Searchable`) и подчиняются `AuthorizeFields` /
`AuthorizeRecordFields`.

Когда модель ссылается на разные типы сущностей через пару колонок
`*_type` / `*_id` (`model:"morph_to,..."`), объявите составной селектор
`flint.MorphToSelect` с допустимыми целями `flint.MorphOption`:

```go
commentable := flint.MorphToSelect[Comment](
    "commentable", "Объект", "commentable",
    []flint.MorphTarget{
        flint.MorphOption[Post]("post", "Статья", visiblePosts, func(p Post) string { return p.Title }),
        flint.MorphOption[Video]("video", "Видео", visibleVideos, func(v Video) string { return v.Title }),
    },
    fields.Editable(), fields.Required(),
)
```

При сохранении сервер в рамках транзакции на `Connection` ресурса проверяет, что
пара `(morph_type, morph_id)` входит в белый список `targets` и удовлетворяет
`scope` целевой модели. Подробнее — в [Relationships](../relations.md) и
[Relation managers](../relations.md).
