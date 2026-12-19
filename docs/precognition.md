# Live validation

Flint uses [Laravel Go Precognition](https://github.com/laravel/go-framework/blob/v0.4.0/docs/validation.md) on explicitly registered mutations. It is optional.

## Model forms

```go
fields.Text("name", "Name", fields.Editable(), fields.Required(),
    fields.Precognition(rule.Max(255)))
```

Import `go.laravel.com/validation/rule`. Use a readable and writable plain
string column with a text or textarea control. A required field adds
`rule.Required`. Supply at least one rule for an optional field. Use only
checks safe to run on every blur. Embedded fields, pointers, relationships
and conditional presentation rules are unsupported. Database rules such
as `Exists` use the resource's business writer after panel authorization.
Keep cross-field invariants and contextual business rules in the existing
model validators.

Both clients send only the changed value on blur. For a field named
`title`, the model endpoint uses `?field=title`, JSON `{"value":"..."}`
and `precognition: ['value']`. The response key is `errors.value`.
Editing the field again, submitting, or leaving the form cancels the
outstanding check. Saving one section cancels its checks and leaves
unrelated drafts alone. Resolving a conflict discards outstanding hints
for that section. With independent authentication the check does not
extend the session or consume flash messages. The server
checks create permission or resolves the scoped row and edit permission.
It accepts only a field declared for that operation. No files, revision
update, history entries, or write callbacks are involved. The ordinary
write validates the candidate again inside the business transaction.
A network failure during a hint does not prevent the next ordinary save.

<details lang="ru">
<summary>Как проверить поле до отправки формы</summary>

Включите Precognition на нужной операции Laravel Go. При ошибке проверьте ответ 422, при
корректном значении — 204. Оба предварительных запроса должны оставить запись без
изменений. При сохранении проверьте все данные заново.

</details>

## Custom pages

Provide a separate `Precognition` handler beside `Handler` on an authorized
POST, PUT or PATCH route. Return Laravel's validation result directly.
A successful live check also returns a non-nil error from `ValidateInto`.

```go
func checkTitle(r *web.Request) *web.Response {
    var input struct {
        Title string `json:"title"`
    }
    return web.Fail(r.ValidateInto(&input, rule.Field(&input.Title, rule.Required)))
}
```

Use this handler in the panel's route list alongside your application's
`saveReport` mutation. Assign the route its normal record policy.

```go
flint.Route{
    Method: http.MethodPost, Path: "/reports",
    Handler: saveReport, Precognition: checkTitle,
}
```

Apply the record policy in the route's `Authorize` callback so both handlers
share it. Use the same rules in `saveReport`. In custom middleware, skip
activity writes when `r.IsPrecognitive()` is true. To detect attempts
before the route middleware runs, use `r.IsAttemptingPrecognition()`. A request carrying
`Precognition: true` to an ordinary panel mutation without a validation
handler returns 405 and cannot fall through to its write handler.

```ts
const { response, data } = await panelRequest<{ errors?: { title?: string[] } }>(url, {
  method: 'POST', body: { title }, signal, precognition: ['title'],
})
```

Use a URL supplied by Flint. Expect a 204 with `Precognition-Success: true`
on success or a 422 with an array of messages per invalid field. Cancel the
signal and ignore stale replies when the user changes the input. Passing
`precognition: true` requests validation of the entire DTO.
