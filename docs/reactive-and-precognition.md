# Reactive forms and live validation


This chapter covers: [Reactive forms](#reactive-forms-and-order-items), [Precognition](#live-validation).


## Reactive forms and order items

Use `flint.Resource[T].Reactive` for choices and calculations that depend on the
current draft. Add `flint.Resource[T].Repeaters` when a form owns a collection of
child records. Both clients use the same Go declarations and the same
server-side checks. The embedded clients include the editor.

Try [building an order in the starter](../examples/starter/README.md#build-an-order)
or read the [complete Go registration](../examples/starter/bootstrap/orders.go).
An order has one seller. Each row selects a product from that seller and
records a quantity. Changing the seller preserves the rows and marks any
incompatible selection. Choose a replacement before saving.

![Order with two editable items in React](starter-order-react.png)

[See the same order as cards in Vue on a phone](starter-order-mobile-vue.png).

### Choose the appropriate rule

For local visibility, editability and required fields, use
[conditional rules](resource-forms.md#conditional-fields). A delivery address
can become required without making a network request.

Use `fields.DynamicSelect` with `flint.DynamicChoices` for a short list whose
contents depend on a draft field. For example, a shipment with editable
`region` and `method` string fields could use the following rule.

```go
method := fields.DynamicSelect("method", "Shipping method", fields.Editable(), fields.Required())
choices := flint.DynamicChoices("method", []string{"region"},
    func(_ context.Context, d flint.Draft[Shipment]) ([]resource.Choice, error) {
        items := []resource.Choice{{Value: "pickup", Label: "Pickup"}}
        if d.Current.Region == "local" {
            items = append(items, resource.Choice{Value: "courier", Label: "Courier"})
        }
        return items, nil
    })
```

Put `method` in the resource's `Fields` and `choices` in its `Reactive` slice.
Use unique, nonempty keys and labels, with up to 250 choices. Flint checks
the selected key against the new set on save, including when a patch
changes only the region.

For records, add `flint.DependentRelation` to an existing `flint.BelongsTo`
selector. Its filter narrows the original scope for previews, search and
writes. Use the supplied query builder. Adding `fields.SearchChoicesBy("name")`
enables search with the current draft. A selected item outside the first
page can still be valid.

### Save children with the parent

Declare the relationship on the [Laravel models](../examples/starter/models/demo_order.go).
Give both models a revision column. The child also needs a position column
if the user can reorder rows. See the [starter migration](../examples/starter/database/migrations/demo_orders.go).

```go
Items []DemoOrderItem `model:"has_many,foreign_key=order_id"`
```

Use the public relationship name as the group key. This example uses
the editable starter's callbacks and omits the localization options.
The policy and calculation functions belong to the application.

```go
items := flint.Repeater[models.DemoOrder, models.DemoOrderItem]("items", "Order items").
    Fields(
        fields.Integer("quantity", "Quantity", fields.Editable(), fields.Initial(int64(1)), fields.Required()),
        fields.Integer("price", "Unit price", fields.Currency("RUB")),
        fields.Integer("amount", "Amount", fields.Currency("RUB")),
    ).
    Relations(flint.BelongsTo[models.DemoOrderItem]("product", "Product", "product", orderProducts,
        func(p models.DemoProduct) string { return p.Name },
        fields.Editable(), fields.Required(), fields.SearchChoicesBy("name"))).
    Reactive(
        flint.DependentRelation("product", []string{"parent.seller"}, productsForSeller),
        flint.Computed("price", []string{"product"}, demoItemPrice).Persist().Confirm(),
        flint.Computed("amount", []string{"quantity", "price"}, demoItemAmount).Persist(),
    ).
    MinItems(1).MaxItems(100).Reorderable("position").
    Authorize(func(ctx context.Context, op resource.Operation,
        _ models.DemoOrder, item *models.DemoOrderItem) error {
        return demoCatalogPermission(ctx, op, item)
    })

options.Repeaters = []flint.Group[models.DemoOrder]{items}
options.Reactive = []flint.Reaction[models.DemoOrder]{
    flint.Computed("total", []string{"items"}, demoOrderTotal).Persist(),
}
```

Declare the parent's `total` field as a read-only integer. List `items` and
`total` in the desired tab or section. The group appears as an editable
table on desktop and cards on narrow screens. The same editor works in
a seller's [relation tab](relations.md), with the seller fixed by
the authorized parent record.

The row policy has signature
`func(context.Context, resource.Operation, models.DemoOrder, *models.DemoOrderItem) error`.
Return `resource.ErrForbidden` for a denied operation. Flint checks access
to the parent and each stored row. It refuses to replace a partially visible
collection. A create candidate may have no parent ID yet. The server supplies
the foreign key, revision and one-based position. Keep those columns out
of the declared controls. When reordering, leave room for temporary positions
up to twice the maximum number of items. This lets two rows swap places
under a unique index on the parent key and position. Without a position
column, existing rows keep their primary key order and new items append.

### Calculate and confirm a price

Use public field keys as dependencies. Inside a row, `parent.seller` refers
to the parent selector. `d.Parent` holds the enclosing model and
`d.Original` holds the saved row on edit. Read the latest catalogue price
when a product is added or replaced. For an unchanged product, use
`d.Original.Price` so changing the quantity keeps the agreed price.

The server resolves row calculations before parent aggregates. A parent
total can sum the amounts in `d.Current.Items`. Keep callbacks free of
side effects. They run on incomplete drafts and again on save. Use the
supplied context for queries and return `*resource.ValidationError` with
public field keys for correctable errors.

- A calculation is virtual by default. Its result is available in the form
  and to dependent calculations on that model. Use a read-only field of the
  exact Go type returned by the calculation.
- `.Persist()` writes the server result in the transaction. A client cannot
  set the derived column through the editable values. If a condition hides
  the source control and disables the calculation, the saved result stays intact.
- `.Confirm()` checks that a new result matches the preview the user saw.
  A changed price returns a validation error. The editor refreshes the
  preview and waits for a new save.
- `fields.Currency("RUB")` displays an integer in minor units. The starter
  stores kopecks and checks price and quantity bounds before multiplication.

### Saving and concurrency

Preview requests make no writes. Cancelling an order discards all pending
item changes. Saving commits the parent and the row changes together.
Each changed record advances its revision once, including the parent on
an item-only change. A failure in a row or in the transactional write hook
rolls back the whole operation.

A patch may omit a group. A submitted group must account for every saved row
with the original ID and revision, including explicit removals. A stale
revision or a changed collection returns a conflict. Review the current
values and reopen the record before reapplying edits. Validation errors
identify cells by paths such as `items.1.quantity`.

Use one level of owned `has_many` rows with ordinary scalar and choice
controls. A row may depend on a plain parent field. Nested repeaters,
rich text, uploads and custom components inside a row are unsupported.
Use [relation tabs](relations.md) for independently saved records or links.
Use [BelongsToMany](relations.md) to commit a set of links with the parent.

Run `make test-browser-orders` from the repository root for both clients.
The [starter database tests](../examples/starter/demo_orders_test.go) cover
the same write contract across the configured database engines.


## Live validation

Flint uses [Laravel Go Precognition](https://github.com/laravel/go-framework/blob/v0.5.0/docs/validation.md) on explicitly registered mutations. It is optional.

### Model forms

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

### Custom pages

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
