# Component gallery

Choose a component under **Explore components**. Try changing its value, then
switch between **React** and **Vue** above the code. **Copy code** copies the
whole component, including its imports. If the browser blocks clipboard
access, copy the selected text with Control+C or Command+C.

<!-- demo: components -->
![React form with an unsaved title and imports from the standalone package](component-gallery.png)

The switch above the gallery changes the running client. The tabs beside
a preview change only the source language. Switching tabs keeps your draft.
For **Form** and **DataGrid**, choose **Panel SDK** if you are building a
Flint page. Choose **Standalone components** for the
[smaller packages](components.md#prepare-the-client). Only the imports
change. Type a title in **Form**, then switch packages. Your draft stays in
the preview. Clear the title and choose **Save draft** to see a validation
error.

**Reset preview** starts that example again. For **Shell**, open the full page
and use **Back to gallery** to return. You can also browse the
[example files](../ui/src/shared/examples/) directly or see the
[mobile gallery in Vue](component-gallery-vue.png).

## Pick a starting point

In **Field options**, compare the simple list and local search, then type
`LT` into **Server search by SKU**. The server searches a fixed set of
examples. Paste 315 characters into **Summary** with **Strict limit** off
and then on. Hiding the counter keeps the limit and its errors active.
**Reset example** restores the initial selections and rating as well as the text.

| Task | Components to try |
| --- | --- |
| Build a page | `Shell`, `PageHeader`, `Panel`, `Tabs` |
| Offer an action | `Button`, `IconButton`, `Icon`, `Tooltip` |
| Show feedback | `Alert`, `Badge` |
| Open a focused view | `Drawer`, `Modal` |
| Collect input | `Form`, `FormField`, `Input`, `Select`, `Checkbox` |
| Choose an existing item | `ChoicePicker`, `TreePicker` |
| Edit text and files | `RichTextEditor`, `HtmlEditor`, `FileUpload`, `GalleryEditor` |
| Update part of a page | `SectionEditor`, `ProfileForm` |
| Work with rows | `DataGrid`, `GridLayoutEditor`, `RecordActionButton`, `BatchEditor` |

Try **SectionEditor**. Clear the delivery note, save it and correct the
validation error. The example returns a local 422 response, then trims the
corrected note on success. Compare the [React](../ui/src/shared/examples/SectionEditor.tsx)
and [Vue](../ui/src/shared/examples/SectionEditor.vue) versions. The same
component accepts a [server section](resource-forms.md#independent-drafts-on-a-custom-page)
with its own version and save URL.

## Add tooltips from Go

Set the help text on the declaration that owns the control. For example,
a list can explain its name column and the **View** action separately.

```go
name := fields.Text("name", "Name", fields.Tooltip("Shown in the catalog"))
layout := resource.Presentation{
    Tooltip: "Includes archived products",
    RowActionTooltips: map[resource.RowAction]string{
        resource.RowView: "Open product details",
    },
}
```

Use `fields.TooltipUsing` for a record-specific annotation. The result takes
precedence over the field default. Keep it safe for the viewer to read.
Help travels with the page as plain text and cannot grant access to a control.

| Location | Declaration |
| --- | --- |
| Forms and details | `fields.Tooltip`, `form.Field.Tooltip`, `resource.FormTab.Tooltip`, `resource.FormSection.Tooltip` |
| Filters, actions and badges | `WithTooltip` on a CRUD filter, `Tooltip` on an action builder, the `Tooltip` field on a badge, action or bulk update |
| Standalone grid | `Tooltip` on the grid, a column or an action, and `GridRow.FieldTooltips` for individual cells |
| Navigation | `Tooltip` on `flint.Navigation`, `flint.NavigationBadge` or `flint.HeaderLink` |
| Dashboard | `.Tooltip(text)` on a widget builder and `dashboard.Tooltip(text)` on a shortcut |

For a custom page, set `flint.PageOptions.Tooltip` and pass `page.tooltip` to
`PageHeader`. Wrap any other custom control in the SDK `Tooltip` and associate
the supplied ID with the control using `aria-describedby`.

Hover or focus the control to read the help. Escape dismisses the tooltip.
A tap outside dismisses touch help. A tap on an action still activates it.
Keep essential instructions visible in a field hint.

## Return focus after closing a Modal or Drawer

Use `Modal` or `Drawer` from the full React or Vue SDK. In the
[React example](../testdata/docs/Dialogs.tsx) or
[Vue example](../testdata/docs/Dialogs.vue), choose **Modal** or **Drawer**
and type in the **Note** field. The caret stays in that field as the parent
updates. Press Escape to return focus to the button that opened the dialog.

If a save can remove the button or disable it, supply `focusFallback`
in React or `:focus-fallback` in Vue. Return a focusable control that
will still be on the page, such as a **Return to list** button. The
SDK reads the current target when the dialog closes. An inline callback
is fine. In the same example, choose **Remove opener** while editing,
then press Escape or choose **Unmount**. Focus moves to **Return to list**.

<details lang="ru">
<summary>Как вернуть фокус после закрытия окна</summary>

Если после сохранения строка исчезнет, укажите доступную кнопку через
`focusFallback` в React или `:focus-fallback` в Vue. Проверьте ввод
в `Modal` и `Drawer`, затем удалите исходную кнопку и закройте окно
клавишей Escape. Фокус должен перейти на запасную кнопку.

</details>

## Use the example in your application

1. For a page inside the panel, [prepare the client SDK](sdk.md). Copy the
   example into a `.tsx` or `.vue` file and render it inside your page. Pass
   the page props to `Shell` when it provides the layout.
2. For a standalone list or form, follow [React and Vue components](components.md)
   for the smaller packages and matching imports.
3. Replace the local data with values from your handler. Keep the checks for
   permissions, validation and stale records in the host. Supply the
   [server action](resource-actions.md) when a row may change.

The documentation preview runs locally in the browser. File selection stays
on the device. The [starter](workspace.md) also offers **Component gallery**
at `/admin/ui-gallery` with the default prefix. There you can save a layout
and try a command that contacts the server.
