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

To group custom routes under one heading in the sidebar menu, add
`flint.MenuGroup("reports", "Reports")` to `Module.Navigation`.
Attach each destination with `Under("reports")`. This fragment belongs inside the
[reports module](routing.md#group-routes-and-enforce-a-policy).

```go
flint.Get("/", sales).Name("office.sales").Renders(flint.InfoPage).
    Menu("sales", "Sales").Under("reports").Icon("document")
```

A group is a heading. It disappears if none of its children are visible to
the viewer. Use a regular destination for a parent that has a page of its own.

<details lang="ru">
<summary>Как сгруппировать свои маршруты в боковом меню Flint</summary>

Чтобы поместить «Продажи» и «Возвраты» под общим заголовком, задайте
одинаковый ключ в `flint.MenuGroup` и обоих вызовах `Under`. В этом примере
приложение предоставляет обработчики `sales`, `returns` и проверку `viewReports`.

```go
reports := flint.Module{
    ID: "office.reports",
    Navigation: []flint.Navigation{flint.MenuGroup("reports", "Отчёты")},
    Routes: flint.Prefix("/reports",
        flint.Get("/sales", sales).Renders(flint.InfoPage).
            Menu("sales", "Продажи").Under("reports"),
        flint.Get("/returns", returns).Renders(flint.InfoPage).
            Menu("returns", "Возвраты").Under("reports"),
    ).Policy(viewReports),
}
```

`Under` задаёт место в меню, а `Prefix` добавляет общий путь.
При `BasePath: "/office"` откройте `/office/reports/sales`. Для сотрудника
без доступа проверьте и отсутствие группы, и отказ по прямой ссылке.

</details>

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

<details lang="ru">
<summary>Как скрыть карточку в меню и оставить хлебные крошки</summary>

Чтобы скрытая карточка сохранила хлебные крошки со ссылкой на список,
укажите ID родительской страницы первым аргументом `.Child("sales", "sales.today", "Сегодня")`.
В своём обработчике получите ссылку назад через `back := flint.PanelBack(r)`.
Если `back.URL` пуст, не показывайте кнопку. Доступ к карточке проверяйте и
при переходе по прямой ссылке.

</details>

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
languages or an explicit order. The route supplies the path and the checks.

```go
flint.Get("/sales", sales).Renders(flint.InfoPage).
    WithNavigation(flint.Navigation{
        ID: "sales", Title: "Sales", Parent: "reports", Order: 20,
        Titles: map[string]string{"ru": "Продажи"}, Icon: "document",
    })
```

Use the same ID from a [dashboard shortcut](navigation-dashboard.md) or
[header link](header-links.md). Supply a count with
[NavigationBadges](modules.md#sidebar-icons-counts-and-labels). Compute
counts for the current viewer to avoid disclosing hidden records.

## Search and permissions

Navigation search discovers authorized destinations. To return records
as well, opt into [record navigation](navigation-dashboard.md). To search
your own service, supply a search provider from a module and scope its
results before returning them. A custom title, ID or icon never replaces a
[server-side policy](authorization.md).
