# Автономные формы без CRUD

Пара `flint.GetForm` + `flint.RenderForm` позволяет отобразить встроенную форму
Flint в обоих клиентах (React и Vue) и отправлять плоский JSON прямо в ваш
собственный обработчик Laravel Go — с вашей валидацией, DTO и юзкейсами.

## Быстрая генерация через Artisan

```sh
go run . flint:make:form InvitePartner --auth=host
```

## Объявление формы и POST-обработчика

```go
type InvitePartnerInput struct {
    Email string `json:"email"`
    Notes string `json:"notes"`
}

func InvitePartnerModule(authorize func(*web.Request) error) flint.Module {
    show := flint.GetForm("/invite-partner", web.Handler(func(r *web.Request) *web.Response {
        return flint.RenderForm(r, http.MethodPost, "/invite-partner", form.Form{
            Title:  "Пригласить партнёра",
            Submit: "Отправить",
            Fields: []form.Field{
                form.Email("email", "Email").Hint("Укажите рабочий адрес партнёра."),
                form.Textarea("notes", "Комментарий"),
            },
            Values: map[string]any{"email": "", "notes": ""},
        })
    })).Menu("partner.invite", "Пригласить партнёра").Policy(authorize)

    submit := flint.Post("/invite-partner", web.Handler(func(r *web.Request) *web.Response {
        var input InvitePartnerInput
        if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
            return web.Abort(http.StatusBadRequest)
        }
        if input.Email == "" {
            return web.JSON(map[string]any{
                "errors": map[string]string{"email": "Укажите email."},
            }).WithStatus(http.StatusUnprocessableEntity)
        }
        return web.JSON(map[string]any{"ok": true})
    })).Policy(authorize)

    return flint.Module{
        ID:     "app.invite_partner",
        Routes: []flint.Route{show, submit},
    }
}
```

## Контракт контролов и ошибок

- Пакет `form` предоставляет контролы `form.Text`, `form.Email`, `form.Number`,
  `form.Date`, `form.Time`, `form.Textarea`, `form.Checkbox`, `form.Select` и
  `form.MultiSelect` (через `SelectionForm` на клиенте).
- Модификаторы `.Default(...)`, `.Hint(...)`, `.ReadOnly()` управляют отображением;
  сервер всегда валидирует входные данные самостоятельно.
- Ответ HTTP 422 с JSON `{"errors": {"field": "Сообщение"}}` автоматически
  привязывает ошибки к соответствующим полям формы в React и Vue.
- Успешный JSON-ответ (или `204`/`205`) сбрасывает флаг несохранённых изменений
  и отображает уведомление об успехе (`Form.Success`).

Полный пример работы со списком, созданием, редактированием, корзиной и
восстановлением без CRUD — в [английском руководстве My posts](../standalone-forms.md).
