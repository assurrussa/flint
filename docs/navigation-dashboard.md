# Record navigation and dashboard widgets

Add `flint.RecordNavigation` and `flint.DashboardWidgets` alongside the existing
`flint.StandardModules()`. Both are optional. Add [Workspace](workspace.md)
to persist favorites, recent records and dashboard layout across browsers.
Run the host's migrations when adding Workspace. Without either extension
the navigation search and the original resource links still work.

The [starter configuration](../examples/starter/bootstrap/workspace.go)
enables these extensions by default. Set `FLINT_WORKSPACE=false` to omit them
from the starter. This retains saved settings. The Go application controls
which resources and widgets participate. Both clients use the same contracts.

## Search, favorites and shortcuts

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

### Live sidebar badges

Install [NavigationBadges](modules.md#sidebar-icons-counts-and-labels) first.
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

## Dashboard providers

Import `github.com/assurrussa/flint/dashboard` and collect the declarations
in one `flint.DashboardWidgets` module. Add it alongside `flint.Dashboard()`
or the preset that already supplies the dashboard. Neither the builders nor
the default resource links require Workspace.

```go
func Widgets() flint.Module {
    return flint.DashboardWidgets(
        dashboard.Metric("product-count", "Total products").
            Titles(map[string]string{"ru": "Всего товаров"}).
            Span(3).ForResource("products").Count(),
        dashboard.Actions("quick-actions", "Quick actions").Span(6).Items(
            dashboard.Create("products", "Add product",
                dashboard.Labels(map[string]string{"ru": "Добавить товар"})),
            dashboard.Link(flint.ResourceDestination("products"), "All products"),
        ),
    )
}
```

Each declaration needs a stable unique key, a default title, a width of
1–12 columns and a data source. At startup the panel checks up to 100 widgets,
including existing struct literals. Keys must be nonblank UTF-8 strings of up
to 256 bytes without control characters. Keep them short. [Workspace](workspace.md)
stores order and hidden keys together. Both the submitted JSON and its
normalized representation must fit within 65,535 bytes.

Each builder method returns a copy. The final call produces a
`flint.DashboardWidget`, so existing struct literals and new declarations
can share one registration. Keep the
original keys and registration order when converting an application. Saved
layouts continue to work with both embedded clients without a migration or
a client rebuild.

| Declaration | Data |
| --- | --- |
| `Metric(...).ForResource(key).Count()` | Exact number of active records visible to the viewer |
| `Metric(...).Value(fn)` | Host-formatted text, such as a monetary value |
| `Actions(...).Items(...)` | One or more shortcuts to panel pages |
| `Chart(...).Rows(fn)` | Numeric points in the supplied order |
| `Distribution(...).Rows(fn)` | Labeled numeric values displayed as bars |
| `List(...).Rows(fn)`, `Activity(...).Rows(fn)` | Labeled rows with optional details and destinations |
| `Monitor(...).Rows(fn)` | Status text or numeric readings |

### Data and permissions

`ForResource(key)` requires a visible navigation destination for the resource.
An optional `Authorize(func(*web.Request) error)` can further restrict any
widget. Flint checks both before loading data. A shortcut from
`Link(destinationID, label)` uses the URL of a visible menu item under the
configured panel prefix. Supply its ID, such as `flint.ResourceDestination("products")`.
Paths and external URLs are invalid. `Create(resourceKey, label)` also checks
create permission and opens the ordinary form. Unavailable shortcuts disappear
individually. A group with no remaining actions disappears as well.

`Count()` calls `flint.From(r).CountRecords(r, key)`. This read requires a
verified principal. Use `Config.AuthorizePrincipal` for shared admission or
let built-in Access handle admission by omitting both authorization callbacks.
The HTTP-only `Config.Authorize` callback disables direct counts even with
Access enabled, so the metric is hidden. The query applies the resource's
list permission, host scope and access grants, excluding records in the trash.
It counts the default unfiltered list without loading rows or relationships.
The result is exact with counted, simple and cursor pagination. Define
visibility with predicates in `ModelOptions.Scope`. Leave `Limit` and `Offset`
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

![Dashboard in the host-authenticated React starter](starter-dashboard-react.png)

[See the same dashboard on a phone in Vue dark mode](starter-dashboard-mobile-vue.png).
