# Действия, массовое редактирование, импорт/экспорт и аудит

Flint закрывает повседневные операционные задачи админки без ручного написания
однотипных контроллеров: серверные действия над записями, предпросмотр команд,
табличное редактирование, двухфазный импорт/экспорт CSV/XLSX и аудит с откатом.

## Серверные действия (`Action`, `FormAction`, `.Effect`)

Для публикации, архивации, выставления счёта или отправки PDF-квитанции объявите
типизированное действие на ресурсе (или сгенерируйте заготовку через
`go run . flint:make:action PublishPost --form`):

- **`flint.Action[T]`** и **`flint.FormAction[T, In]`** — версионное обновление
  записи или группы строк с явным белым списком изменяемых колонок `.Writes(...)`.
  В модальном окне поддерживаются `Text`, `Textarea`, `Integer`, `Decimal`,
  `Float`, `Date`, `DateTime`, `Color`, `Boolean`, `Tags`, `KeyValue`,
  `JSONRepeater`, динамический поиск `.ChoiceLoader(field, fn)` на строителе
  действия и загрузка файла `fields.ActionFile(key, label, maxBytes, mediaTypes, options...)`
  (`flint.ActionFileValue`).
- **`flint.EffectAction[T]`** и **`flint.FormEffectAction[T, In]`** (режим
  `.Effect(...)`) — действие с побочным эффектом без мутации колонок модели:
  возвращает `flint.ActionEffect` с уведомлением (`Notice`), локальным
  редиректом (`RedirectURL`), скачиванием файла (`Download`) или `OperationID`
  фоновой задачи.
- **Изоляция и безопасность:** перед выполнением сервер повторно проверяет
  политику действия, область видимости строки и ревизию записи. В режиме `RolePreview` все
  действия (включая `.Effect`) скрываются и возвращают HTTP 403; в MCP
  `.Effect`-действия помечаются `SideEffectOnly: true` и никогда не выполняются
  на этапе dry-run предпросмотра.

```go
type SendReceiptInput struct {
    Recipient string
    DueDate   string
}

sendReceipt := flint.FormEffectAction[Order, SendReceiptInput]("send-receipt", "Отправить счёт").
    Authorize(canSendReceipt).
    Fields(
        fields.Text("recipient", "Email получателя", fields.Required()),
        fields.Date("due_date", "Срок оплаты"),
    ).
    Effect(func(ctx context.Context, order Order, in SendReceiptInput) (flint.ActionEffect, error) {
        pdf, err := invoices.RenderPDF(ctx, order, in.DueDate)
        if err != nil {
            return flint.ActionEffect{}, err
        }
        return flint.ActionEffect{
            Download: &flint.ActionDownload{
                Filename:    fmt.Sprintf("order-%d.pdf", order.ID),
                ContentType: "application/pdf",
                Data:        pdf,
            },
        }, nil
    })
```

Для вызова зарегистрированного действия со своей кастомной страницы используйте
`flint.DescribeAction` на Go и компонент `RecordActionButton` в React/Vue.

## Редактор команд (`CommandEditor`)

Если бизнес-операция сложна и перед запуском сотрудник должен увидеть расчётный
эффект (например, сколько строк изменится и какие суммы пересчитаются),
используйте двухшаговый режим предпросмотра и подтверждения — подробнее в
[Command editor](../actions-and-data.md).

## Пакетное табличное редактирование (`BatchEdit`)

`BatchEdit` позволяет открыть выбранные записи в единой таблице и отредактировать
разрешённые поля за один проход:

- Учитываются `AuthorizeFields` и `AuthorizeRecordFields` для каждой строки и
  каждой колонки отдельно.
- При конфликте ревизий (`409`) таблица показывает конфликтную строку с
  актуальным значением сервера и сохраняет черновики остальных строк.
- На кастомных страницах дескриптор формируется через `flint.DescribeBatchEdit`
  и рендерится компонентом `BatchEditor`.

## Импорт и экспорт CSV / XLSX

Задайте `Export: operations.Export[Order]()` и `Import: operations.Import[Order]()` на
ресурсе `flint.Resource[T]` (а для больших выгрузок и загрузок подключите
модуль `operations.Module(...)` поверх очередей Laravel Go):

- **Экспорт:** выгружает только отфильтрованные строки в пределах `Scope` и
  только видимые поля с учётом `AuthorizeFields`. При скачивании из фоновых
  операций (`panel.Operations().OpenExport`) права проверяются повторно на
  основной БД.
- **Двухфазный импорт:**
  1. **Предпросмотр (Preview):** сотрудник сопоставляет колонки CSV/XLSX с
     разрешёнными полями, сервер валидирует строки и строит подписанный план.
  2. **Применение (Apply):** подтверждённый план применяется атомарно внутри
     транзакции; повторный запрос с тем же ключом идемпотентности безопасен.

## Аудит-история и откат версий (`history.For`)

Опция `History: history.For[Order]()` на ресурсе ведёт журнал изменений
записей (включая изменения pivot-полей и действия), скрывает в сравнениях версий поля,
недоступные по `AuthorizeFields`, и позволяет:

- Просматривать хронологию изменений с курсорной пагинацией (`panel.History().Read`).
- Сравнивать любые две версии записи (`panel.History().Compare`).
- Предварительно просмотреть и выполнить безопасный откат разрешённых полей с
  проверкой текущей ревизии (`panel.History().PreviewRestore`).

Подробные примеры настройки см. в [Record and bulk actions](../actions-and-data.md),
[Batch editing](../actions-and-data.md), [Import](../actions-and-data.md),
[Export](../actions-and-data.md) и [History and audit log](../actions-and-data.md).
