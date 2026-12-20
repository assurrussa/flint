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
