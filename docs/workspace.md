# Personal workspace

The [starter](../examples/starter) enables personal settings, record navigation,
dashboard widgets and a component gallery by default. In an existing installation
run `go run . migrate` from the starter directory before opening the panel.
Set `FLINT_WORKSPACE=false` to omit these extensions together. This preserves
the saved settings. Rebuild custom clients with the matching React or Vue SDK.

## Switch language and choose light or dark mode

For a language switcher and a personal theme, add just those modules to
the [host's shell](host-application.md#mount-a-shell). Keep the existing
`cfg` with its staff policy. This example also adds a settings page.

```go
panel := flint.New(cfg, flint.Shell(
    flint.Locale(),
    flint.PersonalTheme(),
    flint.Settings(),
)...)
```

Run `go run . migrate` in the host. Open **Settings → Interface**, choose
a language and set **Personal color mode** to **Light**, **Dark** or
**System**. Refresh the panel and sign in as a second employee to verify
that each account has its own choices. Switching to **System** follows the
device preference. The header controls also work without `flint.Settings()`.

`Locale()` offers English and Russian by default. To start in Russian and
translate labels from the host, replace the existing `Locale()` call in
the same shell.

```go
flint.Locale(flint.LocaleOptions{
    Default: "ru",
    Messages: map[string]map[string]string{
        "ru": {"Posts": "Статьи", "New post": "Новая статья"},
    },
})
```

Use the exact host labels as message keys. Record values stay unchanged.
See [the posts catalog](standalone-forms.md#translate-the-host-screens).
To change the list of languages, supply `Supported` with one
[`flint.LocaleSpec`](../reference/go/flint.md#localespec) per language.
The default must be in that list. A custom language needs its own messages.
The [locale test](../locale_options_test.go) shows regional codes and
right-to-left layout metadata.

## Enable personal settings

In an embedded application opt in alongside your existing modules. Register
Settings once to show the Interface page.

```go
modules := append(flint.StandardModules(), flint.Settings(), flint.Workspace())
```

Run the application's normal Laravel migrations. Workspace adds one table
named with the configured panel table prefix and the suffix `workspace`.
It uses the principal's stable preference identity. Switching accounts
switches workspaces. Layouts persist across sessions and devices.

The module reads the relevant settings for each page. Writes to
`POST /admin/settings/workspace` use a separate revision for each resource
grid, the display, navigation and dashboard. A stale revision returns 409.
Reload to review the newer settings before saving again. Each section has a
65,535-byte limit. Grid preferences can only be saved for a registered
list that the current principal can open. Read-only role previews omit personal settings.
All paths in this guide use the default panel prefix.

Install [record navigation and widgets](navigation-dashboard.md) independently
to enable record search, shortcut help, badge refresh and dashboard providers.
Workspace saves favorites, recent record references and widget order and
visibility for these modules. To also let users choose [personal widget
widths](navigation-dashboard.md#personal-widget-widths), pass
`flint.Workspace(flint.WorkspaceOptions{DashboardWidths: true})`.
Existing Workspace installations need no additional migration for widths.

## Standalone tables on custom pages

Register each stable grid key with the navigation ID of the page that owns it.
The destination must be registered and visible to the current account. Resource
keys and the administrator directory are reserved.

```go
flint.Workspace(flint.WorkspaceOptions{
    Grids: map[string]string{"stock": "warehouse.overview"},
})
```

Both SDKs export the same helpers. Pass the current page props to keep the
account, base path and revision tied to the server response.

```ts
const saved = readGridWorkspace(props, 'stock')
const layout = saved?.layout ?? {}
await saveGridWorkspace(props, 'stock', { ...saved, layout: nextLayout })
```

Save only when `props.workspace` is present. A rejected save leaves the last
confirmed state intact. On a revision conflict reload the page before saving
again. The page may store named views, filters, sorting and page size using
the standard grid shape. Validate queries and available columns on the server
every time. The standalone DataGrid has no dependency on Workspace.

## Product lists

Use **Customize view** to reorder, hide, resize or pin columns, keep the
header visible and set the density. The current layout saves as you edit it.
**Reset layout** restores the resource layout. Without Workspace, the layout
can still be adjusted on the current page.

![Customize a product list in React](starter-grid-settings-react.png)

A developer can supply a starting layout and read-only named views in Go.
This example requires a readable, sortable `name` field.

```go
definition.Presentation.Grid = &resource.GridPresentation{
    Layout: resource.GridLayout{
        StickyHeader: true,
        Columns: []resource.GridColumn{{Key: "name", Pin: "left", Width: 240}},
    },
    Views: []resource.GridView{{
        ID: "by-name", Name: "By product name", Sort: "name",
        Names: map[string]string{"ru": "По названию товара"},
    }},
}
```

Columns use public field keys. A width is 64 to 960 CSS pixels. Unlisted
columns follow in declaration order, grouped by pin position. At least one
column remains visible. A view can also specify its own `Layout`, registered
`Filters`, a supported `PageSize` and a descending sort such as `-name`.
Keep IDs stable and unique. The marker `~` and prefix `user:` are reserved.
See the [starter product definition](../examples/starter/bootstrap/catalog.go).

With Workspace, **Save as new** captures columns, density, search, filters,
sort and page size together. Each resource supports 32 personal views
with unique names up to 80 characters long. When a column becomes temporarily
unavailable, changes to other columns preserve its position, width and pin.
Use **Update view** to replace a saved snapshot. Personal views can be
renamed or deleted. **Make default** applies the selected view on a fresh
visit, including its saved layout. Select **Original view** and make it
the default to clear this choice.
Explicit URL parameters and records opened from search take priority.
A **Modified view** label means the current query or layout differs from
the saved snapshot. Select the saved name again to reapply it.
Pagination positions and selected rows stay out of saved views. The server
still determines the allowed fields, query and actions on each request.
If saving fails, the table restores its last confirmed settings. A later
layout change does not retry a failed rename or deletion.

See [DataGrid](datagrid.md) for the standalone renderer and bulk commands,
and [resource forms](resource-forms.md) for operation-specific layouts,
conditional controls, inline changes and duplication.

## Appearance

Use `flint.ProjectAppearance(policies.AppearancePrincipal)` to give selected
employees control of shared colors and branding. Add it alongside
`flint.Settings()` in the shell above. The host supplies a
[policy](../examples/starter/policies/category.go) with the signature
`func(context.Context, flint.Principal) error`.
Return `resource.ErrForbidden` for a viewer who may see the brand but cannot
change it. Run the host migrations after adding this module.

With [role permissions](access.md), an editor also needs `appearance.update`.
The independent starter passes `nil` as the policy and relies on the access
decision. Without a policy or an access decision, writes are forbidden.
Choosing a personal color mode grants no editing rights.

Authorized editors can open `/admin/settings/appearance` under the default base. **Flint default**, **Compact graphite** and
**Ocean breeze** are starting points for the project draft. Preview both
themes, adjust the palette, typeface, text size, corners and density, then
choose **Apply**. The page, sidebar and header each support a palette
background, a solid color or a gradient with adjustable intensity.
Settings for light and dark mode are independent. Project design shares
the existing appearance storage.

The default **Flint** palette pairs teal actions with cool gray surfaces
in light mode and deep blue surfaces in dark mode. A vertical mark
identifies the active menu item. Blue outlines show keyboard focus and
red identifies errors and destructive actions. Choose **System** to
follow your device in either client.

Projects using **Flint** pick up these defaults when they update the
client. The palette key stays `flint`. A saved accent still changes
selection and focus in its mode. Other palettes, including **Ocean**,
and saved button fills keep their colors.

| Example | Light | Dark |
| --- | --- | --- |
| Active menu, primary action and row controls | [React list](theme-posts-light.png) | [React list](theme-posts-dark.png) |
| Keyboard focus alongside a validation error | [Vue form](theme-form-light.png) | [Vue form](theme-form-dark.png) |

When adding [a custom page](sdk.md), use `--flint-focus` for the focus
ring, `--flint-danger` for error text and `--flint-primary-fill` with
`--flint-primary-foreground` for the primary button. Keep a visible
message on invalid fields and an accessible name on each icon button.

Use **Button gradient animation** to preview a preset or adjust the two
colors. **Static** keeps the gradient without motion. **Smooth** and
**Fast** animate primary buttons unless the device requests reduced
motion. Applications that supply a design in Go can set
`appearance.Design.GradientSpeed` to `"static"`, `"slow"` or `"fast"`.
Use named fields in design literals. An empty speed keeps existing
gradients static. The setting needs no database migration.

In **Settings → Interface → My display**, choose a personal text size and
density or return to project defaults. An explicit table density takes
precedence inside that table. The starter's **Component gallery** at
`/admin/ui-gallery` exercises both themes and the active client's controls
with local examples. Choose a component to preview it and copy its React or
Vue source. The [documentation gallery](component-gallery.md) also works
without a starter account. With Workspace enabled, resize a column and choose
**Save table layout** to keep the layout for your account. The other examples
write no business records. Change the table state
to try empty, loading and retry screens. Open details with the keyboard.
Edit both sections and simulate a conflict in one. The stock calculator
uses [server preview and confirmation](command-editor.md) and changes only
the sample row in this browser.

[View the gallery in React](starter-gallery-react.png).

[View the mobile gallery in dark mode in Vue](starter-gallery-dark-vue.png).
