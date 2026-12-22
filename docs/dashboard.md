# Dashboards, search and feedback

A module can add a shortcut, [a metric](#add-a-metric-beside-the-shortcut)
and [search results](#search-your-own-data) to the shared
panel. Keep the underlying data and authorization in the host. Start with
[the small posts module](grids.md#render-the-first-row) in `flint.Shell`.
The shell includes `Dashboard` and `Search`.

![The embedded dashboard showing the host's own shortcut](host-dashboard-react.png)

## Link to an existing page

Use the menu ID as the destination. A shortcut to `"posts"` follows the
configured mount, the title translations and the destination's policy.
It disappears when the underlying page is unavailable. A dashboard
button needs no second route declaration.

## Add a metric beside the shortcut

Use `dashboard.Metric` for a dashboard widget backed by application data.
Import `github.com/assurrussa/flint/dashboard` and return these widgets from
your module's `Widgets` field. The example uses a fixed editorial target.
If teams have different targets, load the current team's value from your
service inside `Value`.

<!-- source: testdata/docs/office/posts.go | func postWidgets -->
```go
func postWidgets(canPublish func(*web.Request) error) []flint.DashboardWidget {
    return []flint.DashboardWidget{
        dashboard.Actions("writing", "Writing").Items(
            dashboard.Link("posts", "All posts"),
        ),
        dashboard.Metric("weekly-goal", "Weekly target").Authorize(canPublish).
            Value(func(_ *web.Request) (string, error) {
                return "3", nil
            }),
    }
}
```

`Authorize` controls who can load the metric. A callback can use the
request's context and verified identity to scope the query. A host policy
still applies to the linked page. Use a stable widget key when users can
save a width or position.

| Data | Builder | Supply |
| --- | --- | --- |
| One number or state | `dashboard.Metric` | `Value` with a loader |
| Active record count | `dashboard.Metric` | `ForResource("products").Count()` with a registered resource |
| Shortcuts | `dashboard.Actions` | `Items` with authorized destinations |
| Chart or distribution | `dashboard.Chart` or `dashboard.Distribution` | `Rows` of `flint.WidgetItem` |
| Recent updates | `dashboard.Activity` or `dashboard.List` | Scoped, bounded rows |
| Application-specific display | `dashboard.Custom[T]` | A matching client extension and a typed loader |

See [dashboard providers](navigation-dashboard.md#dashboard-providers) for
the full set of layouts, permission checks and empty states.

<details lang="ru">
<summary>Как добавить на дашборд виджет с данными приложения</summary>

Чтобы показать редактору число его черновиков, передайте в
`dashboard.Metric` две функции приложения. Первая проверяет право видеть
виджет, вторая получает данные для текущего редактора и возвращает число
в виде строки.

```go
func draftsWidget(
    canRead func(*web.Request) error,
    countDrafts func(*web.Request) (string, error),
) flint.DashboardWidget {
    return dashboard.Metric("my-drafts", "Мои черновики").
        Authorize(canRead).Value(countDrafts)
}
```

Добавьте `draftsWidget(canRead, countDrafts)` в `Module.Widgets`.
В `countDrafts` ограничьте выборку автором и статусом до подсчёта.
Проверьте, что чужой черновик не меняет число, а при отказе
`canRead` функция `countDrafts` вообще не вызывается.

</details>

For a working example, [arrange the starter dashboard for order entry or processing](navigation-dashboard.md#arrange-the-dashboard-for-order-entry-or-processing).
To monitor background work, [show the last worker and scheduler checks](queue-monitor.md#check-the-queue-worker-and-scheduler).

## Search your own data

Press **Ctrl K** or **⌘ K** to search available pages. The shell searches
authorized navigation destinations. To search application records, add
a `flint.SearchProvider` to `Module.SearchProviders`. Scope the query to
the current employee before limiting it. Turn each visible result into
a `flint.SearchItem` and check access again when the result opens.

Start with a shortcut to the hidden creation page. This provider checks
the same publishing policy as the create form and matches its English title.

<!-- source: testdata/docs/office/posts.go | func postSearch -->
```go
func postSearch(canPublish func(*web.Request) error) flint.SearchProvider {
    return func(r *web.Request, query string) ([]flint.SearchItem, error) {
        if err := canPublish(r); err != nil {
            return nil, err
        }
        const title = "New post"
        if !strings.Contains(strings.ToLower(title), strings.ToLower(query)) {
            return nil, nil
        }
        return []flint.SearchItem{{
            ID: "posts.new", Title: title, Group: "Writing",
            URL: flint.PanelURL(r, "/posts/create"),
        }}, nil
    }
}
```

The provider receives a nonempty search term. Keep search read-only. For
a service query, bound the result count and check the viewer's scope
inside the service. Use a safe local URL and plain titles. An inaccessible
provider can return `resource.ErrForbidden` to omit its results. The
destination itself must still reject unauthorized requests.

For model-backed results, opt into
[RecordNavigation](navigation-dashboard.md#search-favorites-and-shortcuts).
For a live count in the sidebar, use
[navigation badges](modules.md#sidebar-icons-counts-and-labels).

<details lang="ru">
<summary>Как искать только доступные сотруднику записи</summary>

Поиск в `flint.Shell` открывает доступные разделы меню. Чтобы добавить в глобальный поиск
записи приложения, зарегистрируйте `flint.SearchProvider` в `Module.SearchProviders`.
Примените ограничения сотрудника к запросу до отбора результатов и возвращайте только
допустимые заголовки и ссылки.

</details>

## Choose the right notification

| Situation | How to deliver it |
| --- | --- |
| A post was saved and the author is still on the page | Set `Success` on the [form](forms.md) or [grid action](grids.md#offer-row-actions). |
| A custom page completes a command | Call the SDK's [`notify`](custom-pages.md#connect-actions-to-the-shell) after the response succeeds. |
| A moderator needs a message they can revisit | Enable [NotificationCenter](notification-center.md) and call `panel.Inbox().Notify` with a verified recipient and a stable event key. |
| An import or export finishes later | Use [background operation notices](notification-preferences.md#send-a-background-operation-notice) and the host's Laravel worker. |

A temporary message never creates an inbox record by itself. Choose the
recipient and decide whether the event needs durable delivery. Never put
a private payload in a notification or badge. Recheck the user's rights
when opening any link.

### Save a post now and announce an export later

Set `Success: "Post created."` on [the post form](forms.md#show-a-form-from-go).
The person submitting it sees a short confirmation. Their inbox count
stays unchanged. When that person requests an export, the application
records the recipient and a stable export ID with the job.

For a persistent message, register `flint.NotificationCenter()` alongside
the posts module and run the [migration](notification-center.md#install).
After committing the export, the worker verifies the recipient again and
calls this function with its Laravel application context.

<!-- source: testdata/docs/office/notifications.go | func ExportReady -->
```go
func ExportReady(ctx context.Context, panel *flint.Panel, recipient flint.Principal, exportID string) error {
    return panel.Inbox().Notify(flint.WithPrincipal(ctx, recipient), flint.InboxMessage{
        IdempotencyKey: "posts.export." + exportID,
        Kind:           "posts.export.ready",
        Title:          "Post export ready",
        Message:        "Open your exports to download the file.",
    })
}
```

Return a delivery failure to the worker and retry with the same export ID.
The [office test](../testdata/docs/office/notifications_test.go) delivers
the event twice, then disables and restores the inbox. Both clients show
one unread message. The application still checks permission to download
the file when it is requested.

## Exercise both roles

Run `go test ./testdata/docs/office` from the repository root. The
[test host](../testdata/docs/office/posts_test.go) mounts the module at
`/office` on both client contracts. It checks the list, creation form,
search results, shortcut data and the actual route used for submission.
The denied request never invokes the create handler.
