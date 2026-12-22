# Show different order fields to managers and accountants

Two organizations share one `/office/orders` resource. A manager can review
orders and edit delivery notes. An accountant can also review costs and margins
and correct costs on open orders. Once an order is settled, its cost becomes
read-only for everyone. A user in either role can only open orders in their own
organization.

| Signed in at West | Visible in a list or download | Editable (open) | Editable (settled) |
| --- | --- | --- | --- |
| Manager | Customer, item, settled | Note | Note |
| Accountant | Customer, item, cost, margin, settled | Note, cost | Note |

A note loads when someone opens the record. West's prices stay out of the
manager's entire response, including list descriptors, detail payloads, history
diffs, and exports. East's orders stay out of both responses.

## Run the example

From a Flint checkout, run the [HTTP tests](../testdata/docs/orders/orders_test.go)
against temporary SQLite databases for both embedded clients.

```sh
go test -race -count=1 -v ./testdata/docs/orders
```

The complete [Go example](../testdata/docs/orders/orders.go) uses the
site's Laravel guard. Copy it into your app and supply a directory lookup.
Use your own login and [staff admission rules](authorization.md).
If your application already registers a panel, add the single registration
to its existing `flint.CRUD` module.

## Resolve the current organization

Here is the model and the result of a successful directory lookup.
Amounts are stored in minor units. All updates use the same revision column.

<!-- source: testdata/docs/orders/orders.go | type Order | type Membership -->
```go
type Order struct {
    ID, OrganizationID, Revision int64
    Customer, Item, Note         string
    Cost, Margin                 int64
    Settled                      bool
}

type Membership struct {
    OrganizationID int64
    Role           string
}
```

The host implements `lookup(context.Context, flint.Principal) (Membership, error)`.
Look up both namespace and subject, and verify that the account is an active
employee of the selected organization. If users can switch organizations,
recheck their membership when reading the selection from the session.
Never take the role or the organization ID directly from a submitted field.

```go
panel, journal := orders.Panel(flint.React, lookup)
options.Migrations = append(options.Migrations, journal.Migrations()...)
options.Packages = append(options.Packages, panel)
```

Here `options` is the host's `laravel.Options`. Register journal migrations
once, on the database holding the orders. Run the application's migrations.
The example uses `laravel.OnceFor` to share one directory lookup across
admission, navigation, row checks, and field policies in a request. Return
`Membership{}, nil` when a user does not belong to the organization. A missing
membership, invalid organization, or unknown role returns 403. If the lookup
fails, return `Membership{}, err` with the directory error. Flint returns 503.
Neither response includes order data. A new request checks membership again.

## Narrow fields by role and record state

Declare all columns once on the `orders` resource. `AuthorizeFields` narrows
visibility and editability per request using `resource.FieldPolicy`.
`AuthorizeRecordFields` narrows fields further for each loaded record—here
making `cost` read-only once `row.Settled` is true. Both policies can only
narrow the static field declarations and fail closed if an unknown field key
is referenced.

<!-- source: testdata/docs/orders/orders.go | func orders -->
```go
func orders(current func(context.Context) Membership) flint.Registration {
    allow := func(ctx context.Context, op resource.Operation, row *Order) error {
        m := current(ctx)
        if !m.valid() || (row != nil && row.OrganizationID != m.OrganizationID) {
            return resource.ErrForbidden
        }
        if op == resource.List || op == resource.Export || (op == resource.Update && row != nil) {
            return nil
        }
        return resource.ErrForbidden
    }
    return flint.Model(flint.Resource[Order]{
        Key: "orders", Title: "Orders",
        Fields: []flint.Field{
            fields.Text("customer", "Customer", fields.Sortable(), fields.Searchable()),
            fields.Text("item", "Item"),
            fields.Text("note", "Note", fields.Editable(), fields.HideOnIndex()),
            fields.Integer("cost", "Cost", fields.Editable(), fields.Sortable()),
            fields.Integer("margin", "Margin"),
            fields.Boolean("settled", "Settled"),
        },
        Concurrency:  flint.Concurrency{RevisionColumn: "revision"},
        Presentation: resource.Presentation{LazyDetail: true},
    }, flint.ModelOptions[Order]{
        Scope: func(ctx context.Context, q *model.Builder[Order]) *model.Builder[Order] {
            m := current(ctx)
            if !m.valid() {
                return q.WhereRaw("1 = 0")
            }
            return q.WhereEq("organization_id", m.OrganizationID)
        },
        Authorize: allow,
        AuthorizeFields: func(ctx context.Context) (resource.FieldPolicy, error) {
            switch current(ctx).Role {
            case "accountant":
                return resource.AllFields(), nil
            case "manager":
                return resource.AllFields().Hide("cost", "margin"), nil
            default:
                return resource.NoFields(), resource.ErrForbidden
            }
        },
        AuthorizeRecordFields: func(_ context.Context, row Order) (resource.FieldPolicy, error) {
            if row.Settled {
                return resource.AllFields().ReadOnly("cost"), nil
            }
            return resource.AllFields(), nil
        },
        History: flint.History[Order]().Fields("customer", "item", "note", "cost", "margin").
            AuthorizeView(func(ctx context.Context, row Order) error {
                return allow(ctx, resource.List, &row)
            }).Scope(func(_ context.Context, row Order) (string, error) {
            return scope(row.OrganizationID), nil
        }),
        Export: flint.Export[Order]().Fields("customer", "item", "cost", "margin").Formats(excel.CSV, excel.XLSX).
            Authorize(func(ctx context.Context) error {
                return allow(ctx, resource.Export, nil)
            }),
    })
}
```

`HideOnIndex` keeps `note` out of the initial list while keeping it readable in
the lazy detail and editor. Hidden fields are omitted from the descriptor and
row payloads, rejected as sorts or filters with HTTP 400, and rejected on write
with HTTP 422 without disclosing whether the field exists. Read-only fields
(such as `cost` on a settled order) remain visible but reject edits with HTTP
422 (`field_readonly`).

## One policy across downloads, history, and extensions

- **Downloads.** The [export declaration](resource-export.md) lists all
  exportable fields once. Flint intersects them with `AuthorizeFields` per
  request: a manager receives only `customer` and `item`, and asking for
  `["cost"]` or sorting by `cost` returns HTTP 400.
- **History.** The [journal](resource-history.md) records the complete audit
  trail on the server, while reading history filters diffs, current values, and
  restorable fields through `AuthorizeFields` and `AuthorizeRecordFields`. A
  manager sees note edits on `/office/orders/1` without seeing cost or margin
  changes made by an accountant on the same order.
- **Transfers.** The journal policy checks the resource key, the original
  organization on the event, and the current owner of the order. Moving an
  order makes its previous snapshots unavailable in both organizations.
- **Extensions and Role Preview.** Downstream modules can further narrow field
  access through `ResourceExtension.NarrowFields` and `NarrowRecordFields`.
  When using [built-in Access](access.md), call `flint.Can(ctx, "orders.finance")`
  inside `AuthorizeFields` so Role Preview narrows fields automatically.

For a custom write path, keep the same policy in your application and pass
only authorized values to a [standalone form](standalone-forms.md).
