# Flint Laravel Go starter

For optional GA4 and Search Console reports see [Analytics setup and verification](../../integrations/analytics/README.md).
The starter leaves Google access disabled by default.

This application is Flint's full showcase and end-to-end browser test stand (independent accounts, RBAC, catalog relationships, background operations, uploads, realtime, MCP and AI demos). If you are getting started with Flint, begin with the [minimal example](../minimal/README.md) and the [posts tutorial](../../docs/posts-tutorial.md) before returning here.

This application owns its login form, users, database, and React homepage. It installs the Flint modules explicitly in `bootstrap/app.go`. Open `/admin` for the dashboard or `/admin/categories` for the typed Category resource and filters. Flint uses React by default. Set `FLINT_CLIENT=vue` to serve the same panel with Vue. New projects use the Flint palette, system color mode and English. Ocean remains available alongside Graphite, Emerald, Violet and Mono.

## Run the example

From the repository root, use Go 1.27.5 and Node 24:

```sh
make starter-assets
make starter-init     # just once, on a fresh local SQLite setup
(cd examples/starter && go run . flint:admin:create admin@example.test)
make starter-react
# Or stop it and switch the panel to Vue:
make starter-vue PORT=8001
```

`starter-init` will not overwrite an existing `.env` or seed an existing SQLite
database. The launch targets do not migrate, seed, or rebuild on each run.
They bind to loopback and reuse the database and settings from `.env`. With
`PORT=8001`, open `http://127.0.0.1:8001/admin`. The starter's host homepage
remains React; these targets switch the Flint panel only. Run the two variants
one at a time unless you configure separate databases and session settings.

The equivalent manual setup on a fresh checkout is:

```sh
cd examples/starter
npm --prefix web ci
npm --prefix web run build
key="$(go run . key:generate --show)" &&
  (umask 077; set -C; { sed '/^APP_KEY=/d' .env.example && printf 'APP_KEY=%s\n' "$key"; } > .env)
go run . migrate
go run . db:seed
go run . flint:admin:create admin@example.test
go run . serve
```

Keep the generated `.env` private. For an existing installation, reuse it and skip initialization. Use `key:generate --show` in this checkout: the plain command writes to the Go module root, not the starter directory. Run the commands from this directory so Laravel loads this application's environment and SQLite opens `./starter.sqlite` here.

Open `http://localhost:8000/admin/login` and use the account
and password you just created. The local seed only creates the Laravel site
accounts; it does not provision a Flint administrator. The default SQLite
database is `starter.sqlite`. Set `DATABASE_URL` to a local MySQL or PostgreSQL
database to use that driver. Seed a fresh database once.

The local template uses database sessions and an in-memory cache. The default Flint login uses Laravel's database queue and workflow store for the monitors; host-login mode uses synchronous queues unless configured otherwise. Set a different port with `SERVER_PORT` and adjust `APP_URL` for the URL you open in the browser. Process environment variables take precedence over `.env`. The template also lists Laravel's common settings for read replicas, Redis and other services. The starter's home and sign-in are separate from Flint. The sign-in form
already returns HTML; the Inertia homepage uses client rendering by default.
`INERTIA_SSR=true` enables Laravel's **host** renderer integration.
Set `INERTIA_SSR_URL` if your renderer is not at `http://127.0.0.1:13714`.
Laravel sends the host's Inertia page to `POST /render` and falls back to
client rendering when the renderer is unavailable. The starter does not
ship a renderer process or a React hydration entry point, so the flag
alone does not enable server rendering out of the box. Flint deliberately
renders its own panel in the browser, for both React and Vue.

The default Flint prefix is `flint_`. Set `FLINT_TABLE_PREFIX` before the first migration to use a different prefix. Include any trailing underscore in the value. Keep this setting stable for an existing database. Set `FLINT_CLIENT_DIR` to the built client directory when using a custom bundle.

Set `FLINT_DIAGNOSTICS=true` to enable the example diagnostic policy for the project owner. To exercise it on a disposable database, also set `FLINT_TEST_AUDIT_FAILURE=true` and try to create a category named `Rollback example`. Flint rolls back the write. The owner can open the approved cause in the error notification, and the editor sees the request ID.

## Check a Starter change

Run the checks from the **Flint repository root**. After `make deps`, use
`make check-fast` for the Go packages below the Starter executable, UI
units and TypeScript. Before submitting, run `make check` with Chromium
installed. This exercises the Starter executable, SQLite, both React and
Vue, the Orders example, invitations, diagnostics and access revocation.
Use `make check-all-docker` for disposable PostgreSQL, MySQL and Redis after
building the clients. A release maintainer runs `make verify-release` on
a clean commit, which already includes these full checks.

[CI](../../CONTRIBUTING.md#what-ci-checks) runs the fast suite for code
and adds the UI build for Starter web changes. Full browser profiles select
both clients even if a focused run used `FLINT_TEST_CLIENTS=vue`. The
[release procedure](../../maintainers/local-release.md) is separate from
running or deploying the Starter. The application needs no release token.

## Inspect a request and collect metrics

### Try the inspector on a disposable database

From the repository root, run `make starter-assets` if the host assets in
`examples/starter/web/dist` are missing. Then choose a preview.

| Client | Command | Sign in |
| --- | --- | --- |
| React | `make starter-inspector-react` | `http://127.0.0.1:17821/panel/login?lang=en` |
| Vue | `make starter-inspector-vue` | `http://127.0.0.1:17822/panel/login?lang=en` |

Use the owner credentials printed at startup. Open **Demo orders** at
`/panel/demo-orders` and change a filter. Compare the preparation time
beside the record count with the SQL summary below the table. **Show queries**
reveals the available redacted query shapes.

Each preview uses its own temporary SQLite database and independent login.
The session cookie names include the port, so you can use both clients in
the same browser.
It leaves your starter database and `.env` untouched. Press Ctrl+C to stop
the preview and remove its temporary database.
To choose another port, run `make starter-inspector-react PORT=8001`.

### Use your existing starter

With `APP_ENV=local` or `development`, the starter enables SQL inspection
and extended in-memory telemetry by default. [Set up the starter](#run-the-example)
with independent login and Flint Access. Run one client at a time.

```sh
make starter-react
# Stop the server before switching clients.
make starter-vue
```

Sign in at `/admin/login` and open **Demo orders** at `/admin/demo-orders`.
Replace `/admin` with your configured panel prefix. A site session at
`/login` cannot open the independent panel, even for a site user marked as
an admin. The starter never grants inspection rights through the `users` table.

The panel owner can inspect orders. For another Flint administrator, use
**Access → Roles** to grant access to the list and `inspector.view` for
timings. Add `inspector.debug` to show anonymized query shapes. Debug alone
grants nothing. The inspector stays disabled with host login or without
Flint Access. Set `FLINT_SQL_INSPECTOR=off` or `FLINT_TELEMETRY=off` to
disable each feature separately.

Telemetry tracks HTTP requests, database pool use, jobs and imports across
a process. To read the counters, configure a private directory for
[Prometheus export](../../docs/monitoring-and-observability.md#application-telemetry).
The [SQL Inspector](../../docs/monitoring-and-observability.md#sql-inspector) works with
telemetry off too.

## Edit your own posts

Run `go run . migrate` from `examples/starter` when upgrading. With independent
accounts and Access, open **My posts** at `/admin/posts`. Create a text post,
edit it, move it to **Trash** and restore it. Each author sees their own posts.
Grant `posts.view` for the list and choose the write permissions separately
from `posts.create`, `posts.update`, `posts.delete` and `posts.restore`.

The optional summary allows 300 Unicode code points. Older forms that
omit the summary keep its saved value. To try [local drafts](../../docs/ai.md#draft-text-for-a-personal-post),
set `APP_ENV=local` and `FLINT_DEMO_AI=true` and grant `ai.use` to an
author with view and update access. The sample provider runs offline.

[The walkthrough](../../docs/forms.md) follows the routes, menu,
DataGrid, forms and Laravel handlers. Set `FLINT_DEMO_POSTS=false` to remove
the module and keep the `personal_posts` data. The [formatted messages
example](#edit-a-formatted-message) uses a separate Resource with attachments.

## Personal workspace

Run `go run . migrate` when updating an existing installation. Try **Customize
view** on Demo products, search for a product with Ctrl/⌘ K, or open **Component
gallery**. [Workspace](../../docs/datagrid-advanced.md) describes personal and project
settings. On the dashboard, open **Arrange widgets** to [change card widths](../../docs/navigation.md#personal-widget-widths).
Both the starter and the Dokploy example enable this by default. Set
`FLINT_DASHBOARD_WIDTHS=false` to keep order and visibility controls while
using the widths from Go. Set `FLINT_WORKSPACE=false` to disable all these
extensions. Both switches preserve saved preferences. Set
`FLINT_BADGE_INTERVAL` to 5–86400 seconds for periodic sidebar updates. The
default of zero leaves automatic polling off.

The starter also enables the [notification center](../../docs/background-operations.md)
by default. Run `go run . migrate` after upgrading, then open the header bell
or visit `/admin/notifications` under the default prefix. Only messages sent
explicitly by the application appear here. Set `FLINT_NOTIFICATION_CENTER=false`
to disable it and retain existing history. The [standalone pages example](web/testdata/consumer/custom_pages.go)
shows how to deliver a message when a moderator publishes a review. Run
`make test-consumer` from the repository root to exercise both clients.

## Try native model relationships

With independent login and Flint Access, owners can edit the catalogue.
Other administrators need the corresponding resource permissions. Host login
keeps the demo catalogue read-only.

1. Open **Demo sellers** and edit **Northwind Works**. Change the name,
   switch to **Products**, and choose **Add record**. Save a product and
   go back to **General**. The pending seller name is still there. Cancelling
   the seller edit leaves the new product in place.
2. Open **Demo stores** and create a store. Edit **Signal Lamp** in
   **Demo products**. On **Stores**, attach the new store. **Related products**
   lets you link other active products. Detach removes only the link.
3. Open the store's **Products** tab to see the reverse relationship.
   Moving a store to the trash hides it from active products but preserves
   its links. Restore it through **Filters → Deleted only**. Reassign any
   administrator profiles before moving their store to the trash.

The [relation manager guide](../../docs/relations.md) explains the Go
declarations. Products and stores use revisions and reversible deletion.
Store names remain reserved while in the trash. Sellers support creation and
editing only, so products always keep their required seller.

On existing installations run `go run . migrate` before serving the updated
starter. Migration `2026_12_12_150000_add_demo_store_lifecycle` preserves
existing stores and links and adds `revision` and nullable `deleted_at`.
To add the sample catalogue locally run `go run . db:seed demo-catalog`.
In the Dokploy **admin** console, run
`flint-starter db:seed demo-catalog --force` after migration. The deployment
does not seed this synthetic data automatically. Use `FLINT_DEMO_CATALOG=false`
to disable the catalogue resources and their tabs without dropping data.

The models define every association once. A list field such as
`fields.Text("seller.name", "Seller")` displays the related mapped text column.
Flint passes the association name to Laravel Go for batched eager loading.
No relationship definition, manual preload or frontend logic is needed.
A to-many field such as `stores.name` displays the loaded names as a list.
In **Demo products**, search for `Riverside` or `DEMO-LAMP` to find
**Signal Lamp**, or open **Filters** and enter `Riverside` under **Stores**
to match the exact related name.

### Create a venue

With independent login, Access and the catalogue enabled, open **Venues**
to create a venue in steps. The owner is optional. The
[form guide](../../docs/resource-forms.md#create-records-in-steps) covers
conditional contacts and review. Set `FLINT_DEMO_VENUES=false` to hide
the example. By default the form keeps input in memory. Set
`FLINT_DEMO_VENUE_DRAFTS=true`, run `go run . migrate` and restart the
Starter to enable explicit draft saving for 24 hours. Disabling storage
leaves its rows intact.

### Build a product collection

With independent login and Access, open **Product collections → New record**.
Enter a name, select **Northwind Works**, then search for **Desk Mat** and
**Cable Clip** under **Products**. Save and reopen the collection. Remove
one product, cancel the edit, and reopen it to see that both links remain.
Save the same edit to remove just the link. The product remains available.

The [registration](bootstrap/collections.go) limits a collection to one to five
active products from the selected seller. A change of seller requires a valid
selection for the new seller. The form saves the collection and its links in
one transaction. Access requires the collection permission for the operation
and list access to sellers and products.

Before changing a product's seller or moving it to trash, remove it from
every collection. If it is the last product, select a replacement in the
same edit. This keeps each collection editable under its seller's catalog.

### Review product and order changes

The independent catalogue with Access enables [history and audit](../../docs/actions-and-data.md)
by default. Run the migrations, then open a product and choose **History**.
[Product imports](../../docs/actions-and-data.md) use the same journal.
Setting `FLINT_DEMO_AUDIT=false` hides both screens and keeps imports in preview mode.
Before upgrading an existing catalogue, pause writes and follow the
[SKU migration steps](../../docs/actions-and-data.md#upgrade-the-starter-catalogue).

### Build an order

1. In **Demo orders**, create a record and select **Northwind Works**. Click
   **Add item** and search for **Desk Mat**. Enter a quantity of 2. Select
   **Cable Clip** on the next row and enter a quantity of 3. With the
   initial catalogue prices the total is RUB 3,600.00.
2. Move a row up or down. Switch to another seller to see incompatible
   selections flagged. Each row keeps its quantity while you choose a
   replacement. Choose **Delivery** to enter the required address.
3. Save and reopen the order. Edit a product's **Price** in kopecks, then
   change the quantity of that product on the order. The existing item keeps
   its original unit price. New items use the latest catalogue price. If a
   price changes between preview and save, review the new total and save again.
4. Edit a seller and open **Orders** to create or edit an order with that
   seller already selected. Saving the order leaves pending seller edits intact.

The [Go resource](bootstrap/orders.go) configures both clients. The
[reactive forms guide](../../docs/reactive-and-precognition.md) explains the dependencies,
price checks and row policy. The starter
stores money as integer kopecks. The migration gives existing products a
price of zero. Seeding leaves existing prices and orders unchanged. An order
and its 1–100 items are saved together. Each item has its own ID, position
and revision in `demo_order_items`. Moving the order to the trash preserves
its items for restoration. From the repository root, run
`make test-browser-orders` to try the React and Vue flows on fresh databases.

### Save part of an order

Run the pending migrations to add an empty billing address to existing orders.
Open a draft from **Demo orders** in two tabs. In the first, change an item
quantity, choose **Delivery**, enter an address and click **Save Shipping**.
In the second tab enter a billing address and click **Save Billing**. Both
addresses are saved. The new quantity and recalculated total remain a draft
in the first tab until you click **Save all changes**. Closing the form can discard that
draft while keeping both addresses.

Change the billing address in both tabs and save one. When the second editor
shows **Section changed**, compare the two values. **Use current values** takes
the saved address. **Keep my changes** retains your text for review. Click
**Save Billing** again to submit it.

The [order](bootstrap/orders.go) and [product](bootstrap/catalog.go) resources
use the same [section controls](../../docs/resource-forms.md). Try editing a
product's name, price and photo, then choose **Save Price**. The name and
photo selection stay in the editor. New records and records edited from a
seller's relation tab use the ordinary form-wide save.

### Confirm, process or cancel an order

Run the pending migrations. New and existing orders start as **Draft**.
In **Demo orders**, use the row menu or open a record to confirm it, start
processing and mark it complete. In **Filters**, select a **Status** to see
orders at a specific step. Only drafts can be edited or moved to the
trash, including from the seller’s **Orders** tab. Confirmation checks that
the seller still offers each item and keeps the saved unit prices. Later
steps use the saved lines even if a product leaves the catalogue.

You can cancel a draft, confirmed order or order in processing. Select a
reason and add a comment for **Other**. The comment accepts up to 65,535
bytes of UTF-8 text and cannot contain a null character. Cancellation requires the
`orders.cancel` permission in addition to the usual order permissions.
The independent panel owner has these permissions. A host using the
read-only catalogue has no order actions.

Select several orders to see how many qualify for each action. A bulk
cancellation uses one reason for all eligible orders. Flint checks the
selected revisions again and rolls back the whole change on conflict.
The [Go declarations](bootstrap/order_actions.go) configure both clients.
Run `make test-browser-actions` from the repository root to exercise them.

### Try product photo uploads

With independent login and Flint Access, the full starter enables product
photos by default. Add a seller in the panel or seed the demo catalog before
creating a product. Set
`FLINT_DEMO_PRODUCT_UPLOADS=false` to hide the photo field without disabling
catalog editing. The shared image profile accepts JPEG, PNG and WebP up to 2 MiB. Product records store a
disk key; the resource serves previews through the permission-checked route.

Use the Laravel Go `FILESYSTEM_DISK` setting: the default private local disk
or a private S3 bucket. Do not expose the bucket through a public policy.
For Docker, use a persistent volume for the private local disk or use S3.
This example never deletes replaced objects automatically.

Resumable MP4 uploads run in this starter alongside ordinary photo fields.
See the [video and WebSocket guide](VIDEO.md) for configuration.
You do not need a GoUploads worker for ordinary multipart file fields.

## Flint console commands

Run `go run . --help` (or `go run . list`) to see all built-in `flint:*`
commands. No authentication or feature flag is needed to list them or view
their help. If a command needs a disabled feature, it reports the missing
configuration and exits without running the operation.

## Flint accounts and the host login

The full starter defaults to separate Flint accounts. No flag is needed for the
interactive account command. An older `.env` setting of
`FLINT_INDEPENDENT_AUTH=false` remains an explicit opt-out: remove that line or
set it to `true`, then run the pending migrations to enable Flint accounts.

```sh
go run . migrate
go run . flint:admin:create staff@example.test
go run . serve
```

Open `/admin/login` and use the account you just created. Flint stores it in its own account catalog. The host still signs its seeded users in at `/login`, and each login has its own session and logout. The independent starter enables the dashboard, profile, personal settings, and project appearance governed by Flint Access. The starter enables **Access** at `/admin/access` by default in independent mode for owners and global access managers. Set `FLINT_ACCESS=false` to disable it. The starter enables `FLINT_ACCESS_DIRECTORY` by default in this mode to group **Administrators** and **Roles** under **Access** in the sidebar. The administrators page lists live independent Flint accounts, including those without panel access, plus their assigned roles and areas. Owners can move ordinary accounts to trash and restore them from the **Deleted** filter. Other global access managers can view the live list but cannot change account lifecycle. It does not list host Laravel users or enumerate AuthHub; linked local accounts appear as normal.

Optional: [issue one-time administrator invitations](../../docs/admin-invitations-and-profiles.md#independent-flint-panel) with the native Laravel workflow worker and a configured auth mail sender. This is off by default.
With `FLINT_ACCESS=false`, the independent starter displays project appearance
in read-only mode. With Access enabled, read-only role preview is enabled by
default. Use `FLINT_ACCESS_DIRECTORY=false` or
`FLINT_ROLE_PREVIEW=false` to turn off each feature independently.

To try the host model-backed category CRUD instead, set
`FLINT_INDEPENDENT_AUTH=false` and sign in at `/login` with the seeded
`admin@example.test` or `editor@example.test` account (password
`local-flint-demo` for both). In this mode Flint uses the host's team policies
and does not create separate Flint accounts.

To replace an existing administrator's password from a console, run `go run . flint:admin:password staff@example.test`. Flint prompts for the new password with input hidden, revokes the account's sessions and preserves its factors. The HTTP worker delivers the queued security notification when auth mail is configured.

For local password reset testing, run [Mailpit](https://mailpit.axllent.org/docs/api-v1/) on loopback and select it in the starter's `.env`.

```sh
docker run --rm -p 127.0.0.1:8025:8025 axllent/mailpit:v1.31.1
```

Set `FLINT_AUTH_MAILER=mailpit`, keep `APP_ENV=local` and `SERVER_HOST=127.0.0.1`, and set `APP_URL` to the origin you open in the browser, such as `http://127.0.0.1:8000`. Request a reset through **Forgot your password?** on `/admin/login` and open the test inbox at `http://127.0.0.1:8025`. `FLINT_AUTH_MAILPIT_ADDR` defaults to `127.0.0.1:8025`. Both the inbox address and the application origin must use a loopback IP. The inbox captures mail locally.

When running multiple independent Flint previews on the same loopback host, set a distinct `FLINT_LOCAL_ADMIN_SESSION_SUFFIX` for each, such as `react` and `vue`. Browsers share cookies across ports on the same host.

With the separate Flint login and Access enabled, **Queues** and **Workflows**
are on by default. The starter uses Laravel's database queue and workflow
journal in this mode unless you select other drivers. Run the normal
`go run . migrate` on an existing starter before opening the monitors. Set
`FLINT_QUEUE_MONITOR=false` or `FLINT_WORKFLOW_MONITOR=false` to hide either
screen. Explicit driver settings (including `QUEUE_CONNECTION=sync`) are
preserved. The monitors do not start any workers or send invitations.

When upgrading a starter that previously hid a monitor, check the environment
before restarting web and queue processes. Set `QUEUE_CONNECTION=sync` to keep
inline jobs if you relied on hiding Queues to select that mode. Set
`FLINT_ADMIN_INVITATIONS=false` to keep issuance disabled if you relied on
hiding Workflows with mail configured. Set `WORKFLOW_STORE` explicitly if you
already use a custom store. The database migrations follow the selected
drivers and invitation requirements. Apply them even with both screens hidden.

See the [queue monitor](../../docs/monitoring-and-observability.md) and
[workflow monitor](../../docs/monitoring-and-observability.md) guides.

### Run exports and imports in the background

The default `FLINT_BACKGROUND_OPERATIONS=auto` enables **My operations**
with the editable demo catalogue and `QUEUE_CONNECTION=database`. The catalogue
requires the independent login, Access and `FLINT_DEMO_CATALOG=true`. Setting
`FLINT_BACKGROUND_OPERATIONS=true` checks these prerequisites at startup.
Set it to `false` to keep only synchronous exports and imports.

After `go run . migrate`, start `go run . queue:work` in another terminal
from the same starter directory. Keep both processes on the same database,
application key and private local disk. In **Demo orders → Export**, choose
**Queue CSV** or **Queue XLSX**. You can close the tab and return to
**My operations** to download the result for up to 24 hours. Changes to
the selected data or your access can require a fresh export.

In **Demo products → Import**, check **Preview in background** before
choosing a file. Open **Review preview** in **My operations** to adjust
column mapping or confirm a clean preview. Applying requires the demo audit
journal. The worker must start the confirmed write within 15 minutes of
the completed preview, including time spent waiting in the queue. The report
remains available for 24 hours after commit subject to current access.

In a development build the panel footer shows the short Git revision when available. For a local `go run`, pass the branch with `FLINT_SOURCE_BRANCH="$(git branch --show-current)" go run . serve`.

## Edit your own profile

Set `FLINT_DEMO_PROFILE_EDITOR=true` and run `go run . migrate` before
starting the server. Open **Profile** from the account menu. Change the
display name, patronymic or job title, save, then reload. Clear an optional
field and save again. Both login modes use the stock React and Vue forms.

The [starter editor](bootstrap/profile_editor.go) stores application fields
by account namespace and subject. Independent Flint accounts keep their
built-in display name. Under host login the starter supplies the name too.
Turning off the example preserves the stored details. The separate resource
below demonstrates another administrator's business record.

From the repository root, run `FLINT_TEST_PROFILE_EDITOR=1 make test-browser`
and `FLINT_TEST_PROFILE_EDITOR=1 make test-browser-accounts` to exercise
both login modes on disposable databases.

## Extend a host administrator

The starter can show a separate **Admin profiles** resource. Use it to try
app-owned job titles and store assignments without adding fields to Flint's
account, session or role data. This example intentionally uses **host login**
and is off by default. Follow [Run the example](#run-the-example) for the host
assets and private `.env`, then run from the starter directory using a fresh
local database (no separate Flint account creation is needed):

```sh
export FLINT_INDEPENDENT_AUTH=false FLINT_DEMO_ADMIN_PROFILES=true
go run . migrate
go run . db:seed demo
go run . db:seed demo-admin-profile
go run . serve
```

Sign in through the site's `/login` as `admin@example.test` with the local demo
password `local-flint-demo`. Open **Admin profiles** in the panel and change the
editor's assigned store from Riverside to Hilltop. Save and reopen the record.
The host owner can edit business fields; the editor can enter Flint but cannot
open this resource or submit a store change, and a non-admin cannot enter the
panel. Profiles cannot be created or deleted from this resource and an
assignment does not change panel membership or roles. After the initial
`demo` seed, re-running only `demo-admin-profile` preserves existing edits. To run the
React and Vue browser acceptance, use
`FLINT_TEST_ADMIN_PROFILES=1 npx playwright test` from `examples/starter/web`.

The [host model](models/admin_profile.go) owns its Laravel relationships;
the [resource](bootstrap/admin_profile.go) picks the fields to display and
edit, and the [host policy](policies/admin_profile.go) controls read and update.
The store selector accepts only existing in-scope stores. The Resource uses
the stock Inertia list and form with either client, not a custom frontend.

Choose the extension surface based on what you need:

- For business fields and normal edit forms, register your own Resource over
  a host-owned Laravel model, as above. With **independent Flint accounts**,
  keep extra data in a host table keyed by the verified panel identity
  (`flint.PrincipalFrom(ctx)`, with both `Namespace` and `Subject` in the
  key). Use separate actor and target checks for administrator-managed
  changes; do not key by email or accept the actor identity from a form.
  Keep access and account lifecycle in Flint. This sample does not register
  the resource in independent mode or modify the stock administrator card.
- For a bespoke page, declare it in `flint.Module.Pages` and register a
  panel-relative `flint.Route` with that `Page`. A handler can return
  `inertia.Render(page, props)`. Use a server policy on each read and write
  route and, if you add a sidebar item, use the same read policy on its
  `flint.Navigation` entry. Register its client component under that ID in
  the [custom client build](../../docs/sdk.md#prepare-and-build).
  Keep the page in Flint's existing Inertia shell.

## Deploy the starter on Dokploy

The production example uses independent Flint accounts and disables SQL
inspection by default. To demonstrate inspection only on **Demo orders**,
set `FLINT_SQL_INSPECTOR=orders` for the HTTP service and recreate it.
The [same permissions](#use-your-existing-starter) apply. Remove the
override and recreate the service to disable it. The `auto` setting never
enables inspection in production.

1. Create a Docker Compose service from the Flint Git repository, select `main`, and set the Compose path to `./compose.dokploy.yaml`. Enable Dokploy's .env creation and deploy manually. Use the standard Dokploy network for the public `admin` service. PostgreSQL and the queue worker stay on the private Compose network. [Docker Compose in Dokploy](https://docs.dokploy.com/docs/core/docker-compose)
2. Set `APP_URL` to the public HTTPS origin with no path. Set a dedicated `POSTGRES_PASSWORD`. Generate `APP_KEY` as `base64:` followed by the output of `openssl rand -base64 32`. Generate `FIRST_ADMIN_SETUP_TOKEN` separately with `openssl rand -hex 32`. Keep the application key, database credentials and named PostgreSQL volume through redeployments.
3. Point the domain at service `admin`, port `8080`, and enable HTTPS. Keep the backend port reachable only through the trusted ingress. The image builds React and Vue from the checkout. React is the default. Set `FLINT_CLIENT=vue` to use the embedded Vue bundle. The web container prints its source revision, completes the normal Laravel `migrate --force`, and then serves HTTP. Set `FLINT_AUTO_MIGRATE=false` only if a release job or operator has already migrated that database before the app is started; the default is `true`. The startup command never seeds demo data. `GET /healthz` returns `204` when the writer and enabled Flint runtimes are ready. The stack builds one Flint image for the `admin` and `worker` containers;
   only their commands and environment differ. PostgreSQL migration locking requires at least two pooled connections.
4. Open `/admin/login` and follow the registration link on a new database, or open `/admin/auth/register`. Complete registration with the setup token and configure MFA. Remove the setup token from Dokploy after the first successful registration. Existing accounts persist on redeploy. The starter applies schema migrations without loading demo data.

To enable [local MCP](#local-mcp-client), set `FLINT_MCP=true` in Dokploy.
For reviewed product changes also set `FLINT_MCP_PROPOSALS=true` and keep
the demo catalogue and audit enabled. Both switches default to `false`.
Redeploy with environment file creation enabled so the web process runs
the migrations. If automatic migration is disabled, run
`flint-starter migrate --force` before starting the updated services.
Check `printenv FLINT_MCP FLINT_MCP_PROPOSALS` in both services and
`flint-starter list | grep -E '(^|[[:space:]])flint:mcp([[:space:]]|$)'` in `admin`. Supply
`FLINT_MCP_TOKEN` only to the individual stdio process. Keep it out of
Dokploy's shared environment. From the repository root, `make test-dokploy-mcp`
checks the Compose configuration with synthetic values.

The HTTP service alone receives the [remote settings](#remote-mcp-client).
Set `FLINT_MCP_REMOTE=true` for remote reads. To let the assistant submit
product creation and price changes for staff review, also set
`FLINT_MCP_REMOTE_PROPOSALS=true` and redeploy with migrations enabled.

With the standard Dokploy network, Compose resolves `dokploy-traefik` at
startup and trusts its private address so login limits use each visitor's IP.
An explicit `TRUSTED_PROXIES` list of IP addresses or CIDRs overrides the
lookup. Laravel Go v0.4.0 trusts only the immediate peer when `TRUSTED_PROXIES=*`. List each trusted proxy address or CIDR for a multi-hop setup.
If the Docker name cannot be resolved, the starter logs a warning
and uses the direct peer address. Restart Flint if Traefik is recreated with
a different address. [Dokploy Traefik setup](https://docs.dokploy.com/docs/core/manual-installation)

Resumable MP4 upload is enabled by default in Dokploy; set `FLINT_STARTER_VIDEO=false` to turn it off. See [Enable MP4 in the Dokploy starter](VIDEO.md#enable-mp4-in-the-dokploy-starter)
for the image flag, persistent spool and private local/S3 disk.

The stack uses PostgreSQL 18 and mounts its named volume at `/var/lib/postgresql`. An existing PostgreSQL 17 database needs a major-version upgrade with `pg_upgrade` or a dump and restore before it can run on 18. Keep the PostgreSQL 17 volume until the upgraded database has been verified. [PostgreSQL image storage](https://hub.docker.com/_/postgres#pgdata) · [PostgreSQL upgrade policy](https://www.postgresql.org/support/versioning/)

The Compose starter enables the Flint account catalog, Flint Access and required MFA. The email factor is separately configurable through `FLINT_MFA_EMAIL`. Set `FLINT_AUTH_MAILER=notifyhub` together with `NOTIFYHUB_URL`, `NOTIFYHUB_PROJECT_KEY` and `AUTH_MAIL_FROM` to test email confirmations, password reset and change notifications. For `NOTIFYHUB_URL`, use the HTTPS gateway origin (for example, `https://notify.example.com`) or its reverse-proxy prefix (for example, `https://example.com/notify`), not a full API endpoint. Flint appends `/v1/notifications` and uses encrypted queue ownership. Set a dedicated site key and a sender approved by that site. Flint records `handed_off` after the gateway durably accepts the message. Check NotifyHub delivery status and the test inbox separately. Only explicit Resend/SES transports report provider acceptance directly. If a code is replaced after a handoff is in progress or finished, the earlier email can still arrive but its code is invalid. To use Laravel mail, select `FLINT_AUTH_MAILER=resend` with `RESEND_API_KEY`, or `FLINT_AUTH_MAILER=ses` with the AWS settings. Both Laravel mailers require `MAIL_FROM_ADDRESS`. Keep the transport and sender stable while deliveries are pending. Leave `FLINT_AUTH_MAILER` empty to run with local TOTP and the security audit.

Set `FLINT_AUTH_CODE_DIGITS=8` to use eight-digit email confirmations. The
default is six. Password reset links and codes are single-use and expire after
60 minutes by default. Set `FLINT_PASSWORD_RESET_MINUTES` to a positive integer
to change the lifetime for newly issued resets. Set `FLINT_REMEMBER_DURATION`
to a Go duration such as `168h` to configure the local **Remember me** limit.
AuthHub sessions follow the provider's rules. With Flint Access enabled, the
owner can edit the project brand in Settings.

To test AuthHub, register a separate client with the exact callback `https://<flint-host>/admin/auth/sso/callback`. Set `FLINT_SSO_ISSUER`, `FLINT_SSO_CLIENT_ID`, `FLINT_SSO_CLIENT_SECRET` and `FLINT_SSO_STORAGE_KEY`. Generate the storage key separately with `openssl rand -base64 32`. Set `FLINT_SSO_PROJECT_ID` if the client needs an explicit project binding and `FLINT_SSO_LABEL` to customize the sign-in button label (default `SSO`). The Dokploy service enables the SDK reverse-proxy mode. Sign in locally, open **Account**, and link the SSO identity there. With required MFA, AuthHub must confirm its own second factor. If the attempt stops for missing MFA, configure the factor in AuthHub and explicitly restart sign-in. Leave the issuer empty to disable this adapter.

To offer a separate work login, set `FLINT_OIDC_ISSUER`, `FLINT_OIDC_CLIENT_ID`
and `FLINT_OIDC_CLIENT_SECRET`. Register `/admin/auth/sso/work/callback` under
your HTTPS origin. Replace `/admin` with the configured base. Set
`FLINT_OIDC_LABEL` for the button and `FLINT_OIDC_MFA_AMR` for required MFA.
Use either adapter or both. Leave both issuers empty for local-only login.
Read the [session limits and upgrade instructions](../../docs/admin-auth.md#connect-independent-accounts-to-sso)
before enabling these options.

### Administrator invitations

With independent accounts, Flint Access, a configured auth mailer and
`WORKFLOW_STORE=database`, the starter shows **Invite administrator** to the
owner by default (`FLINT_ADMIN_INVITATIONS=auto`). Set it to `false` to hide
invitations even when password-reset email is configured. With `true`, a
missing prerequisite is a startup error rather than a hidden feature.
The Dokploy Compose file forwards this setting to the container.

Dokploy starts the native Laravel `queue:work` command as the private `worker`
service. It uses the same database, queue connection and workflow store as
`admin`. The worker waits for the `admin` health check after migrations; it
does not run migrations or serve HTTP. Do not assign it a domain or port.
The worker has one minute to finish active work on shutdown. Increase
`stop_grace_period` if you add jobs that need longer to finish and acknowledge.
After deploying, check the `worker` logs and verify that a test invitation
appears in the expected inbox. If you already run an external worker for this
starter, remove the duplicate process from your deployment.
The web process still runs Flint's auth mail outbox. A queued invitation is not
confirmation of email delivery.

Both services mount the `flint-operations` volume at
`/app/storage/app/private/flint-operations` for private exports and import
sources. An external worker must share this directory with the web process.
The queue worker also recovers stalled background operations and cleans
expired files while the module is enabled.

For periodic recovery, run the separate native `flint-starter schedule:work`
process if needed, using the same starter configuration. This Compose file
does not start the scheduler.

For emergency recovery in Dokploy, generate a new secret with `openssl rand -hex 32`, set `FLINT_RECOVERY_EMAIL` to the existing account and `FLINT_RECOVERY_TOKEN` to that secret, then redeploy. Complete recovery and confirm the new authenticator in the browser. Remove both settings after recovery. The stored record prevents reuse of a consumed secret.

Use `FLINT_SOURCE_REVISION` only for builds whose source context lacks ordinary Git checkout metadata. Supply the full commit SHA for that exact checkout. The build rejects a missing or malformed revision. Restore a prior image with the existing volume only while its binary supports the migrated schema. Enable mandatory MFA only after any previous process capable of password-only authentication has stopped.

The container embeds the source revision and detects the branch from a symbolic Git checkout. Set the optional `FLINT_SOURCE_BRANCH` build argument when building from a detached checkout or a source archive. Release builds with a Flint version tag display that version.

## Watch a category live

Enable realtime with `FLINT_REALTIME=true`. With the regular host login (`FLINT_INDEPENDENT_AUTH=false`), the category pilot uses the host's database sessions and the embedded WebSocket gateway. The embedded gateway uses the application's origin from `APP_URL` and derives its signing key from `APP_KEY` unless `REVERB_APP_SECRET` is set. Build the host assets and run `go run . migrate` before starting the application. Independent Flint sign-in uses realtime for [upload status](VIDEO.md#receive-upload-status-over-websocket) and can opt into [a standalone gateway](VIDEO.md#use-a-separate-gowebsockets-process).

Open `/categories/1/live` for the seeded **Office** category. Open the same page in another tab and edit the category at `/admin/categories`. After a committed edit, the private channel signals the live views to read the record again. The state API checks the current session, panel access, and team on every read. Background reads leave the session's idle deadline in place. The gateway renews subscriptions against these same sources within the pilot's five-second access window. If Laravel reports a CSRF token mismatch during channel authorization, use **Reload page** to get a fresh CSRF token.

For HTTPS, set `APP_URL` to the browser-facing HTTPS origin. If a reverse proxy terminates TLS, list its IP or CIDR in `TRUSTED_PROXIES`, send `X-Forwarded-Proto: https` and forward the WebSocket upgrade on `/app/`. Echo uses WSS on the same origin. The local acceptance test runs the starter with a temporary SQLite database and an Nginx TLS proxy. With Chromium, `nginx`, `openssl` and `sqlite3` available, run `sh web/test-realtime-pilot.sh` from the starter directory.

## Local Inertia DevTools

DevTools is off by default. Set `INERTIA_DEVTOOLS_ENABLED=true` in the starter's
`.env`, keep `APP_ENV=local`, and restart. Open the app via `localhost` or
`127.0.0.1` and use the Inertia tab in the browser's
[Inertia DevTools extension](https://inertiajs.com/docs/devtools) to inspect
routes and page props. Laravel refuses non-loopback requests and does not
enable the recorder in production. Do not forward the flag into a deployment.

## Edit a formatted message

**Demo messages** is enabled by default with the full starter's independent Flint
accounts and built-in Access. Set `FLINT_DEMO_MESSAGES=false` to hide it.
To add the sample post locally, run from `examples/starter`:

```sh
go run . migrate
go run . db:seed demo-message
go run . serve
```

Sign in as an owner and open **Demo messages → A morning by the coast → Edit**.
Change the subject or formatted body, save, then open the record again. Use
headings, bullet or numbered lists, bold and italic, or the undo/redo controls.
The editor works in React and Vue; only a plain-text excerpt appears in the grid.
The grid shows the record ID. Select messages on the current page to move
them to trash together; if any selected version has changed, none are moved.
The seeder adds a saved example and two images on Laravel's private `local`
disk. Use **Insert image** to place both samples in the body, use the arrows
to move an image, then save and reopen the same record. **Remove image from text**
removes the placement without deleting the disk object. Running the seeder again
leaves edits and existing files intact. Nothing is sent.
See [Formatted text](../../docs/files-and-richtext.md#formatted-text).

On the Dokploy starter, leave `FLINT_DEMO_MESSAGES` enabled and let the normal
migration step run. In the **admin** container console run
`flint-starter db:seed demo-message --force` once. Startup does not seed the
demo automatically. The Compose volume retains the sample images on container
replacement.

Run `make test-browser-messages` from the repository root to verify the editor
in both clients, and `go -C examples/starter test -count=1 -run '^TestStarterFormattedMessages$' .`
for the starter SQLite HTTP check.

Open a saved post and choose **Attachments** to see its separate attachment list.
**Move to trash** hides the post and its attachments without deleting the files.
Use the **Deleted** filter and choose **Restore** to bring the post and attachments back.
**Attach a file** starts the normal Resource create form with that post selected.
Choose a PDF, plain-text file, JPEG, PNG, WebP, MP4 or WebM. This starter's
attachment field uses multipart with an 8 MiB limit. The attachment uses the
original filename unless you supply another name.

In the body of a saved post, choose **Insert image** or **Insert video** to
pick an existing post attachment or upload one without leaving the editor.
For images, keep the untouched original or preview and align a crop before
uploading. Videos are inserted and played as uploaded, without transcoding.
Uploading creates the attachment immediately; save the post to persist its
position in the text. If you leave without saving, the upload is still in that
post's **Attachments**, not in the published body. The optional standalone
resumable video field remains separate and is not shown in the inline picker.

Download from the table; edit an image attachment to find **Preview image**.
**Delete** removes the relationship, not the original object. Remove inline
placements from the post and save before detaching a file that is still used.
The host owns the disk, retention and cleanup.

## Remote MCP client

Follow [Remote MCP with OAuth](../../docs/mcp.md#try-the-starter) to
connect a registered client over HTTPS. The starter can expose demo product
reads with `FLINT_MCP_REMOTE=true`, an external introspection endpoint and
a trusted mapping from Flint account IDs to subjects. It defaults to off.
Dokploy passes the remote settings to `admin` alone. Use **Settings → MCP
clients** to grant or revoke access. A local key cannot authenticate here.

To enable remote proposals, set `FLINT_MCP_REMOTE_PROPOSALS=true`, keep
the demo catalogue and audit enabled, then migrate and restart the starter.
Use the public HTTPS origin of the panel for `APP_URL` so the assistant
can return a review link. Configure the assistant to request
`flint.read flint.propose`. In **Settings → MCP clients**, grant the
Inventory assistant product reads and select the individual operations.
Creation requires seller reads as well. Existing read grants stay read-only.

Only the employee who granted access can approve or reject a proposal in
Flint. Approval expires after at most 15 minutes, sooner if the original
access token or grant expires. A refreshed token does not extend this time.
Revoking or replacing the grant makes its pending proposals inaccessible.
The local and remote switches are independent. Enabling remote proposals
alone keeps seller reads and proposals unavailable to personal keys.

## Developer MCP

Follow [Connect an IDE to the starter](../../docs/mcp.md#connect-an-ide-to-the-starter)
to inspect the local product and seller forms or the selected React or Vue
build. The command is `go run . flint:mcp-dev`. It requires an explicit
`APP_ENV=local`, `FLINT_MCP_DEV=true`, a developer key fingerprint and
a separate launcher credential. Keep these developer settings out of Dokploy.
Both login modes work. The command needs no sample data or MCP migrations.

## Local MCP client

The [MCP guide](../../docs/mcp.md#try-the-starter) walks through connecting
a local client to demo orders and products. Set `FLINT_MCP=true` with the
independent login, built-in Access and demo catalogue enabled. Run
`go run . migrate` from `examples/starter` and restart the panel. Open
**Settings → MCP keys** to issue a personal key. Supply `FLINT_MCP_TOKEN`
only to the process launched by the client with the `flint:mcp` argument.

To [try reviewed product changes](../../docs/mcp.md#propose-a-change), also
set `FLINT_MCP_PROPOSALS=true` before migration and keep demo auditing
enabled. Both MCP switches default to off. With `mcp.propose` and the
resource permissions, issue a key with creation or price updates selected.
For creation, separately select read access to seller IDs and names. The
key owner reviews the proposal in the panel within 15 minutes.

Select order summaries and grant `mcp.summary` to
[compare totals](../../docs/mcp.md#summarize-visible-orders) with the table.
Set `FLINT_MCP_COMMANDS=true` alongside proposal support to try
[direct, reviewed and queued edits](../../docs/mcp.md#delegate-updates).
The same declaration includes author-owned post titles and reviewed order
cancellations on stdio. Use a fresh key and explicitly select the fields.
Keep web and queue workers on the same configuration.

## Run the checks

Run `go -C examples/starter test .` from the module root to verify the starter's
migrations, wiring, and demo resources on SQLite. Multi-engine SQLite/PostgreSQL/MySQL
contract suites live in the core `e2etest/`, `internal/`, `datagrid/`, and adapter
packages (`make test-integration-db` / `make check-all-docker`).

Run `make test-browser-relations` for the React and Vue demo catalog scenarios
with local SQLite fixtures.

Run `make test-browser-sections` for independent saves in React and Vue on
SQLite (which `make check-all` runs). Optional `make test-browser-sections-sql`
exercises the same scenarios on PostgreSQL and MySQL when supplied with fresh,
empty databases:

| Client | PostgreSQL | MySQL |
| --- | --- | --- |
| React | `FLINT_TEST_SECTIONS_REACT_POSTGRES_URL` | `FLINT_TEST_SECTIONS_REACT_MYSQL_URL` |
| Vue | `FLINT_TEST_SECTIONS_VUE_POSTGRES_URL` | `FLINT_TEST_SECTIONS_VUE_MYSQL_URL` |

Use different database names for the two clients and discard the databases after the run.

The [independent consumer](web/testdata/consumer/action_desks.go) adds
TicketDesk and OrderDesk under `/panel`. It registers its own ticket migration
and seeder, and uses the starter's existing order cancellation action. Run
`make test-browser-action-forms` for both packaged clients on SQLite (which
`make check-all` runs). Optional `make test-browser-action-forms-sql` runs the
same scenarios on PostgreSQL and MySQL with four empty databases:

| Client | PostgreSQL | MySQL |
| --- | --- | --- |
| React | `FLINT_TEST_ACTION_FORMS_REACT_POSTGRES_URL` | `FLINT_TEST_ACTION_FORMS_REACT_MYSQL_URL` |
| Vue | `FLINT_TEST_ACTION_FORMS_VUE_POSTGRES_URL` | `FLINT_TEST_ACTION_FORMS_VUE_MYSQL_URL` |

The [browser tests](web/tests/action-forms.spec.js) move tickets, cancel an
order, revoke an operator's access and recover from a conflict. See
[using an action on a custom page](../../docs/actions-and-data.md#use-an-action-on-a-custom-page)
for the Go, React and Vue contracts.

Run `make test-browser-operations` from the repository root to exercise
background exports and confirmed imports in both clients. Each test server
uses a temporary SQLite database and replaces its Laravel queue worker
after the first job.

Run `make test-browser-mcp` for key issuance, remote grants, revocation and
proposal decisions in React and Vue. Run
`go -C examples/starter test -count=1 -run '^TestStarterRemoteMCP' .`
for a local TLS issuer with OAuth, the SDK and the real panel. Run
`go -C examples/starter test -count=1 -run '^TestStarterMCP(Proposals|Stdio)$' .`
for the SDK client and starter executable. The root package runs SQLite
automatically. Provide separate disposable databases for `TestMCPAccess`
and the grant and proposal tests.

| Test | PostgreSQL | MySQL |
| --- | --- | --- |
| `TestMCPAccess` | `FLINT_TEST_MCP_POSTGRES_URL` | `FLINT_TEST_MCP_MYSQL_URL` |
| `TestMCPQueueAccountRace` | `FLINT_TEST_MCP_QUEUE_POSTGRES_URL` | `FLINT_TEST_MCP_QUEUE_MYSQL_URL` |
| `TestMCPProposals` | `FLINT_TEST_MCP_PROPOSALS_POSTGRES_URL` | `FLINT_TEST_MCP_PROPOSALS_MYSQL_URL` |
| `TestRemoteMCPGrant` | `FLINT_TEST_MCP_REMOTE_POSTGRES_URL` | `FLINT_TEST_MCP_REMOTE_MYSQL_URL` |
| `TestRemoteMCPProposals` | `FLINT_TEST_MCP_REMOTE_PROPOSALS_POSTGRES_URL` | `FLINT_TEST_MCP_REMOTE_PROPOSALS_MYSQL_URL` |
| `TestRemoteMCPMixedBudget` | `FLINT_TEST_MCP_MIXED_PROPOSALS_POSTGRES_URL` | `FLINT_TEST_MCP_MIXED_PROPOSALS_MYSQL_URL` |
| `TestRemoteMCPReadOnlyStdio` | `FLINT_TEST_MCP_READ_ONLY_STDIO_POSTGRES_URL` | `FLINT_TEST_MCP_READ_ONLY_STDIO_MYSQL_URL` |

Run `go -C examples/starter test -count=1 -v -run '^TestIndependentStarterAccess$' .` to verify the independent starter's Access page wiring on SQLite. The SQL catalogue suite (`go test -count=1 -v ./internal/rbacsql -run '^TestStore$'`) and administrator directory SQL suite (`go test -count=1 -v ./e2etest -run '^TestAdministratorDirectoryDatabases$'`) verify SQLite, PostgreSQL, and MySQL via `FLINT_TEST_RBAC_*` and `FLINT_TEST_DIRECTORY_*`.

From the example directory, run `npm --prefix web exec -- playwright install chromium` and `npm --prefix web test` to exercise the two built-in panels. The browser tests start two localhost processes and create their own temporary databases. Set `FLINT_TEST_LEGACY_POLICIES=true` to exercise the original request-based panel and appearance callbacks in both clients. Override `FLINT_REACT_PORT` and `FLINT_VUE_PORT` if needed.

With Python 3 installed, run `./web/test-clean-consumer.sh` to install a release-shaped Go artifact in an independent temporary module and build both SDKs. In React and Vue the consumer replaces the sidebar, supplies its own description field, and overrides the project appearance control. The check verifies the custom components in Chromium and exercises startup errors for incompatible builds.

The [training example](web/testdata/consumer/training.go) in that consumer
uses a second SQLite database without revision columns. A session can have
up to two active instructors from its campus. Two browser tabs exercise a
conflict when only the instructor links change. The custom
[React](web/testdata/consumer/TrainingPlanner.tsx) and
[Vue](web/testdata/consumer/TrainingPlanner.vue) pages also use the SDK's
`ChoicePicker` independently to shortlist instructors from a host endpoint.

To move the panel while keeping the example website and external routes separate,
set `FLINT_BASE_PATH=/panel`. A root mount (`FLINT_BASE_PATH=/`) reserves `/`
for Flint and moves the example website and its own sign-in to `/site` and
`/site/login`. If you use AuthHub, register the new callback before switching,
for example `https://your-host.example/panel/auth/sso/callback`.

### Local monitoring demo

In an isolated local starter with SQLite and a Flint administrator, run:

```sh
export FLINT_MONITOR_DEMO=true QUEUE_CONNECTION=database WORKFLOW_STORE=database
go run . migrate
go run . db:seed demo-monitoring
go run . serve
```

The **Queues** page shows a separate **Demo jobs** queue with three ready
and two delayed no-op jobs, and **Workflows** shows completed, failed and
cancelled **Demo order** runs. No invitations are created and no mail is
sent. The fixtures are not seeded at startup. The flag is honored only in
`APP_ENV=local` on SQLite with both monitors enabled and without a separate
writer, read replicas or named database connections.
Use a disposable local database, not a copy of production data.

The current React and Vue clients open both monitors inside the panel layout.
Custom clients built before the monitor pages were added keep the standalone
view until rebuilt. Run `make test-browser-monitoring` from the repository root
to check both clients against disposable SQLite databases.

For a separate private demo service in Dokploy, set these values in
`admin.environment` of that service's Compose definition or override, not
just in the Dokploy project variables. The stock `compose.dokploy.yaml`
uses production mode and PostgreSQL.

```yaml
APP_ENV: local
FLINT_MONITOR_DEMO: "true"
QUEUE_CONNECTION: database
WORKFLOW_STORE: database
DATABASE_URL: sqlite:/app/storage/monitor-demo.sqlite
```

Mount a separate writable volume at `/app/storage`. Do not reuse the
production application's database or its connection overrides. Once the
demo service is healthy, open its `admin` container terminal and run:

```sh
flint-starter db:seed demo-monitoring --force
```

This manual command does not change the default Dokploy PostgreSQL deployment
or startup behavior. Demo mode is intended for a private test service only.

### Optional Products TUS example

The default starter's read-only demo catalog and ordinary resource uploads are
unchanged. To exercise resumable uploads on an **editable existing Products
record** in an isolated Laravel app with the real Flint React and Vue clients,
use the separate [GoUploads integration](../../integrations/gouploads/README.md)
and run `make test-starter-uploads` from the repository root. It starts only
loopback test services and does not need the starter's database, accounts,
.env, or production workers. Configure the documented disposable SQL and S3
fixtures to cover the full matrix.
