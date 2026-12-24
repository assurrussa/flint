# Recipes for host applications

Choose the smallest integration that satisfies the screen. A panel can
mix any of these approaches under the same login, menu and layout.

## Publish posts in a blog

Keep the existing post model, request validation and publishing use cases.
Give authors an index and a form. Offer trash and restore as separate
commands with their own grants.

1. [Declare routes](forms.md#mount-a-module) for the four write operations.
2. [Scope the query](grids.md#page-a-laravel-query) to the current author before pagination.
3. [Validate requests](authorization.md) and compare revisions before changing a row.
4. [Test the complete journey](forms.md#verify-the-post-lifecycle) with another author and a stale draft.

Use [formatted messages](../examples/starter/README.md#edit-a-formatted-message)
if the content needs the model-backed article editor and private attachments.
They are a separate use case from personal posts.

## Build a CRM contact screen

Start with the application's contact model and migrations. Use a resource
for ordinary fields, record views and lists. Keep account changes and
other commands that require special policies in their authoritative service.

1. Declare the readable and editable fields and [scope the list](fields-and-files.md) to the organization.
2. Use [related records](relations.md) to pick assigned staff. When a legacy join table has no revision, check [the snapshot approach](relations.md#edit-without-a-revision-column).
3. Use a [delegated profile](admin-invitations-and-profiles.md) when staff can edit only specific profile fields.
4. Verify that a different organization cannot read a record, resolve its label or submit a change by ID.

## Manage a shop catalog

The [Laravel resource app](../examples/laravel-resource/README.md) owns
the schema. Trace the [product model](../examples/laravel-resource/models/product.go)
to its [resource definition](../examples/laravel-resource/admin/products.go).
Use native relationships for the category and the server policy for each
operation.

- [Assign a seller and several products](../examples/starter/README.md#build-a-product-collection).
- [Build an order](../examples/starter/README.md#build-an-order) with reactive line items.
- [Save one section](resource-forms.md#save-one-section-at-a-time) while keeping other edits in draft.
- [Review history](actions-and-data.md) before restoring a previous value.

## Add an operations dashboard

A dashboard can live in an existing site with no resource registrations.
[Install the shell](first-panel.md) and add [authorized metrics](ui-components.md).
Keep queue execution and workflow state with Laravel. The [queue monitor](monitoring-and-observability.md)
and [workflow monitor](monitoring-and-observability.md) expose what operators can inspect.

## Reuse a feature in another application

Begin with a [module](modules-and-slots.md#choose-what-a-module-owns) and give each
host control over its dependencies. The [catalog package](modules-and-slots.md)
shares one feature. The [back office example](recipes.md) shares a
larger panel while leaving both sites in control of their own lifecycle.
Test a disabled feature with retained database rows before shipping.


## Share a whole panel across Laravel Go applications

A team can release a Go module that assembles a panel. Each host imports its
constructor, supplies its own typed model and policies, and mounts the result
in its Laravel app. The [sample package](../testdata/backoffice/panel/panel.go)
has its own [go.mod](../testdata/backoffice/panel/go.mod). It uses Flint's
embedded React and Vue clients, so hosts need only Go to serve it.

The package owns the dashboard, navigation, search, localized guide, item
list and form, project appearance, language, personal theme and workspace.
The application owns its login, admission policy, Laravel model, migration
and the rows that may appear or change.

| Host | Site and login | Panel | Model and columns | Local rules |
| --- | --- | --- | --- | --- |
| [Shop](../testdata/backoffice/shop/host.go) | `/store`, `/store/login` | `/office` | `Product` reads `shop_products.title` and `revision` | Team 1, list and update |
| [Warehouse](../testdata/backoffice/warehouse/host.go) | `/depot`, `/depot/login` | `/ops` | `Stock` reads `inventory.caption` and `version` | Warehouse 8, list only, optional local column |

### Install and extend

Use an ordinary versioned import of your package. The example module path
`example.test/backoffice` is local to the test. In the shop, `cfg` contains
the panel prefix, client and site URLs. The host supplies `verifyOwner`.
The fixtures compare the Laravel namespace and a fixed account ID. A real
host checks its own directory. Only a verified owner can receive the
initial access management grant. Return the exact `access.ErrDenied`
sentinel for a non-owner to let Access check membership. Propagate directory failures
so a lookup outage cannot grant admission through stored membership.

```go
access := backoffice.Staff(verifyOwner)
panel := backoffice.New(cfg, backoffice.Binding[Product]{
    NameColumn: "title", RevisionColumn: "revision",
    Scope: func(_ context.Context, q *model.Builder[Product]) *model.Builder[Product] {
        return q.WhereEq("team", 1)
    },
    Authorize: func(_ context.Context, op resource.Operation, _ *Product) error {
        if op == resource.List || op == resource.Update {
            return nil
        }
        return resource.ErrForbidden
    },
}, access)
return panel.Run(options)
```

Create the panel once per Laravel application. `panel.Run` registers it
and starts the Access runtime for HTTP serving. The test supplies
`options.Packages` directly and controls Access startup and cleanup.
Use `panel.URL("/items")` in
host links. Keep `items` and `name` stable across releases so settings can
follow the list when its mount point changes. The physical column names and
scope come from trusted Go code. A role grant still needs approval from the
model policy.

For a host-specific column, pass an extra module to the constructor. This
is the warehouse extension.

```go
local := flint.Module{ID: "warehouse.fields", ResourcePatches: []flint.ResourcePatch{
    flint.ExtendResource[Stock]("items", func(x *flint.ResourceExtension[Stock]) {
        x.Fields = append(x.Fields, fields.Integer("warehouse", "Warehouse"))
    }),
}}
```

Omit the module to hide the column. The native scope still limits results to
warehouse 8 and the host keeps the stored warehouse value.

### Reproduce the upgrade

Run `sh scripts/test-backoffice.sh` from the repository root with Go and
Python 3. The [runner](../scripts/test-backoffice.sh) publishes two panel
versions and the current Flint library to a disposable local Go proxy. It
creates two separate host modules, with workspaces disabled and no
`replace` directives. Both use the same Flint artifact throughout.

1. The [1.0 fixture](../testdata/backoffice/previous/panel.go) installs the
   panel in each host, migrates a fresh SQLite file per client, assigns
   editor and reader roles, saves preferences and updates a shop record.
2. The runner upgrades only the panel dependency to 1.1 and recompiles.
   The new binary opens the same database, runs migrations and checks
   the new searchable column and localized guide.
3. The [contract test](../testdata/backoffice/contract_test.go) remounts at
   `/`, `/office` and `/ops`. It checks links, role and preference isolation,
   appearance, failed direct writes, stale revisions and the warehouse
   extension switched off and on again.

The test uses Laravel's `ActingAs` to supply verified host identities and
checks the Inertia responses of both embedded clients. It does not enter a
password or run browser JavaScript. For the separate custom-client package
and browser scenario, see [Catalog](modules-and-slots.md).
