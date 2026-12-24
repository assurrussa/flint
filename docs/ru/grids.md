# Автономный DataGrid без CRUD

Если таблица строится из агрегата, внешнего API, сложного SQL-запроса или
собственного сервиса (и вам не нужна регистрация CRUD), используйте пару
`flint.GetGrid` + `flint.RenderGrid`.

## Быстрая генерация через Artisan

```sh
go run . flint:make:grid SalesReport --auth=host
```

## Ручная декларация модуля

```go
func SalesGridModule(authorize func(*web.Request) error) flint.Module {
    route := flint.GetGrid("/sales-report", web.Handler(func(r *web.Request) *web.Response {
        grid := flint.Grid{
            Title:      "Отчёт по продажам",
            Searchable: true,
            PageSizes:  []int{25, 50, 100},
            Filters: []form.Field{
                form.Select(
                    "status",
                    "Статус",
                    form.Choice{Value: "", Label: "Все"},
                    form.Choice{Value: "paid", Label: "Оплачен"},
                ),
            },
            Columns: []flint.GridColumn{
                {Key: "customer", Label: "Клиент", Sortable: true},
                {Key: "status", Label: "Статус", Sortable: true},
            },
            Rows: []flint.GridRow{
                {
                    ID:     "42",
                    Values: map[string]any{"customer": "Northwind", "status": "paid"},
                    Actions: []flint.GridAction{
                        {Key: "open", Label: "Открыть", Icon: "eye", Path: "/sales-report/42"},
                        {
                            Key:      "archive",
                            Label:    "В архив",
                            Icon:     "trash",
                            Overflow: true,
                            Path:     "/sales-report/42/archive",
                            Method:   http.MethodPost,
                            Confirm:  "Переместить запись в архив?",
                        },
                    },
                },
            },
        }
        if err := grid.ReadQuery(r, "/sales-report"); err != nil {
            return web.Fail(err)
        }
        return flint.RenderGrid(r, grid)
    })).Menu("sales.report", "Отчёт по продажам").Policy(authorize)

    return flint.Module{
        ID:     "app.sales_report",
        Routes: []flint.Route{route},
    }
}
```

## Как работают безопасность и проекция

- `grid.ReadQuery(r, "/sales-report")` разбирает поиск, фильтры, сортировку,
  страницу и размер страницы в `grid.Query`, проверяя только объявленные колонки
  и фильтры. Поддерживаются `form.Text`, `form.Select`, `form.Date`
  (`YYYY-MM-DD`), `form.Checkbox` (`""`, `"true"`, `"false"`) и
  `form.MultiSelect` (через `crud.ParseMultiValues`).
- `flint.RenderGrid` автоматически вырезает из `GridRow.Values` любые ключи, не
  перечисленные в `Columns` — лишние внутренние поля не утекут в браузер.
- Действия строк (`GridAction`) с `Method` (POST/PUT/PATCH/DELETE) автоматически
  проходят через `PanelMutationURL` и скрываются в режиме read-only предпросмотра
  роли; каждый write-обработчик обязан повторно проверять права на сервере.

Если нужно использовать DataGrid вообще вне админки (в отдельном приложении
React или Vue), см. пакет `datagrid` и `@assurrussa/flint-{react,vue}-components/datagrid`
в [руководстве по SDK и компонентам](sdk.md).
