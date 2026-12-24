# UI components, dashboard widgets and accessibility


This chapter covers: [Component gallery](#component-gallery), [Components](#react-and-vue-components), [Dashboard](#dashboards-search-and-feedback), [Accessibility](#keyboard-navigation-and-accessibility).


## Component gallery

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
[smaller packages](#prepare-the-client). Only the imports
change. Type a title in **Form**, then switch packages. Your draft stays in
the preview. Clear the title and choose **Save draft** to see a validation
error.

**Reset preview** starts that example again. For **Shell**, open the full page
and use **Back to gallery** to return. You can also browse the
[example files](../ui/src/shared/examples/) directly or see the
[mobile gallery in Vue](component-gallery-vue.png).

### Pick a starting point

In **Field options**, compare the simple list and local search, then type
`LT` into **Server search by SKU**. The server searches a fixed set of
examples. Paste 315 characters into **Summary** with **Strict limit** off
and then on. Hiding the counter keeps the limit and its errors active.
Try the interactive **Brand color** (`Color`) and **Metadata** (`KeyValue`)
controls, or toggle **Show Markdown & Code editors** to load the lazy
`Markdown` and `Code` chunks on demand. **Reset example** restores the initial
selections, structured fields, rating and text.

| Task | Components to try |
| --- | --- |
| Build a page | `Shell`, `PageHeader`, `Panel`, `Card`, `Tabs` |
| Offer an action | `Button`, `IconButton`, `DropdownMenu`, `Popover`, `Icon`, `Tooltip` |
| Show metrics & charts | `MetricCard`, `Chart` |
| Show feedback & loading | `Alert`, `Badge`, `EmptyState`, `Skeleton` |
| Open a focused view | `Drawer`, `Modal` |
| Collect input | `Form`, `FormField`, `Input`, `Select`, `Checkbox`, `Rating` |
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

### Add tooltips from Go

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

### Return focus after closing a Modal or Drawer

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

### Use the example in your application

1. For a page inside the panel, [prepare the client SDK](sdk.md). Copy the
   example into a `.tsx` or `.vue` file and render it inside your page. Pass
   the page props to `Shell` when it provides the layout.
2. For a standalone list or form, follow [React and Vue components](ui-components.md)
   for the smaller packages and matching imports.
3. Replace the local data with values from your handler. Keep the checks for
   permissions, validation and stale records in the host. Supply the
   [server action](actions-and-data.md) when a row may change.

The documentation preview runs locally in the browser. File selection stays
on the device. The [starter](datagrid-advanced.md) also offers **Component gallery**
at `/admin/ui-gallery` with the default prefix. There you can save a layout
and try a command that contacts the server.


## React and Vue components

Use the standalone `Form` and `DataGrid` inside a custom page or an
application that already has its own router. Both components accept data
from the caller. They require no panel session, CRUD endpoint or Inertia
visit. For an embedded panel that needs no frontend build, use the Go
[grid](grids.md) and [form](forms.md) handlers.

To try each control and copy a complete example, open the
[component gallery](ui-components.md).

### Prepare the client

Install the standalone component package from npm when your application only
needs UI controls without the full Inertia panel shell. Each package ships
compiled ESM modules, CSS cascade layers and clean Inertia-free TypeScript
declarations. Its only peer dependency is your UI framework, so you keep your
existing router and bundler (any bundler that supports CSS imports works).

From the directory containing your `package.json`, install the matching package:

#### Install for React

Use React 18.2 or 19 with your existing React DOM renderer.

```sh
npm install @assurrussa/flint-react-components
```

#### Install for Vue

Use Vue 3.5 or a compatible 3.x release. The package ships precompiled
components so your app keeps its own Vue compiler for application pages.

```sh
npm install @assurrussa/flint-vue-components
```

Each standalone package exposes three subpath entries (plus `.` re-exporting all of them):

- `/datagrid` — `DataGrid`, `GridLayoutEditor`, and layout helpers
- `/form` — `Form`, `Wizard`, and form state helpers
- `/ui` — Inertia-free primitives (`Alert`, `Badge`, `Button`, `Card`, `Chart`, `Checkbox`, `ChoicePicker`, `Drawer`, `DropdownMenu`, `EmptyState`, `FormField`, `Icon`, `IconButton`, `Input`, `MetricCard`, `Modal`, `Panel`, `Popover`, `Rating`, `Select`, `Skeleton`, `Tabs`, `Tooltip`, `TreePicker`), open SVG icons (`registerIcons`), and lazy standalone helpers (`notify`, `confirmAction`)

#### Keep the full panel SDK

If your project already uses the [panel SDK](sdk.md), keep that package.
The props and events are identical. Use these two imports in place of
the standalone imports in the [draft list](#try-a-draft-list).

**React inside a panel**

```tsx
import { Form, type FormField } from '@assurrussa/flint-react/form'
import { DataGrid } from '@assurrussa/flint-react/datagrid'
```

**Vue inside a panel**

```ts
import { Form, type FormField } from '@assurrussa/flint-vue/form'
import { DataGrid } from '@assurrussa/flint-vue/datagrid'
```

For a complete file, select **Form** or **DataGrid** in the
[gallery](ui-components.md) and choose **Panel SDK** or
**Standalone components**. The standalone packages also export both
components at their root. Use the subpaths to import just one control.

For a `Modal` or `Drawer`, import from `@assurrussa/flint-{react,vue}-components/ui`
(or the full panel SDK) and
[choose where focus goes after closing](#return-focus-after-closing-a-modal-or-drawer).

### Try a draft list

Enter a title and select **Add draft**. An empty title displays an inline
error. A valid title adds a row. Reloading clears your changes. This
example keeps state inside the component and makes no network requests
when saving. For a persisted edit, use a server-validated request.

<!-- demo: drafts -->
![Adding a draft using the standalone Vue Form and DataGrid](draft-list-vue.png)

#### React

Place this component in `DraftList.tsx` in the prepared React application.

<!-- source: testdata/docs/ui/DraftList.tsx -->
```tsx
import { useState } from 'react'
import { DataGrid } from '@assurrussa/flint-react-components/datagrid'
import { Form, type FormField } from '@assurrussa/flint-react-components/form'

const fields: FormField[] = [{ key: 'title', label: 'Post title', kind: 'text' }]
const columns = [{ key: 'title', label: 'Drafts' }]

export default function DraftList() {
  const [titles, setTitles] = useState(['A weekend by the coast'])
  const [title, setTitle] = useState('')
  const [error, setError] = useState('')
  const rows = titles.map((title, id) => ({ id: String(id), values: { title } }))

  function add() {
    if (!title.trim()) {
      setError('Enter a title.')
      return
    }
    setTitles([...titles, title.trim()])
    setTitle('')
    setError('')
  }

  return <>
    <Form fields={fields} values={{ title }} errors={{ title: error }}
      onChange={(_, value) => setTitle(String(value))} onSubmit={add}>
      <button type="submit">Add draft</button>
    </Form>
    <DataGrid columns={columns} rows={rows} emptyLabel="No drafts" />
  </>
}
```

#### Vue

Place this component in `DraftList.vue` in the prepared Vue application.

<!-- source: testdata/docs/ui/DraftList.vue -->
```vue
<script setup lang="ts">
import { computed, ref } from 'vue'
import { DataGrid } from '@assurrussa/flint-vue-components/datagrid'
import { Form, type FormField } from '@assurrussa/flint-vue-components/form'

const fields: FormField[] = [{ key: 'title', label: 'Post title', kind: 'text' }]
const columns = [{ key: 'title', label: 'Drafts' }]
const titles = ref(['A weekend by the coast'])
const title = ref('')
const error = ref('')
const rows = computed(() => titles.value.map((title, id) => ({
  id: String(id), values: { title },
})))

function add() {
  if (!title.value.trim()) {
    error.value = 'Enter a title.'
    return
  }
  titles.value.push(title.value.trim())
  title.value = ''
  error.value = ''
}
</script>

<template>
  <Form :fields="fields" :values="{ title }" :errors="{ title: error }"
    @change="(_, value) => title = String(value)" @submit="add">
    <button type="submit">Add draft</button>
  </Form>
  <DataGrid :columns="columns" :rows="rows" empty-label="No drafts" />
</template>
```

### Connect the controls to your application

| Data or event | React | Vue |
| --- | --- | --- |
| Ordered fields | `fields={fields}` | `:fields="fields"` |
| String and boolean values | `values={values}` | `:values="values"` |
| One error string per key | `errors={errors}` | `:errors="errors"` |
| A field change | `onChange` | `@change` |
| Submit with the current values | `onSubmit` | `@submit` |
| Sort a column | `onSort` | `:on-sort` |
| Grid action | `onAction` | `:on-action` |
| Custom cell | `renderCell` | `#cell` slot |
| Row actions | `renderActions` | `#actions` slot |

`Form` renders a form element. Place a submit button inside it. Pass
`disabled` while awaiting a response. In a multi-field form, update
the key received by the change handler. Keep the rest of the values
and clear only the errors you have handled.

`DataGrid` receives `columns`, `rows` and `emptyLabel`. This append-only
example uses each insertion position as an ID. For mutable records use
stable server-issued IDs. The caller owns loading, sort, pagination and
action dispatch. Send only authorized data to the browser.

A change handler receives `(key, value)`. Submit uses the values held by
your component. For a validation response (422), set `errors` by field
key and keep the draft. For a stale write (409), keep the unsaved input
and let the user reload the current record. A sort handler receives
`{ key, direction }`. An action handler receives `(row, action)`. Check the
row and revision again on the server. See the [publication example](actions-and-data.md).

#### Styles

Both subpaths load their CSS. Keep CSS imports enabled in the bundler.
Set variables on a wrapper to adapt spacing and focus to your site.

```css
.drafts {
  --flint-form-gap: .75rem;
  --flint-control-height: 44px;
  --flint-focus: #2563eb;
}
```

#### Update a standalone package

Update the npm package to the matching Flint version, then run your app's
typecheck and build. Replace `react` with `vue` for Vue projects:

```sh
npm install @assurrussa/flint-react-components@latest
npm run build
```

Commit `package.json` and `package-lock.json` together. For a full custom panel
client, [refresh the panel SDK](upgrading.md#refresh-an-existing-custom-client).

Continue with [custom Inertia pages](custom-pages.md),
[grid layout and actions](datagrid-advanced.md#row-actions) or
[building an extension](modules-and-slots.md).


## Dashboards, search and feedback

A module can add a shortcut, [a metric](#add-a-metric-beside-the-shortcut)
and [search results](#search-your-own-data) to the shared
panel. Keep the underlying data and authorization in the host. Start with
[the small posts module](grids.md#render-the-first-row) in `flint.Shell`.
The shell includes `Dashboard` and `Search`.

![The embedded dashboard showing the host's own shortcut](host-dashboard-react.png)

### Link to an existing page

Use the menu ID as the destination. A shortcut to `"posts"` follows the
configured mount, the title translations and the destination's policy.
It disappears when the underlying page is unavailable. A dashboard
button needs no second route declaration.

### Add a metric beside the shortcut

Use `dashboard.Metric` for a metric card backed by application data, or use the
declarative model helpers (`dashboard.CountModel`, `dashboard.SumModel`,
`dashboard.AvgModel`, `dashboard.TrendCount`, `dashboard.TrendSum`) with
`dashboard.Last7Days()`, `dashboard.Last30Days()`, `dashboard.Last90Days()`,
`dashboard.ThisMonth()`, `dashboard.LastNDays(n)`, `dashboard.LastNWeeks(n)`
and `dashboard.LastNMonths(n)`. Every model helper requires an explicit
`scope` callback so viewer and tenant authorization stays visible:

```go
dashboard.CountModel[Order](
    dashboard.Metric("orders-30d", "Orders (30d)"),
    "created_at",
    dashboard.Last30Days(),
    func(r *web.Request, q *model.Builder[Order]) (*model.Builder[Order], error) {
        return q.WhereEq("tenant_id", currentTenantID(r)), nil
    },
)
```

Import `github.com/assurrussa/flint/dashboard` and return these widgets from
your module's `Widgets` field. The example below uses a fixed editorial target.
If teams have different targets, load the current team's value from your
service inside `Value`.

<!-- source: testdata/docs/office/posts.go | func postWidgets -->
```go
func postWidgets(canPublish func(*web.Request) error) []dashboard.Widget {
    return []dashboard.Widget{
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
| Chart or distribution | `dashboard.Chart` or `dashboard.Distribution` | `Rows` of `dashboard.WidgetItem` |
| Recent updates | `dashboard.Activity` or `dashboard.List` | Scoped, bounded rows |
| Application-specific display | `dashboard.Custom[T]` | A matching client extension and a typed loader |

See [dashboard providers](navigation.md#dashboard-providers) for
the full set of layouts, permission checks and empty states.

For a working example, [arrange the starter dashboard for order entry or processing](navigation.md#arrange-the-dashboard-for-order-entry-or-processing).
To monitor background work, [show the last worker and scheduler checks](monitoring-and-observability.md#check-the-queue-worker-and-scheduler).

### Search your own data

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
[RecordNavigation](navigation.md#search-favorites-and-shortcuts).
For a live count in the sidebar, use
[navigation badges](modules-and-slots.md#sidebar-icons-counts-and-labels).

### Choose the right notification

| Situation | How to deliver it |
| --- | --- |
| A post was saved and the author is still on the page | Set `Success` on the [form](forms.md) or [grid action](grids.md#offer-row-actions). |
| A custom page completes a command | Call the SDK's [`notify`](custom-pages.md#connect-actions-to-the-shell) after the response succeeds. |
| A moderator needs a message they can revisit | Enable [NotificationCenter](background-operations.md) and call `panel.Inbox().Notify` with a verified recipient and a stable event key. |
| An import or export finishes later | Use [background operation notices](background-operations.md#send-a-background-operation-notice) and the host's Laravel worker. |

A temporary message never creates an inbox record by itself. Choose the
recipient and decide whether the event needs durable delivery. Never put
a private payload in a notification or badge. Recheck the user's rights
when opening any link.

#### Save a post now and announce an export later

Set `Success: "Post created."` on [the post form](forms.md#show-a-form-from-go).
The person submitting it sees a short confirmation. Their inbox count
stays unchanged. When that person requests an export, the application
records the recipient and a stable export ID with the job.

For a persistent message, register `inbox.Module()` alongside
the posts module and run the [migration](background-operations.md#install).
After committing the export, the worker verifies the recipient again and
calls this function with its Laravel application context.

<!-- source: testdata/docs/office/notifications.go | func ExportReady -->
```go
func ExportReady(ctx context.Context, panel *flint.Panel, recipient flint.Principal, exportID string) error {
    return panel.Inbox().Notify(flint.WithPrincipal(ctx, recipient), inbox.Message{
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

### Exercise both roles

Run `go test ./testdata/docs/office` from the repository root. The
[test host](../testdata/docs/office/posts_test.go) mounts the module at
`/office` on both client contracts. It checks the list, creation form,
search results, shortcut data and the actual route used for submission.
The denied request never invokes the create handler.


## Keyboard navigation and accessibility

Try these checks with the [starter](../examples/starter) or in a host with
its own policies. Start as a staff member whose permissions match the
task. Use the keyboard throughout, including when a request fails.

### Find and edit a record

1. Press **Ctrl+K** or **⌘K** to open global search. Use the arrow keys
   to choose a result and **Enter** to open it. **Escape** dismisses the
   search and returns focus to the previous control.
2. On a list, tab to **Filters**. The button announces how many conditions
   are applied. Open it, apply two conditions and remove one with **Enter**.
   Focus moves to the next condition, or the previous one if you removed
   the last in the row. Removing the only condition returns to **Filters**.
   **Clear search** returns to the search field.
3. Narrow the window until the table overflows. Tab to the scroll area
   and use the arrow keys to see columns outside the viewport. A table
   that fits skips this stop. A column resize handle uses the same arrows
   to change column width.
4. Open a record and submit an invalid value. Check that the form keeps
   your draft, focuses the first invalid field and announces its error.
   Try the same flow with a [host-owned form](forms.md). The host still
   validates the request and decides which changes to accept.

The [standalone grid](grids.md) and resource list share the same filter
controls. On a phone, the value sits below the field name and **Reset
filters** uses a funnel with a cross. Long values wrap. These captures
show the same two conditions and search at 320 CSS pixels.

| Earlier layout | Compact filters |
| --- | --- |
| ![Product list with three rows of filter controls](filters-320-before.png) | ![The same list with both conditions and reset on a single row](filters-320-after.png) |

### Check a custom panel

Give icon buttons an accessible name that describes the action. Include
the visible label in the name of a control that has text. Keep focus
visible on both themes, including when a menu overlaps the page. Test a
narrow screen and 200% zoom. In a screen reader, check the spoken name,
value and error for each custom field. Verify navigation after a cancelled
request and a server redirect.

After [installing the development dependencies](../CONTRIBUTING.md#build-and-check-flint),
run these commands in the Flint checkout.

```sh
make test-accessibility
FLINT_UX_LOCALE=ru make test-accessibility
```

The check uses the embedded React and Vue clients, local Inertia fixtures
and Chromium at 390 and 1280 CSS pixels. It runs axe-core rules tagged
WCAG 2.0–2.2 A/AA or best practice, compares the two layouts and sends
arrow keys to overflowing tables. Set `FLINT_REPORT_DIR` to a writable
directory for a JSON report under `accessibility/`. A violation fails the
check. Inspect each `review` entry manually, especially text on gradients,
sticky columns and partially visible content.

An automated pass covers the tested states only. Check your own routes,
translations, color overrides and assistive technologies with people
who use them.
