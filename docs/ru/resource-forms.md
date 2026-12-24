# Формы ресурсов: вкладки, секции, ColSpan и Wizard

Сложные карточки редактирования в Flint структурируются декларативно прямо на
сервере. Один и тот же Go-дескриптор управляет сеткой колонок, вкладками,
независимым сохранением секций и пошаговым мастером создания (`Wizard`) в React
и Vue.

## Ширина полей (`ColSpan`) и групповое редактирование

Чтобы не повторять `fields.Editable()` на каждом поле, объедините редактируемые
поля через `fields.EditableFields(...)` и склейте с read-only полями через
`fields.Merge(...)`. Для многоколоночных форм управляйте шириной поля с помощью
`fields.ColSpan(n)` (от 1 до 3) или `fields.ColSpanFull()`:

```go
productFields := fields.Merge(
    []flint.Field{
        fields.Text("sku", "Артикул", fields.Sortable()),
    },
    fields.EditableFields(
        fields.Text("name", "Название", fields.Required(), fields.ColSpan(2)),
        fields.Decimal("price", "Цена", fields.Required(), fields.ColSpan(1)),
        fields.Markdown("description", "Описание", fields.ColSpanFull()),
    ),
)
```

На экранах уже `47rem` все поля автоматически перестраиваются в одну колонку.

## Вкладки и секции (`FormLayout`, `FormTab`, `FormSection`)

Задайте структуру формы создания и редактирования в `Presentation`:

```go
Presentation: flint.Presentation{
    EditLayout: &resource.FormLayout{
        Tabs: []resource.FormTab{
            {
                Key:   "main",
                Title: "Основное",
                Sections: []resource.FormSection{
                    {Key: "identity", Title: "Карточка", Fields: []string{"sku", "name", "price"}},
                    {Key: "details", Title: "Описание", Fields: []string{"description"}},
                },
            },
            {
                Key:   "seo",
                Title: "SEO",
                Sections: []resource.FormSection{
                    {Key: "meta", Title: "Метаданные", Fields: []string{"meta_title", "meta_description"}},
                },
            },
        },
    },
},
```

При ошибке валидации (HTTP 422) клиент автоматически раскрывает нужную вкладку
и секцию и переводит фокус на проблемное поле.

## Независимое сохранение секций (`SaveIndependently` и `flint.Inline`)

Если два сотрудника одновременно редактируют разные части одной записи
(например, один меняет адрес доставки, а другой — внутреннюю заметку), отметьте
секцию через `SaveIndependently: true` или хелпер `flint.Inline`:

```go
flint.Inline("note", "Заметка менеджера", "internal_note")
```

Как это работает:

- Каждая независимая секция получает собственный подписанный снимок
  (`snapshot`), привязанный к текущему `Principal`, префиксу таблиц, ресурсу,
  записи и сохранённым значениям именно этой секции.
- При сохранении сервер блокирует запись, проверяет снимок и обновляет только
  поля этой секции — черновики соседних секций не теряются.
- Если при выходе потеряется черновик, в боковой панели вместо **Закрыть**
  появится **Отмена**. Когда условие скрывает изменённое поле, его значение
  остаётся в черновике и не отправляется на сервер. Чтобы проверить значение,
  снова покажите поле.
- При конфликте (HTTP 409) редактор показывает сравнение серверного значения и
  локального черновика и даёт выбрать: принять данные сервера или сохранить
  свои изменения.
- Эти же секции можно встроить на собственную страницу через
  `flint.EditSections(r, "orders", id, "note")` на Go и компонент
  `<SectionEditor>` в React/Vue.

## Пошаговый мастер создания (`Wizard`)

### Полностраничная карточка просмотра (`flint.ModeFullPage`)

Укажите `Presentation: resource.Presentation{View: flint.ModeFullPage}` на
ресурсе, чтобы открывать запись на отдельной странице `Flint/Resources/Show`
(`GET /{key}/{id}/view`) вместо дровера или модалки. Ссылка возврата в
`PageHeader` сохраняет фильтры списка (`KeepQuery`). На странице доступны
вкладки, секции `ColSpan`, кастомные `DisplayComponent`, `RelationManagers`,
`Gallery` и `History` (или пользовательский слот
`flint.resource.<key>.detail`).

Чтобы превратить вкладки `CreateLayout` в пошаговый мастер с финальным экраном
проверки перед созданием записи, включите `Wizard` на ресурсе:

```go
Wizard: &flint.Wizard[Order]{
    Optional: []string{"seo"},
    Drafts: &flint.WizardDrafts{
        Store: orderDraftStore,
    },
},
```

- Каждый шаг проверяется на сервере до перехода дальше; обязательные поля и
  условия `When` оцениваются одинаково на каждом шаге.
- Опциональное хранилище `flint.WizardStore` позволяет сотруднику явно
  сохранить черновик разрешённых скалярных полей в бизнес-БД и продолжить
  заполнение позже.

Подробные сценарии независимых секций и конфликтов — в [Form layouts (EN)](../resource-forms.md).
