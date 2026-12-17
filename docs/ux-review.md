# Flint interface acceptance

Run from the repository root after installing the UI and Starter browser dependencies.
The layout probe uses the embedded React and Vue bundles, in-memory Inertia responses
and a local Chromium. No database, production accounts or remote pages are required.

```sh
FLINT_UX_METRICS=1 FLINT_UX_WIDTHS=390,1280 node ui/tools/ux-matrix.mjs
FLINT_UX_STATES=1 FLINT_UX_WIDTHS=390,1280 node ui/tools/ux-matrix.mjs
FLINT_UX_OUTPUT="$PWD/.cache/ux" FLINT_UX_STRICT=1 node ui/tools/ux-matrix.mjs
```

Use English for published screenshots. The probe defaults to English for
both clients, form values, guest forms and sample business data. It rejects
a mismatched document language or Cyrillic in the English fixture or rendered
text, including input values and placeholders. To check Russian localization
separately, use a dedicated output directory.

```sh
FLINT_UX_LOCALE=ru FLINT_UX_PAGES='^Flint/Resources/Index$' \
  FLINT_UX_WIDTHS=390 FLINT_UX_OUTPUT="$PWD/.cache/ux-ru" node ui/tools/ux-matrix.mjs
```

Set `FLINT_UX_PAGES` to a regular expression matching manifest names. For
a historical comparison, point `FLINT_UX_DIST` to the extracted `ui/dist`
directory containing both the `react` and `vue` bundles. Keep the same order of
widths in both runs to reproduce the same theme, density and text size. Set
`FLINT_UX_CAPTURE_ONLY=1` when capturing older bundles that predate the
interactive audit filters. This skips that interaction while retaining language
checks and layout measurements.

Limit parallel pages with `FLINT_UX_CONCURRENCY=2` on a busy machine.
For a desktop reflow check, `FLINT_UX_ZOOM=2 FLINT_UX_WIDTHS=1280,1440,1920`
halves the CSS viewport and doubles the device scale. This approximates the
space available at 200% zoom. The full sweep varies theme, density,
text size and viewport. The fixtures check layout, not access policy or mutations.
Use the Starter Playwright suites for actual requests and permission checks.

The states pass renders empty lists and dashboards, restricted controls,
server errors and four inbox responses (pending, empty, failed and denied).
It verifies that a denied feed exposes no items. The normal 390 px pass also
checks the chosen audit database after a local validation failure. The default
matrix varies several display properties together. Use separate runs for
specific combinations.

## Baseline

At 390 px with two applied filters, the English product list toolbar uses
two rows, down from four at 72b814a. The first result moved from 783 to
443 px in React and from 779 to 439 px in Vue. Run the first command above
with 390 as the first width to print these metrics. A 320 px header with
quick links previously had overlapping controls. Check that the document fits
horizontally even when an individual table needs horizontal scrolling.
On touch screens through 1024 px the strict probe checks visible links, controls and disclosure
buttons across the page against a 44 px minimum in both dimensions.
It counts the label as a touch target for a checkbox.

Compare [the original list](ux/22-before.png) with [the current list](ux/22-after.png).
For live Starter examples, see [active filters](starter-active-filters-vue.png),
[the optional summary](ux/orders-summary-vue.png), [a product editor](starter-product-drawer-react.png)
and [selective restore](starter-history-restore-mobile.png).

| Area | Interactions to verify in both clients |
| --- | --- |
| Shell, home, settings | Keyboard and touch navigation, saved layout, custom slots, theme and locale, narrow header |
| Resource lists and standalone grid | Empty and filtered results, selection, paging, permissions, personal settings, horizontal scroll |
| Records and forms | Validation, conditional required fields, cancel, conflict, file and relation pickers, draft recovery |
| Access and guest pages | Read-only policy, denied routes, back navigation, codes outside page history |
| Operations, audit, monitoring | Pending and terminal results, retries, no access, long identifiers, time zones |
| Custom pages and gallery | Missing or disabled extensions, empty, loading and error states, independent data sources |

On a touch device verify tappable controls, a visible save action with the software
keyboard raised and focus return after dismissal. At 200% zoom, repeat with a narrow
content area and a keyboard. Include system light/dark changes and personalized palettes.
