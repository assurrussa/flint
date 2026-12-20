# Show different order fields to managers and accountants

Two organizations use the same orders table. A manager can edit a delivery
note. An accountant can also review costs and margins and correct the cost.
A user in either role can only open orders in their own organization.

| Signed in at West | Visible in a list or download | Editable | URL |
| --- | --- | --- | --- |
| Manager | Customer, item | Note | `/office/orders` |
| Accountant | Customer, item, cost, margin | Note, cost | `/office/accounting-orders` |

A note loads when someone opens the record. West's prices stay out of the
manager's entire response, including hidden values. East's orders stay out
of both responses.

<details lang="ru">
<summary>Как ограничить видимость полей и заказов по ролям и организациям</summary>

Для одной таблицы заказов объявите два ресурса. Менеджеру доступны покупатель,
товар и примечание. Бухгалтер также видит себестоимость и маржу. Приложение
определяет организацию и роль по проверенной учётной записи. Ограничьте
строки в `Scope` и проверяйте операцию в `Authorize`. Включайте в историю и
выгрузки только доступные поля.

</details>

## Run the example

From a Flint checkout, run the [HTTP tests](../testdata/docs/orders/orders_test.go)
against temporary SQLite databases for both embedded clients.

```sh
go test -race -count=1 -v ./testdata/docs/orders
```

The complete [Go example](../testdata/docs/orders/orders.go) uses the
site's Laravel guard. Copy it into your app and supply a directory lookup.
Use your own login and [staff admission rules](authorization.md).
If your application already registers a panel, add the two registrations
to its existing `flint.CRUD` module.

## Resolve the current organization

Here is the model and the result of a successful directory lookup.
Amounts are stored in minor units. Both views use the same revision column.

<!-- source: testdata/docs/orders/orders.go | type Order | type Membership -->
```go
type Order struct {
    ID, OrganizationID, Revision int64
    Customer, Item, Note         string
    Cost, Margin                 int64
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
admission, navigation and row checks in a request. Return `Membership{}, nil`
when a user does not belong to the organization. A missing membership,
invalid organization or unknown role returns 403. If the lookup fails,
return `Membership{}, err` with the directory error. Flint returns 503.
Neither response includes order data. A new request checks membership again.

## Declare the fields each role can receive

The example maps each role to one resource key. The query scope restricts
rows before counting or paginating them. The operation policy also checks
the role and the current record. Both URLs work with the same Laravel model.

<!-- source: testdata/docs/orders/orders.go | func orders -->
```go
func orders(key, title string, current func(context.Context) Membership) flint.Registration {
    columns := []flint.Field{
        fields.Text("customer", "Customer"),
        fields.Text("item", "Item"),
        fields.Text("note", "Note", fields.Editable(), fields.HideOnIndex()),
    }
    download := []string{"customer", "item"}
    if key == accountingOrders {
        columns = append(columns,
            fields.Integer("cost", "Cost", fields.Editable()),
            fields.Integer("margin", "Margin"),
        )
        download = append(download, "cost", "margin")
    }
    allow := func(ctx context.Context, op resource.Operation, row *Order) error {
        m := current(ctx)
        if m.resource() != key || (row != nil && row.OrganizationID != m.OrganizationID) {
            return resource.ErrForbidden
        }
        if op == resource.List || op == resource.Export || (op == resource.Update && row != nil) {
            return nil
        }
        return resource.ErrForbidden
    }
    return flint.Model(flint.Resource[Order]{
        Key: key, Title: title, Fields: columns,
        Concurrency:  flint.Concurrency{RevisionColumn: "revision"},
        Presentation: resource.Presentation{LazyDetail: true},
    }, flint.ModelOptions[Order]{
        Scope: func(ctx context.Context, q *model.Builder[Order]) *model.Builder[Order] {
            m := current(ctx)
            if m.resource() != key {
                return q.WhereRaw("1 = 0")
            }
            return q.WhereEq("organization_id", m.OrganizationID)
        },
        Authorize: allow,
        History: flint.History[Order]().Fields(append(download, "note")...).
            AuthorizeView(func(ctx context.Context, row Order) error {
                return allow(ctx, resource.List, &row)
            }).Scope(func(_ context.Context, row Order) (string, error) {
            return scope(row.OrganizationID), nil
        }),
        Export: flint.Export[Order]().Fields(download...).Formats(excel.CSV, excel.XLSX).
            Authorize(func(ctx context.Context) error {
                return allow(ctx, resource.Export, nil)
            }),
    })
}
```

`HideOnIndex` keeps the note out of the initial list. It is still readable
in the detail response and the form. For confidential fields, leave the
declaration out of the manager resource entirely. The server then rejects
a forged cost, margin or organization change. Neither view accepts create,
delete or restore requests.

## Keep downloads and revisions separate

- **Downloads.** The [export declaration](resource-export.md) includes
  the list keys allowed for that role. A manager who asks for `["cost"]`
  receives HTTP 400. The test reads both CSV and XLSX back and checks the
  rows and columns.
- **History.** Each [journal](resource-history.md) entry belongs to the
  resource that made the change. A manager sees the note revisions saved
  through Orders. The accountant sees the revisions saved through Accounting.
  For a combined timeline, have the host project safe fields explicitly.
- **Transfers.** The journal policy checks the resource key, the original
  organization on the event and the current owner of the order. Moving an
  order makes its previous snapshots unavailable in both organizations.

The example uses a host directory with one active role per organization.
For permissions assigned inside the panel, see [roles and permissions](access.md).
For a custom write path, keep the same policy in your application and pass
only authorized values to a [standalone form](standalone-forms.md).
