# Capture the Starter screenshots

Use English for public screenshots, examples and ordinary test data. Keep
translations and tests for switching languages, Unicode and localized validation
in their original languages. See the [layout probe](ux-review.md) for English
before/after pairs and separate Russian localization examples.

After [setting up Flint](../CONTRIBUTING.md#build-and-check-flint), run this command
from the repository root. If you changed the embedded clients, run
`make ui-build` first.

```sh
npm --prefix examples/starter/web run docs:screenshots
```

The [Playwright scenario](../examples/starter/web/tests/screenshots.spec.js)
starts the React and Vue clients with separate disposable SQLite databases.
It signs in as a demo owner, checks the page language and captures these
files in `docs/`. The regular test suite leaves them untouched.

| Screen | React | Vue |
| --- | --- | --- |
| Sign in | [Desktop](../docs/starter-login-react.png) | [Mobile](../docs/starter-login-mobile-vue.png) |
| Dashboard | [Desktop](../docs/starter-dashboard-react.png) | [Mobile](../docs/starter-dashboard-mobile-vue.png) |
| Record search | [Desktop](../docs/starter-search-react.png) | [Mobile](../docs/starter-search-vue.png) |
| Notification | [Desktop](../docs/starter-notification-react.png) | [Mobile](../docs/starter-notification-vue.png) |
| Project appearance | [Gradient controls](../docs/starter-gradient-react.png) | [Project defaults](../docs/starter-appearance-vue.png) |
| Selecting products by seller | [Desktop search](../docs/starter-collection-react.png) | [Mobile selection](../docs/starter-collection-vue.png) |
| Profile after saving and reloading | [Desktop](../docs/starter-profile-editor-react.png) | [Mobile](../docs/starter-profile-editor-vue.png) |
| Product with an uploaded photo | [Drawer](../docs/starter-product-drawer-react.png) and [editor](../docs/starter-product-edit-react.png) | [Creation dialog](../docs/starter-product-create-vue.png) |
| Catalog after moving all products to trash | | [Mobile](../docs/starter-resource-empty-mobile-vue.png) |

The scenario uploads the [lamp photo](../examples/starter/web/testdata/signal-lamp.png)
through the product form. The seed data stays unchanged. Review the images
after capture for clipped text, missing images and unexpected notifications.

## Order form

Run `FLINT_TEST_ORDER_SCREENSHOTS=1 make test-browser-orders` to refresh
the [React desktop form](../docs/starter-order-react.png) and the
[Vue mobile cards](../docs/starter-order-mobile-vue.png). Check the seller,
two lines, delivery address and total of RUB 3,800.00 on desktop.
The phone view focuses on the product quantities and prices.

## Independent sections

Run the [section scenarios](../examples/starter/web/tests/sections.spec.js)
with capture enabled to refresh the [React order editor](../docs/starter-sections-react.png)
and the [Vue product conflict](../docs/starter-sections-vue.png). The command uses
temporary SQLite databases.

```sh
FLINT_TEST_SECTION_SCREENSHOTS=1 make test-browser-sections
```

## Record actions on custom pages

Capture the [React ticket selection](../docs/starter-actions-react.png) and the
[Vue mobile cancellation form](../docs/starter-actions-vue.png) from the independent
consumer on SQLite. The [scenario](../examples/starter/web/tests/action-forms.spec.js)
also covers the Russian cancellation flow. Regular checks leave these images
unchanged.

```sh
FLINT_TEST_ACTION_SCREENSHOTS=1 make test-browser-action-forms
```

## Incomplete batch refresh

Set `FLINT_TEST_BATCH_SCREENSHOTS` to an absolute output directory and
run `make test-browser-batch-edit-matrix`. The SQLite run captures the
draft warning for both clients when a refresh omits the editor descriptor.
Regular checks leave the screenshots unchanged.

## Sign-in choices

Run the local HTTPS fixtures to capture the two-provider sign-in page
before entering any credentials. The React capture uses a desktop
viewport and the Vue capture uses a phone viewport.

```sh
captures="$(mktemp -d)"
FLINT_TEST_SSO_CAPTURE="$captures" make test-sso
cp "$captures/providers-react.png" docs/sso-providers-react.png
cp "$captures/providers-vue.png" docs/sso-providers-vue.png
```

## Standalone form in the gallery

Capture the form with a draft title and the standalone import visible.
The browser checks copy, compile and run the examples from both package
choices.

```sh
captures="$(mktemp -d)"
FLINT_REPORT_DIR="$captures" python3 -B scripts/docs-ui.py --browser
cp "$captures/gallery/react-form-1280.png" docs/component-gallery.png
cp "$captures/gallery/vue-form-320.png" docs/component-gallery-vue.png
```
