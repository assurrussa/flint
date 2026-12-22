# Adopt the compact panel

A host using the embedded React or Vue client picks up the interface when it
updates Flint and rebuilds the Go binary. The change adds no database migration,
extra UI library or new HTTP endpoint. Keep the existing staff policy, resource
scopes, form validation, and file authorizations. Guest submissions continue to
use native forms. Keep private initialization data outside Inertia props.

For a custom client, [refresh the SDK and rebuild the client](upgrade-from-177.md#react-and-vue-clients)
for each renderer you ship. Keep your page, field and slot registrations. Check
selectors in overrides and browser tests that assumed an always-visible filter
form, all header utilities on one line, or a fixed-width dialog.

## An optional summary for orders

The full table remains the default. Add this to the resource declaration
using index field keys, in display order.

```go
Presentation: resource.Presentation{
    Grid: &resource.GridPresentation{
        SummaryFields: []string{"id", "status", "total"},
    },
},
```

Keep any existing grid layout and views in the same struct. Flint rejects
duplicates, unknown keys and fields that cannot be read on the index. The
renderer intersects the keys with the current visible columns. It hides the
switch if no key remains. See [Starter orders](../examples/starter/bootstrap/orders.go).

Below 640 CSS pixels of **grid width**, select Table or Summary. Expand an
individual summary for its other visible columns. Both modes use the same
rows, selection, sort, filters, actions and pagination. Widen the container for
the full table. Narrow it again to return to the chosen mode. An active inline
editor keeps its layout until you save or cancel the edit. Custom cell renderers
can mark the mounted editor with `data-grid-editing` for the same protection.

See the [order summary in the Vue Starter]((../docs/ux/orders-summary-vue.png).

The resource stores the choice in `GridPreferences.narrowMode` under the
existing user and grid key. Values are `table` and `summary`. An absent value
means table. With no Workspace, a change lasts for the current page. A saved
choice never enables a summary on a grid that does not declare one.

### A standalone table

Use `DataGrid` from `@assurrussa/flint-react/datagrid` or
`@assurrussa/flint-vue/datagrid`. The host supplies the columns and projected
rows. This requires no CRUD registration or panel session.

```tsx
<DataGrid columns={columns} rows={rows} label="Orders" emptyLabel="No orders"
  summaryFields={['id', 'status', 'total']} />
```

```vue
<DataGrid :columns="columns" :rows="rows" label="Orders" empty-label="No orders"
  :summary-fields="['id', 'status', 'total']" />
```

For a controlled table, pass `narrowMode` with `onNarrowModeChange` and update
the value from the callback. Pass `translate` for localized switch labels.
The [React gallery](../ui/src/react/GalleryPage.tsx) and
[Vue gallery](../ui/src/vue/GalleryPage.vue) demonstrate an explicit Save table
layout action. The [shared example](../ui/src/shared/gallery.ts) preserves other
preferences and the revision used to start editing.

## Use the shared controls

The main SDK entry points expose `Input`, `Select`, `Checkbox`, `IconButton`
and `Tooltip` alongside `PageHeader`, `Panel`, `Button`, `FormField`,
`Badge`, `Alert`, `Tabs`, `Modal` and `Drawer`. Supply the accessible label
even if an icon also has a tooltip. Pass the tooltip ID to its focusable trigger.

```tsx
<Tooltip text="Reload the current page">
  {id => <IconButton icon="refresh" label="Reload" aria-describedby={id} onClick={reload} />}
</Tooltip>
```

```vue
<Tooltip v-slot="{ id }" text="Reload the current page">
  <IconButton icon="refresh" label="Reload" :aria-describedby="id" @click="reload" />
</Tooltip>
```

Open UI Gallery in the Starter to explore controls, table states, section
conflicts, HTML and formatted text. Toggle Show validation to demonstrate a
required field. Code examples are displayed as text. See the
[extension guide]((../docs/extensions.md) for installation and verification in a host.

## Check the interaction changes

- On a phone, open the utilities menu for language, theme and custom links.
  The sidebar collapses at tablet widths unless the user made a manual choice.
  With Workspace enabled, manual choices are scoped to the panel and user.
  A previously stored browser preference remains the default until changed.
- Open Filters to edit criteria. Remove an applied filter by its chip.
  Secondary list tools may be behind More. Wide tables scroll locally.
  Exit export selection before opening a batch edit. Only the records selected
  for editing on the current page will be used. Finish inline edits before
  changing visible columns or starting a batch edit.
- Expand a side editor, edit a field, then restore its width. Errors can reveal
  a hidden tab or section. Closing should restore focus to the launching control.
  Custom editors can opt into `useDraftGuard` for pending changes.
- If a batch draft cannot be checked, use Check again. This rechecks the draft
  without resubmitting the mutation or silently enlarging the selection.
- Audit date bounds use UTC. The local period is shown beside the filter
  controls. Review the proposed changes and select fields before restoring.
- On narrow screens use the current settings section to reveal other sections.
  Review the phone and desktop previews before applying a project appearance.

See [the layout and interaction checks](../maintainers/ux-review.md) for reproducible fixtures.
