# Сквозной туториал: от миграции до теста

В этой главе мы соберём полноценный ресурс каталога от таблицы в БД до
серверного действия и автоматического теста. Пример опирается на компилируемый
тест из корня репозитория (`example_model_test.go`), поэтому каждая строка кода
проверяется компилятором.

## 1. Миграция и модель Laravel Go

Модель хранится в обычном пакете приложения (`models`) и не импортирует Flint.
Наличие поля `Revision` включает оптимистичную блокировку, а `DeletedAt` —
мягкое удаление и восстановление.

<!-- source: example_model_test.go | type Product -->
```go
type Product struct {
    ID        int64
    Name      string
    Price     int64
    Active    bool
    Revision  int64
    DeletedAt *time.Time
}
```

Создайте таблицу штатной миграцией Laravel Go:

```go
err := schema.Create(ctx, "products", func(table *schema.Blueprint) {
    table.ID()
    table.String("name")
    table.BigInteger("price")
    table.Boolean("active")
    table.BigInteger("revision")
    table.SoftDeletes()
})
```

## 2. Регистрация ресурса и политика доступа

Опишите ресурс через `flint.Model` и `flint.Resource[Product]`. Только поля с
опцией `fields.Editable()` (или переданные в `fields.EditableFields(...)`)
принимают значения из формы.

<!-- source: example_model_test.go | func products -->
```go
func products() flint.Registration {
    return flint.Model(flint.Resource[Product]{
        Key: "products", Title: "Products",
        Fields: []flint.Field{
            fields.Text("name", "Name", fields.Editable(), fields.Required(), fields.Searchable()),
            fields.Integer("price", "Price in cents", fields.Editable(), fields.Required(), fields.Sortable()),
            fields.Boolean("active", "Active", fields.Editable(), fields.Filterable()),
        },
        Concurrency: flint.Concurrency{RevisionColumn: "revision"},
        SoftDelete:  true,

        Scope: crud.AllRows[Product], Authorize: authorizeProduct,
    },
    )
}
```

Политика `authorizeProduct` разделяет чтение, изменение, восстановление и
удаление — активный товар нельзя отправить в корзину:

<!-- source: example_model_test.go | func authorizeProduct -->
```go
func authorizeProduct(_ context.Context, operation resource.Operation, row *Product) error {
    switch operation {
    case resource.List, resource.Create, resource.Update, resource.Restore:
    case resource.Delete:
        if row == nil || row.Active {
            return resource.ErrForbidden
        }
    default:
        return resource.ErrForbidden
    }
    return nil
}
```

## 3. Подключение действия на сервере

Чтобы переводить черновик в активное состояние одной кнопкой без открытия всей
формы, добавьте типизированное действие в `Resource.Actions`:

```go
activate := flint.Action[Product]("activate", "Активировать").
    Primary().
    Confirm("Активировать товар?").
    Authorize(func(context.Context, Product) error { return nil }).
    Available(func(_ context.Context, p Product) string {
        if p.Active {
            return "Товар уже активен."
        }
        return ""
    }).
    Writes("active").
    Handle(func(context.Context, Product) (map[string]any, error) {
        return map[string]any{"active": true}, nil
    })
```

## 4. Подключение панели и тест

Зарегистрируйте ресурс вместе с `flint.Shell()` и предсобранным клиентом
`flintreact.FS()` (или `flintvue.FS()`):

```go
panel := flint.New(flint.Config{
    ClientFS:  flintreact.FS(),
    LoginURL:  "/staff/sign-in",
    Authorize: authorizeStaff,
}, flint.Shell(flint.CRUD(products()))...)
```

Проверьте работу на SQLite через `go.laravel.com/laraveltest` (полный прогон
по обоим клиентам запускается из репозитория Flint командой
`go test . -run TestModelWithHostAuth`):

1. Гость получает редирект на `LoginURL`.
2. Пользователь без прав сотрудника получает HTTP 403.
3. Сотрудник создаёт товар, редактирует цену с проверкой `revision`,
   отправляет неактивный товар в корзину и восстанавливает его.
4. Попытка удалить активный товар или отправить устаревшую ревизию отклоняется
   на сервере.

Дальше разберите [формы, секции и Wizard](resource-forms.md) или
[продвинутый DataGrid с итогами и корзиной](datagrid-advanced.md).
