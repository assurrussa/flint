# Menus and breadcrumbs

Give each screen a stable destination ID. A destination lets the server
connect a sidebar item, navigation search, a breadcrumb and a dashboard link
to the same page. Changing the panel prefix then updates all of them.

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

Add `flint.MenuGroup("reports", "Reports")` to `Module.Navigation`.
Attach a destination with `Under`. This fragment belongs inside the
[reports module](routing.md#group-routes-and-enforce-a-policy).

```go
flint.Get("/", sales).Name("office.sales").Renders(flint.InfoPage).
    Menu("sales", "Sales").Under("reports").Icon("document")
```

A group is a heading. It disappears if none of its children are visible to
the viewer. Use a regular destination for a parent that has a page of its own.

<details lang="ru">
<summary>Как сгруппировать маршруты в боковом меню</summary>

Добавьте `flint.MenuGroup("reports", "Отчёты")` в `Module.Navigation`. На маршруте продаж
вызовите `.Menu("sales", "Продажи").Under("reports")`. Пункт появится у сотрудников,
которым доступен этот маршрут.

</details>

## Keep a detail page out of the sidebar

Use `Child(parent, id, title)` for an editor or report detail. Declare its
permission or policy explicitly. In this group the shared policy applies to
both routes.

```go
routes := flint.Prefix("/sales",
    flint.Get("/", sales).Renders(flint.InfoPage).Menu("sales", "Sales"),
    flint.Get("/today", today).Renders(flint.InfoPage).
        Child("sales", "sales.today", "Today"),
).Policy(viewSales)
```

Open `/admin/sales/today`. The Sales section stays active. The page inherits
**Today** from its declaration and has no extra sidebar row. Flint uses the
nearest authorized ancestor with a link for its return destination.
`flint.PanelBack(r)` returns the same destination to a custom handler.
Check `back.URL != ""` before offering a link.

A parent controls placement. It never grants the child access. Test each
direct URL even when you cannot find its link.

<details lang="ru">
<summary>Как скрыть карточку в меню и оставить хлебные крошки</summary>

Привяжите карточку к списку через `.Child("posts", "posts.edit", "Изменить пост")`. Для
возврата используйте `flint.PanelBack(r)`. Проверяйте доступ к самой карточке отдельно,
даже если сотруднику видна родительская страница.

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
