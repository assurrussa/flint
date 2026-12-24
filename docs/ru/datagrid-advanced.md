# Продвинутый DataGrid: пагинация, Workspace, итоги и корзина

Списки ресурсов и автономные таблицы в Flint работают на одном движке DataGrid
в React и Vue. Для больших таблиц, сохранённых представлений, итоговых строк и
управления удалёнными записями предусмотрены отдельные декларативные опции.

## Стратегии пагинации

Настройте поле `Pagination` у `flint.Resource[T]` (по умолчанию используется
постраничная выборка с подсчётом `datagrid.Counted` и размером 25):

```go
Pagination: datagrid.Pagination{
    Style:       datagrid.LoadMore,
    Strategy:    datagrid.Cursor,
    Sizes:       []int{25, 50, 100},
    DefaultSize: 25,
    AutoLoad:    true,
},
```

| Стратегия | Когда выбирать |
| --- | --- |
| `datagrid.Counted` | Нужны точное число записей и пронумерованные страницы (`datagrid.Links`). |
| `datagrid.Simple` | Нужен быстрый переход «Назад / Вперёд» без тяжёлого `COUNT(*)`. |
| `datagrid.Cursor` | Длинные журналы и заказы: стабильная keyset-пагинация без деградации `OFFSET`. |

Для быстрой курсорной выборки убедитесь, что составной индекс БД покрывает
колонки фильтрации и сортировки:

```sh
go run . flint:doctor --index-prefix=orders:organization_id,status,placed,id --json
```

## Сохранённые виды и настройки колонок (`flint.Workspace`)

Подключите модуль `flint.Workspace()`, чтобы каждый сотрудник мог сохранять
собственную ширину и порядок колонок, закрепление, плотность, узкий режим
`Summary` и именованные фильтры (сохранённые виды):

<!-- source: testdata/docs/guides/guides.go | func WorkspacePanel -->
```go
func WorkspacePanel(cfg flint.Config, modules ...flint.Module) *flint.Panel {
    all := append([]flint.Module{
        flint.Workspace(flint.WorkspaceOptions{
            DashboardWidths: true,
            Grids:           map[string]string{"sales-report": "reports.sales"},
        }),
    }, modules...)
    return flint.New(cfg, flint.Shell(all...)...)
}
```

Свойства `Workspace` хранятся в привязке к `(Namespace, Subject)` и изолированы
между сотрудниками; в режиме `RolePreview` запись предпочтений отключена.

## Строки итогов (`Table Summaries`)

Добавьте `fields.Summarize(...)` к читаемым числовым или текстовым полям, чтобы
таблица отображала строку итогов `<tfoot>` на десктопе и компактную карточку
итогов на мобильных экранах:

```go
fields.Decimal("total", "Сумма", fields.Sortable(),
    fields.Summarize(resource.SummarySum, resource.SummaryAvg))
```

Поддерживаются агрегаты `resource.SummarySum`, `resource.SummaryAvg`,
`resource.SummaryMin`, `resource.SummaryMax` и `resource.SummaryCount`:

- Все объявленные агрегаты вычисляются одним SQL-запросом по текущему
  авторизованному `Scope` и применённым фильтрам (работают `int64`, `float64`
  и `numeric.Decimal`).
- Колонки, скрытые политикой `AuthorizeFields`, автоматически исключаются из
  строки итогов.
- Для автономных таблиц без SQL передавайте готовые значения в поле
  `flint.Grid.Summaries` (`map[string][]datagrid.SummaryItem`).

## Трёхрежимная корзина (`SoftDelete`) и `ForceDelete`

Включите мягкое удаление на ресурсе, модель которого имеет поле
`DeletedAt *time.Time` (напрямую или через встроенную структуру `SoftDeletes`):

```go
res := flint.Resource[Product]{
    Key:             "products",
    Title:           "Товары",
    SoftDelete:      true,
    ForceDelete:     true,
    BulkForceDelete: true,
    Concurrency:     flint.SnapshotConcurrency(),
    Scope:           flint.AllRows[Product],
    Authorize:       authorizeProduct,
}
```

- **Три режима фильтрации (`filter.deleted`):** `without` (по умолчанию —
  только активные), `with` (активные и удалённые вместе) и `only` (только
  корзина; обратная совместимость с `true` сохранена).
- **Конкурентность:** корзина и восстановление работают с `RevisionColumn`,
  `SnapshotConcurrency()` и `LastWriteWins()`.
- **Окончательное удаление (`ForceDelete`):** разрешается только для записей,
  которые уже находятся в корзине, и проверяет отдельную операцию
  `flint.OpForceDelete` (`resource.ForceDelete`). Активную запись нельзя
  удалить безвозвратно в обход корзины.

Подробные детали раскладки колонок и фильтров — в [DataGrid (EN)](../datagrid-advanced.md)
и [Workspace (EN)](../datagrid-advanced.md).
