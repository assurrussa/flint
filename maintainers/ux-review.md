# Flint interface acceptance

Run from the repository root after installing the UI and Starter browser dependencies.
The layout probe uses the embedded React and Vue bundles, in-memory Inertia responses
and a local Chromium. No database, production accounts or remote pages are required.

```sh
FLINT_UX_METRICS=1 FLINT_UX_WIDTHS=390,1280 node ui/tools/ux-matrix.mjs
FLINT_UX_STATES=1 FLINT_UX_WIDTHS=390,1280 node ui/tools/ux-matrix.mjs
FLINT_UX_OUTPUT="$PWD/.cache/ux" FLINT_UX_STRICT=1 node ui/tools/ux-matrix.mjs
```

Run both commands below to compare React and Vue. The states pass replaces
the ordinary pages for that run. The parity check uses identical fixtures,
text sizes, densities and themes, waits for fonts and requests reduced motion.
It compares visible controls and headings in document order, including labels,
selected options, checked, pressed, expanded and disabled states. Positions
and sizes may differ by up to one rounded CSS pixel. Use screenshots to check
colors, typography, wrapping and the appearance of custom widgets.

```sh
FLINT_UX_STRICT=1 FLINT_UX_PARITY=1 node ui/tools/ux-matrix.mjs
FLINT_UX_STRICT=1 FLINT_UX_PARITY=1 FLINT_UX_STATES=1 node ui/tools/ux-matrix.mjs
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

## Host layout overrides

Set CSS properties on an ancestor of the built-in layout in the host stylesheet.
React and Vue read the same properties. Use the existing guest layout slot to
wrap the sign-in form, and keep the form and its native submission intact.

| Property | Default | Applies to |
| --- | --- | --- |
| `--flint-sidebar-width` | `222px` for Flint above `64rem`, otherwise `248px` | Open navigation. The phone drawer also respects the viewport limit. |
| `--flint-rail-width` | `68px` | Collapsed desktop navigation |
| `--flint-gutter` | `clamp(18px, 2.6vw, 42px)` for Flint above `64rem`, otherwise `clamp(12px, 2vw, 24px)` | Header and page padding. On wide screens Flint uses `25px` above the page unless the host sets this property. |
| `--flint-content-width` | `92rem` | Standard page maximum. Lists and monitors use the available width. |
| `--flint-dashboard-width` | `1440px` | Dashboard maximum |

The guest card accepts `--flint-auth-width` and `--flint-auth-padding`.
For example, a host can change one metric card and leave the others alone.

```css
:root {
  --flint-sidebar-width: 272px;
  --flint-dashboard-width: 1280px;
  --flint-auth-width: 28rem;
}

.flint-widget[data-kind="metric"][data-widget-key="sales"] {
  border-color: var(--flint-accent-text);
}
```

Check the result with long labels and at 320 px. Keep room for the navigation
toggle and the 44 px touch targets when adjusting the rail and gutter.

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

Compare [the original list](../docs/ux/22-before.png) with [the current list](../docs/ux/22-after.png).
For live Starter examples, see [active filters](../docs/starter-active-filters-vue.png),
[the optional summary](../docs/ux/orders-summary-vue.png), [a product editor](../docs/starter-product-drawer-react.png)
and [selective restore](../docs/starter-history-restore-mobile.png).

In the [component gallery](../docs/component-gallery.md), click the label in **Checkbox**
and **Badge**. The box and its text should stay vertically centered with an 8 px
gap. Compare **Checkbox** in React [before](../docs/ux/gallery-react-checkbox-1440-before.png)
and [after](../docs/ux/gallery-react-checkbox-1440-after.png), and **Badge** in Vue
at 360 px [before](../docs/ux/gallery-vue-badge-360-before.png)
and [after](../docs/ux/gallery-vue-badge-360-after.png).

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
