# Keyboard navigation and accessibility

Try these checks with the [starter](../examples/starter) or in a host with
its own policies. Start as a staff member whose permissions match the
task. Use the keyboard throughout, including when a request fails.

## Find and edit a record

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

## Check a custom panel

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
