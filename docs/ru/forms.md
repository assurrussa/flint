# Автономные формы без CRUD

Пара `flint.GetForm` + `flint.RenderForm` отображает встроенную форму Flint в
React и Vue и отправляет плоский JSON прямо в ваш обработчик Laravel Go — с
нативной валидацией `r.Validate[T]()`, DTO и бизнес-логикой хоста.

## Быстрая генерация через Artisan

```sh
go run . flint:make:form InvitePartner --auth=host
```

## Объявление формы и нативная валидация Laravel Go

Ниже приведён компилируемый пример из `testdata/docs/office/reviews.go`: форма
собирает данные, а POST-обработчик валидирует их через `r.Validate[ReviewRequest]()`.

<!-- source: testdata/docs/office/reviews.go | func reviewForm -->
```go
func reviewForm(r *web.Request) *web.Response {
    return flint.RenderForm(r, http.MethodPost, "/reviews", form.Form{
        Fields: []form.Field{
            form.Text("team", "Team").Default("Harbour desk").ReadOnly(),
            form.Email("email", "Contact email").Hint("Used for review only."),
            form.Number("fee", "Fee").Default("12.50"),
            form.Date("day", "Review date"),
            form.Time("at", "Review time").Hint("Office time"),
        },
        Submit:  "Schedule review",
        Success: "Review scheduled.",
    })
}
```

Правила валидации объявляются прямо на структуре запроса с помощью
`go.laravel.com/validation` и `go.laravel.com/validation/rule`:

<!-- source: testdata/docs/office/reviews.go | type ReviewRequest | func (f *ReviewRequest) Rules -->
```go
type ReviewRequest struct {
    Email string `json:"email"`
    Fee   string `json:"fee"`
    Day   string `json:"day"`
    At    string `json:"at"`
}

func (f *ReviewRequest) Rules() validation.Rules {
    return validation.For(f,
        rule.Field(&f.Email, rule.Required, rule.Email),
        rule.Field(&f.Fee, rule.Required, rule.DecimalBetween(0, 2)),
        rule.Field(&f.Day, rule.Required, rule.DateFormat("2006-01-02")),
        rule.Field(&f.At, rule.Required, rule.DateFormat("15:04", "15:04:05")),
    )
}
```

Регистрация маршрутов формы и обработчика сохранения под общей политикой:

<!-- source: testdata/docs/office/reviews.go | func Reviews -->
```go
func Reviews(schedule func(context.Context, ReviewRequest) error, allowed func(*web.Request) error) flint.Module {
    save := func(r *web.Request) *web.Response {
        input, err := r.Validate[ReviewRequest]()
        if err != nil {
            return web.Fail(err)
        }
        if err := schedule(r.Context(), input); err != nil {
            return web.Fail(err)
        }
        return web.NoContent()
    }
    return flint.Module{
        ID: "office.reviews",
        Routes: flint.Prefix("/reviews",
            flint.GetForm("/", reviewForm).Menu("reviews", "Schedule a review"),
            flint.Post("/", save),
        ).Policy(allowed),
    }
}
```

## Доступные контролы пакета `form`

| Конструктор | Значение | Значение по умолчанию |
| --- | --- | --- |
| `form.Text`, `form.Textarea`, `form.Email` | `string` | `""` |
| `form.Number` | Десятичная строка (например `"12.50"`) | `""` |
| `form.Date`, `form.Time`, `form.DateTime` | `YYYY-MM-DD`, `HH:MM`, `YYYY-MM-DDTHH:MM` | `""` |
| `form.Color` | HEX-строка `#rrggbb` | `""` |
| `form.Checkbox` | `bool` | `false` |
| `form.Select` | `string` | `""` |
| `form.MultiSelect`, `form.Tags` | `[]string` | Пустой срез |
| `form.KeyValue` | `map[string]string` | Пустая карта |

- Модификаторы `.Default(...)`, `.Hint(...)`, `.ReadOnly()` управляют
  отображением; сервер всегда перепроверяет и валидирует входные данные сам.
- Ответ HTTP 422 от `r.Validate[T]()` автоматически привязывает ошибки к
  соответствующим полям формы в React и Vue, сохраняя черновик.
- Эти же конструкторы `form.*` можно переиспользовать для полей профиля через
  `flint.ProfileFieldsFromForm(...)` и `flint.ProfileSectionFromForm(...)`.

Полный пример работы со списком, созданием, редактированием, корзиной и
восстановлением без CRUD — в [английском руководстве My posts](../standalone-forms.md).
