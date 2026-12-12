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

```go
flint.DashboardWidgets(flint.DashboardWidget{
    Key: "shortcuts", Kind: flint.ActionsWidget, Span: 6,
    Title: "Quick actions", Titles: map[string]string{"ru": "Быстрые действия"},
    Load: func(*web.Request) (flint.WidgetData, error) {
        return flint.WidgetData{Items: []flint.WidgetItem{
            {Label: "New product", Destination: flint.ResourceDestination("products"), Create: true},
        }}, nil
    },
})
```

Configure each widget with a unique key, title, span of 1–12 columns and
a request-scoped loader. An optional `Destination` on the widget requires an
authorized sidebar destination. An optional `Authorize` callback can further
restrict access. The application must scope every metric, list and event
to its viewer. Authorized item destinations become links. A create shortcut
additionally checks the resource create policy. An empty action group is omitted.

Use `MetricWidget` with a display `Value`, `ChartWidget` or `DistributionWidget`
with numeric item values and labels, and `ListWidget`, `MonitorWidget` or
`ActivityWidget` for labeled rows and optional detail text. The activity
provider in the host-authenticated starter reads changes to the current team's
recent categories. It uses the application's existing transactional log.

Providers run only for dashboard requests. A provider returning
`resource.ErrForbidden` is omitted. Other returned errors display a local
failure message without exposing the source error. Personal layout only
controls order and visibility. Choosing **Arrange widgets** previews changes,
and **Save** persists the current order and hidden keys.

![Dashboard in the host-authenticated React starter](starter-dashboard-react.png)

[See the same dashboard on a phone in Vue dark mode](starter-dashboard-mobile-vue.png).
