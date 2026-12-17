# Profile a cold Flint client

The guest page loads its private document, native form and optional
`flint.guest.layout` wrapper. The authenticated shell, panel translations,
feedback and settings controls load in parallel with the first authenticated
page. Inertia waits for both before mounting. No changes are required in
application code.

## Reproduce

After installing the UI and Starter test dependencies and building Starter
assets, run these commands from the repository root.

```sh
node ui/tools/bundleSizes.mjs ui/dist/react
node ui/tools/bundleSizes.mjs ui/dist/vue
FLINT_TEST_BUNDLE_PROFILE=1 npm --prefix examples/starter/web run test:browser
```

The static check follows JavaScript imports once per cold page, including
the guest chunk or the authenticated shell. It rejects eagerly loaded upload
and RichText engines. `make test-extensions` applies the same limits to the
two installed [Catalog packages](catalog-package.md) and local editor.

The optional browser profile uses a fresh independent Starter, disables the
HTTP cache and records decoded script bytes. It checks English and Russian
login, administrator setup, sign-in, the first product list, the first edit
action and a direct visit to that form. For one custom build also set
`FLINT_TEST_CUSTOM_CLIENT=vue` (or `react`) and
`FLINT_TEST_CUSTOM_FIELDDIR` to its absolute `dist` directory.
Use `FLINT_TEST_BUNDLE_PROFILE=baseline` to profile a previous bundle that
still loads the full shell at login. Keep this profile separate from other
browser suites.

## Chromium measurements

Each cell shows decoded JavaScript bytes before and after splitting guest
and authenticated startup, before the optional lazy detail feature. The browser totals include native scripts that
are outside the static Vite graph. Both languages produced the same login
sizes. These measurements exclude HTML, CSS, image downloads and compression.

| Build | Login | Product list | Edit form |
|---|---:|---:|---:|
| React | 583,616 → 390,433 | 826,332 → 827,061 | 742,898 → 743,627 |
| Vue | 462,610 → 247,564 | 754,065 → 754,887 | 637,584 → 638,419 |
| React with two packages | 584,511 → 391,226 | 829,622 → 830,103 | 746,349 → 746,842 |
| Vue with two packages | 464,418 → 249,162 | 759,197 → 759,662 | 642,713 → 643,180 |

Guest visits saved about 33% on React and 46% on Vue. The extra module
boundary added less than 1 KB to each authenticated visit. This check
measures code size and verifies interactions. It does not establish a
latency improvement on real networks.
