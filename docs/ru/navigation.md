# Меню и хлебные крошки

Боковое меню (`flint.Sidebar()`) и хлебные крошки (`flint.Breadcrumbs()`)
строятся на сервере из тех же деклараций, что и маршруты. Поэтому пользователю
никогда не показываются ссылки на страницы, к которым у него нет доступа.

## Группы и пункты бокового меню

Объявите группу через `flint.MenuGroup(id, title)` в `Module.Navigation`, а
маршрут привяжите цепочкой `.Menu(id, title).Under(groupID).Icon(...)`:

```go
func BillingModule() flint.Module {
    return flint.Module{
        ID: "app.billing",
        Navigation: []flint.Navigation{
            flint.MenuGroup("billing", "Биллинг"),
        },
        Routes: flint.Prefix("/billing",
            flint.GetGrid("/invoices", listInvoices).
                Menu("billing.invoices", "Счета").
                Under("billing").
                Icon("document"),
            flint.GetForm("/invoices/new", newInvoice).
                Child("billing.invoices", "billing.invoices.new", "Новый счёт"),
        ).Can("billing.view"),
    }
}
```

Если у пользователя нет доступа ни к одному пункту внутри группы `billing`, сама
группа автоматически скрывается из сайдбара.

## Скрытые дочерние страницы и кнопка «Назад»

Метод `.Child(parentID, id, title)` регистрирует страницу вне бокового меню, но
внутри иерархии навигации:

- Сервер строит цепочку хлебных крошек от корня панели через `parentID` до
  текущей страницы.
- Встроенные экраны `InfoPage`, `FormPage`, `GridPage` и кастомные страницы
  получают безопасную ссылку возврата через `flint.PanelBack(r)`.
- В сайдбаре активным остаётся родительский раздел `billing.invoices`.

## Локализация заголовков навигации

Если в панели поддерживается несколько языков, передайте переводы через
`flint.Navigation.Titles`:

```go
flint.GetGrid("/invoices", listInvoices).WithNavigation(flint.Navigation{
    ID:     "billing.invoices",
    Parent: "billing",
    Title:  "Invoices",
    Titles: map[string]string{"ru": "Счета"},
    Icon:   "document",
})
```

При пустом `Title` внутри `flint.RenderGrid`, `flint.RenderForm` и `flint.Info`
экран автоматически унаследует локализованный заголовок из `Navigation`.

## Быстрые ссылки в шапке

Чтобы закрепить отфильтрованный список или важный раздел в верхней панели,
используйте `Module.HeaderLinks` ([подробнее в английском гайде](../modules-and-slots.md)).
