# Menus and breadcrumbs

Give each screen a stable destination ID. A destination lets the server
connect a sidebar item, navigation search, a breadcrumb and a dashboard link
to the same page. Changing the panel prefix then updates all of them.
For a page reached from a list, [link the detail back to its parent](#keep-a-detail-page-out-of-the-sidebar).

## Add a menu item

Use `Menu` on a GET page and set its icon after declaring the menu entry.
The [Support example](first-panel.md) uses the built-in text page.

```go
flint.Get("/support", help).Renders(flint.InfoPage).
    Menu("support", "Support").Icon("document")
```

`flint.Shell` already includes `Sidebar`, `Breadcrumbs` and `Search`.
If you compose modules individually, install the ones you need.

## Group visible pages

To group custom routes in the sidebar menu, declare a heading with
`flint.MenuGroup` and attach the links with `Under`. The application supplies
the handlers and the [policy for both routes](routing.md#group-routes-and-enforce-a-policy).

```go
reports := flint.Module{
    ID: "office.reports",
    Navigation: []flint.Navigation{flint.MenuGroup("reports", "Reports")},
    Routes: flint.Prefix("/reports",
        flint.Get("/sales", sales).Renders(flint.InfoPage).
            Menu("sales", "Sales").Under("reports"),
        flint.Get("/returns", returns).Renders(flint.InfoPage).
            Menu("returns", "Returns").Under("reports"),
    ).Policy(viewReports),
}
```

The heading disappears if none of its children are visible to the viewer.
Use a regular destination for a parent that has a page of its own.

## Keep a detail page out of the sidebar

For a hidden detail page with a breadcrumb link back to its parent,
register the list with `Menu` and the detail with
`Child(parent, id, title)`. The first argument is the parent's menu ID.
This group applies the same policy to both routes.

```go
routes := flint.Prefix("/sales",
    flint.Get("/", sales).Renders(flint.InfoPage).Menu("sales", "Sales"),
    flint.Get("/today", today).Renders(flint.InfoPage).
        Child("sales", "sales.today", "Today"),
).Policy(viewSales)
```

Open `/admin/sales/today`. The breadcrumb reads **Home → Sales → Today**.
Sales stays active in the sidebar. In a custom handler, use
`back := flint.PanelBack(r)` and show the return link only when
`back.URL != ""`. It points to the nearest permitted ancestor with a link.
Mounting the panel at `/office` changes the parent URL to `/office/sales`.

A parent controls placement. It never grants access to a child. Give an
editor its own write policy when it needs one. The [posts example](../testdata/docs/office/posts.go)
and [test](../testdata/docs/office/posts_test.go) check a hidden form,
its parent link and a denied direct visit on both clients.

## Return to the same list

Use `KeepQuery` on a static GET destination to remember a selection.

```go
flint.GetGrid("/posts", index).Menu("posts", "Posts").KeepQuery("page", "sort")
```

From `/office/posts?page=2&sort=title&debug=1`, a [named link](routing.md#generate-urls)
to a direct child carries `page=2&sort=title`. The breadcrumb, `PanelBack`
and the built-in form's return visit point to that same selection. Explicit
target parameters take priority. The sidebar, search results and writes
keep their normal URLs. A hidden or denied parent never passes its query
to a different ancestor.

Keep only public selection keys. Validate their values on every request.
Flint derives the destination from the authorized navigation tree.

## Translate and order a destination

Use `WithNavigation` in place of `Menu` when you need titles in multiple
languages or an explicit order. In this version of the reports module,
`Parent` refers to the same group ID that you would pass to `Under`.
Keep the access check on the routes.

```go
translated := flint.Module{
    ID: "office.reports",
    Navigation: []flint.Navigation{flint.MenuGroup("reports", "Reports")},
    Routes: flint.Prefix("/reports",
        flint.Get("/sales", sales).Renders(flint.InfoPage).
            WithNavigation(flint.Navigation{
                ID: "sales", Title: "Sales", Parent: "reports", Order: 20,
                Titles: map[string]string{"ru": "Продажи"}, Icon: "document",
            }),
    ).Policy(viewReports),
}
```

Use the same ID from a [dashboard shortcut](navigation.md) or
[header link](modules-and-slots.md). Supply a count with
[NavigationBadges](modules-and-slots.md#sidebar-icons-counts-and-labels). Compute
counts for the current viewer to avoid disclosing hidden records.

## Search and permissions

Navigation search discovers authorized destinations. To return records
as well, opt into [record navigation](navigation.md). To search
your own service, supply a search provider from a module and scope its
results before returning them. A custom title, ID or icon never replaces a
[server-side policy](authorization.md).


## Record navigation and dashboard widgets

Add `flint.RecordNavigation` and `flint.DashboardWidgets` alongside the existing
`flint.StandardModules()`. Both are optional. Add [Workspace](datagrid-advanced.md)
to persist favorites, recent records and dashboard layout across browsers.
Run the host's migrations when adding Workspace. Without either extension
the navigation search and the original resource links still work.

The [starter configuration](../examples/starter/bootstrap/workspace.go)
enables these extensions by default. Set `FLINT_WORKSPACE=false` to omit them
from the starter. This retains saved settings. The Go application controls
which resources and widgets participate. Both clients use the same contracts.

### Place resources in the sidebar

Set `resource.Navigation` on a resource before calling `flint.Model`. CRUD
already provides the list URL, title and list policy. With the default
placement, links appear under Home in registration order.

For example, add a Catalog heading and place an existing product list under
it. Register this module alongside `flint.StandardModules()`. Use the same
parent ID for other lists in the group.

```go
func Catalog(products flint.Resource[Product], policy flint.Resource[Product]) flint.Module {
    const group = "host.catalog"
    products.Navigation = resource.Navigation{Parent: group, Icon: "package", Order: 10}
    return flint.Module{
        ID: group,
        Navigation: []flint.Navigation{flint.MenuGroup(group, "Catalog")},
        Resources: []flint.Registration{flint.Model(products.WithOptions(policy))},
    }
}
```

`Parent` accepts an existing destination ID. To put a photo resource under
Products, set `Parent: flint.ResourceDestination("products")`. Flint rejects
unknown parents and cycles at startup. Smaller `Order` values come first,
zero uses the registration position, and the destination ID breaks ties.

`Hidden: true` removes a link from the sidebar and page search. Authorized
users can still open the list and see it in breadcrumbs on create and edit
pages. Each resource keeps its own access policy regardless of its parent.
An inaccessible parent drops out of the trail, and a group with no visible
links disappears from the sidebar.

### Search, favorites and shortcuts

```go
flint.RecordNavigation(flint.RecordNavigationOptions{
    Resources:     []string{"products", "sellers"},
    BadgeInterval: 60 * time.Second,
})
```

Use the stable keys from your resource declarations. Ctrl/⌘ K opens the page
search. Typing adds matching records grouped by resource. The server reuses
the list policy, scope, visible rows and configured search filter. Declare
`fields.Searchable()` on readable fields. A resource without a search filter
still supports recent records. Each search returns at most five records
per resource and 25 overall. The result label uses the presentation title
field, the first readable text field visible in details or the record ID.
Opening a result renders the existing list and detail panel, including for
users with no edit access.

The empty search shows the last 15 records opened in a preview or edit form.
Personal history stores keys and IDs. The server resolves them again and omits
inaccessible or removed records. Pin a sidebar link using the star next to
its label. Favorites only include links in the current menu. Read-only role
previews have page search without private history, widgets or settings.

Use Alt N to activate the current list's New record link, Ctrl/⌘ S to submit
an available form, Esc to close the active dialog and ? for shortcut help.
The shortcuts respect the active dialog, text editors and composition input.

#### Live sidebar badges

Install [NavigationBadges](modules-and-slots.md#sidebar-icons-counts-and-labels) first.
The interval defaults to zero, leaving updates manual. With polling enabled,
choose between five seconds and one day. The starter reads
`FLINT_BADGE_INTERVAL` in seconds. Hidden pages defer refresh until visible.

A host WebSocket subscription can trigger an update after an application event.
Its callback only signals a refresh. The server supplies the new badge data.

```js
window.dispatchEvent(new Event('flint:refresh-badges'))
```

Alternatively call the SDK's `refreshNavigationBadges()` directly. The panel
does not open a second socket or require a realtime provider.

### Dashboard providers

Import `github.com/assurrussa/flint/dashboard` and collect the declarations
in one `flint.DashboardWidgets` module. Add it alongside `flint.Dashboard()`
or the preset that already supplies the dashboard. Neither the builders nor
the default resource links require Workspace.

```go
func Widgets() flint.Module {
    return flint.DashboardWidgets(
        dashboard.Metric("product-count", "Total products").
            Titles(map[string]string{"ru": "Всего товаров"}).
            ForResource("products").Count(),
        dashboard.Actions("quick-actions", "Quick actions").Items(
            dashboard.Create("products", "Add product",
                dashboard.Labels(map[string]string{"ru": "Добавить товар"})),
            dashboard.Link(flint.ResourceDestination("products"), "All products"),
        ),
    )
}
```

Each builder takes a stable unique key and a default title. Add a data
source to finish the declaration. Metrics occupy three of the twelve
columns, lists and activity feeds occupy twelve, and other widgets occupy
six. Override the width with `.Span(1)` through `.Span(12)`. When writing a
`dashboard.Widget` literal, set `Span` explicitly.

At startup the panel checks up to 100 widgets,
including existing struct literals. Keys must be nonblank UTF-8 strings of up
to 256 bytes without control characters. Keep them short. [Workspace](datagrid-advanced.md)
stores order, hidden keys and optional width overrides together. Both the
submitted JSON and the merged, normalized value must fit within 65,535 bytes.

Each builder method returns a copy. The final call produces a
`dashboard.Widget`, so keyed struct literals and builder declarations
can share one registration. Keep the original keys and registration order
to preserve saved layouts. Adding empty states requires no database migration.

| Declaration | Data |
| --- | --- |
| `Metric(...).ForResource(key).Count()` | Exact number of active records visible to the viewer |
| `Metric(...).Value(fn)` | Host-formatted text, such as a monetary value |
| `Actions(...).Items(...)` | One or more shortcuts to panel pages |
| `Chart(...).Rows(fn)` | Numeric points in the supplied order |
| `Distribution(...).Rows(fn)` | Labeled numeric values displayed as bars |
| `List(...).Rows(fn)`, `Activity(...).Rows(fn)` | Labeled rows with optional details and destinations |
| `Monitor(...).Rows(fn)` | Status text or numeric readings |

#### Data and permissions

`ForResource(key)` requires a visible navigation destination for the resource.
An optional `Authorize(func(*web.Request) error)` can further restrict any
widget. Flint checks both before loading data. A shortcut from
`Link(destinationID, label)` uses the URL of a visible menu item under the
configured panel prefix. Supply its ID, such as `flint.ResourceDestination("products")`.
Paths and external URLs are invalid. `Create(resourceKey, label)` also checks
create permission and opens the ordinary form. Unavailable shortcuts disappear
individually. A group with no remaining actions disappears as well.

`Count()` calls `flint.From(r).Records().Count(r, key)`. This read requires a
verified principal. Use `Config.Authorize` for shared admission or
let built-in Access handle admission. The query applies the resource's
list permission, host scope and access grants, excluding records in the trash.
It counts the default unfiltered list without loading rows or relationships.
The result is exact with counted, simple and cursor pagination. Define
visibility with predicates in `flint.Resource[T].Scope`. Leave `Limit` and `Offset`
to pagination so the count and the list cover the same records.

For custom metrics and filtered aggregates, pass
`func(*web.Request) (string, error)` to `Value`. For row widgets, pass
`func(*web.Request) ([]flint.WidgetItem, error)` to `Rows`. **The host must
scope these queries to the viewer.** A visible destination alone cannot
restrict a query. The [starter](../examples/starter/bootstrap/workspace.go)
shows how to group categories by status and limit activity to changes in the
current team's recent categories.

Providers run only on dashboard requests outside role preview. Returning
`resource.ErrForbidden` omits the widget. Other loader errors show a local
failure message without exposing the source error or partial data. Personal
layout controls display only. A hidden widget can still load data. Choose
**Arrange widgets** to preview changes and **Save** to persist the current
order and hidden keys.

#### Arrange the dashboard for order entry or processing

Use the independent starter with the catalog, Access and Workspace enabled.

| Task | Dashboard layout | Where to start |
| --- | --- | --- |
| Take a new order on a phone | Keep **Quick actions** above the chart, as in the starter. | **New order** opens the creation form. |
| Review incoming orders | Move **Orders by status** up in **Arrange widgets** and choose **Save**. | **Draft** opens the [filtered order list](datagrid-advanced.md#switch-between-order-statuses). |
| Find an order regardless of status | Keep the **Total orders** metric visible. | Select the number to open the list without a status filter. |

Each person can save a different order. Changing the starter's default
leaves saved layouts intact. Use **Reset widgets** to return to the default
for your account. Keep widget keys stable when adjusting the defaults.

The chart and the four most recent orders (by descending ID) require
permission to list all orders. Both read active orders on the catalog
connection. Moving a shortcut never changes permission to use it.

Use named fields for `flint.WidgetItem` literals. The optional `Details`
map localizes `Detail` just as `Labels` localizes `Label`. Both clients
fall back to the original text when a translation is missing.

![Dashboard in the React starter](starter-dashboard-react.png)

[See the same dashboard on a phone in Vue dark mode](starter-dashboard-mobile-vue.png).

#### Empty states

Use `EmptyState` on `Activity`, `List`, `Chart`, `Distribution` or `Monitor`
to explain what belongs in an empty widget. The starter uses the same
scoped `categoryActivity` loader for both languages.

```go
dashboard.Activity("category-activity", "Recent category changes").
    Titles(map[string]string{"ru": "Изменения категорий"}).
    Span(6).ForResource("categories").
    EmptyState("No category changes yet", map[string]string{
        "ru": "Изменений категорий пока нет",
    }).
    Rows(categoryActivity)
```

Flint shows this message only after a successful load with no value and
no visible rows. The same rule applies when every link was filtered out.
Write a neutral message that makes sense in either case. A count of zero
still displays **0**. Errors and denied widgets follow the access rules above.

Pass `nil` for translations to use one message in every language. Flint
checks that the base text is nonblank at startup. The clients display plain
text in the active language and fall back to the base text. Omitting
`EmptyState` keeps the standard “No data yet.” message.

**Upgrading Go applications.** The optional `EmptyState *flint.WidgetEmptyState`
field extends `dashboard.Widget`. Convert positional literals of that
struct to named fields before upgrading. Existing keyed literals, builder
calls and loader signatures need no changes.

Custom clients can read the optional `emptyState.text` and
`emptyState.translations` on a dashboard widget. Older clients ignore
the field and use their standard message. Rebuild with the current SDK
to display custom messages. New clients retain the standard message when
connected to older servers.

#### Personal widget widths

Register one Workspace module. With `flint.Workspace()`, users can arrange
and hide widgets. To also let them resize cards, use this registration in
its place alongside your dashboard and widgets.

```go
flint.Workspace(flint.WorkspaceOptions{
    DashboardWidths: true,
})
```

Open **Arrange widgets** to preview changes. Choose a width from 1 to 12
columns or keep **Auto** to follow the application's default. Selecting 3
explicitly pins the card to three columns even if the developer later
changes `.Span(3)` to `.Span(6)`. At viewport
widths up to 60rem cards use half a row, and at 42rem or less a full row.

Use **Tab** to reach each control and **Enter** or **Space** to activate
a move button. Focus follows the widget. At the start or end of the list
it moves to the remaining enabled arrow.

**Save** applies order, visibility and widths to your account together.
With widths enabled, choose **Cancel**, press **Escape** in the editor
or close it to discard the draft. An open width picker handles Escape first.
With the original `flint.Workspace()`, closing the editor keeps the draft
on the current page. **Reset widgets** restores the original layout for
all available widgets in the draft.
Hiding a card keeps its width. Editing or resetting the layout while a
module or permission is unavailable preserves that card's saved settings.
If saving fails, the editor keeps the draft and focuses the error message
unless you have already moved focus outside the editor.
If another tab has saved a newer layout, reload to review it before editing
again.

![Previewing a six-column metric and nine-column actions in React](starter-dashboard-widths-react.png)

[View the width picker on a phone in Vue dark mode](starter-dashboard-widths-mobile-vue.png).

Custom clients should enable width controls only when the dashboard sends
`workspace.dashboardWidths: true`. Keep each widget's `span` as its default.
Send the complete map of explicit overrides in `value.spans` with the usual
`order`, `hidden` and revision at `workspace.url`. For example,
`{"product-count":6}` pins one card. Include saved overrides for temporarily
unavailable cards. An empty map clears all overrides. Omitting the field
preserves them, so older clients can still save order and visibility.
When widths are disabled, omit `spans` entirely. The server hides saved
overrides and rejects any attempt to replace them, including an empty map.
Each list or map accepts up to 100 keys. Invalid or oversized layouts
return HTTP 422 without truncation. A stale revision returns HTTP 409.

Rebuild custom clients with the updated SDK to use width controls.
For rolling updates, deploy the compatible server to every replica with
widths disabled before enabling them. In the starter, set
`FLINT_DASHBOARD_WIDTHS=false` for that first step or to roll back the UI.
Leave the compatible server in place to retain saved widths. The starter
enables widths by default when `FLINT_WORKSPACE` is enabled.
