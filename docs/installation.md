# Installation

## Try Flint locally

If you want to see the panel before installing it into your app, clone the
repository and run this from its root:

```sh
make minimal-vue
```

Use `make minimal-react` to try React instead. The command prints a temporary
password and local address. Open the address, follow **Open Flint**, and sign
in with that password. This example uses the embedded UI and does not require
Node.js or a database. It is for local previews, not production authentication.

For a working database, starter resources, and a separate administrator
account, follow [Run the starter](../examples/starter/README.md#run-the-example).

## Add Flint to your Laravel Go app

Choose [a separate panel login](#new-project-without-a-site-login) for an
application without authentication, or [keep your site's existing login](#existing-site-with-a-staff-policy).
For Laravel Go 0.3.0, start with the [upgrade checklist](upgrade-from-177.md).

### New project without a site login

This walkthrough uses Go 1.27.5, the [official application template at
v0.4.0](https://github.com/laravel/go/tree/v0.4.0) and PostgreSQL. The template
has a welcome page and a session guard but no login form. Its module is
`app`. Adjust the `app/bootstrap` import if you chose a different module path.

Start from a fresh checkout, with an empty PostgreSQL database you own.
Set `DATABASE_URL` in the new `.env` to that database. Keep
`SESSION_DRIVER=database` for the site and set `APP_URL` to the origin you
will open, for example `http://127.0.0.1:8000`. Generate a key once for
this new project.

```sh
git clone --branch v0.4.0 --depth 1 https://github.com/laravel/go.git shop
cd shop
cp .env.example .env
# Configure the database and application URL in .env before continuing.
go run . key:generate
go get github.com/assurrussa/flint@f299e1617d2d
```

The first-login walkthrough pins `f299e1617d2d`. It predates the
[page and widget policy options](extensions.md#generate-a-page-or-dashboard-widget)
and the [versioned resource and module generators](resource-modules.md).
For those features, install a reviewed Flint revision that includes them
with `go get github.com/assurrussa/flint@COMMIT`, replacing `COMMIT` with
its full hash. Keep the resulting `go.mod` and `go.sum`. The template
starts with `go 1.27` and the pinned Flint dependency raises it to
`go 1.27.5`. The framework stays at `go.laravel.com v0.4.0`.

Replace `main.go` in this fresh project with the [complete entry point](../testdata/first-login/main.go).

```go
package main

import (
    "log"
    "os"

    "app/bootstrap"

    "github.com/assurrussa/flint"
)

func main() {
    panel := flint.New(flint.Config{
        Client:   flint.Client(os.Getenv("FLINT_CLIENT")),
        BasePath: os.Getenv("FLINT_BASE_PATH"),
    }, flint.IndependentAuth(flint.IndependentAuthConfig{}), flint.Dashboard())
    if err := panel.Run(bootstrap.Options()); err != nil {
        log.Fatal(err)
    }
}
```

```sh
go mod tidy
go run . migrate
go run . flint:admin:create owner@example.test
SERVER_HOST=127.0.0.1 go run . serve
```

Enter the password twice. Open `/admin` and sign in at `/admin/login`.
The first account becomes the [independent owner](admin-auth.md#set-up-the-first-administrator).
Creating a second account leaves it without owner privileges.
For Vue and a different prefix, restart with
`FLINT_CLIENT=vue FLINT_BASE_PATH=/office SERVER_HOST=127.0.0.1 go run . serve`.
The login is now `/office/login`.

Both panel clients ship with Flint. The site's own Inertia welcome page
at `/` needs its Vite assets. Run `npm ci && npm run build` in the
application directory for that page. The embedded panel works before this
step. Only a [custom panel client](#choose-how-to-extend-the-panel)
needs its own Flint build.

### Existing site with a staff policy

Keep the site's Laravel session guard, migrations and sign-in form. Leave
`IndependentAuth` out. Use the following registration in the entry point
above, with a real staff check for your directory.

```go
panel := flint.New(flint.Config{
    Client:    flint.Client(os.Getenv("FLINT_CLIENT")),
    BasePath:  os.Getenv("FLINT_BASE_PATH"),
    LoginURL:  "/staff/sign-in",
    Authorize: authorizeStaff,
}, flint.Dashboard())
```

The [complete host example](../testdata/first-login/host/main.go) uses
`auth.Attempt` and a host-owned `users.is_staff` flag. `authorizeStaff`
takes `(context.Context, flint.Principal)` and returns `nil` only for verified
staff. Other signed-in users receive HTTP 403 via `resource.ErrForbidden`.
A guest goes to the configured site login, which defaults to `/login` if
omitted. A panel prefix change leaves this route alone. In the site's
sign-in handler, use `panel.URL("/")` as the destination after a successful
login to return to the configured dashboard. Keep existing site routes and
API endpoints when adding the panel. The dashboard itself adds no database
tables.

To add role management without changing who signs in, follow the
[Access migration](access.md#move-an-existing-site-to-access).

### Reproduce the first login

Run `make test-first-login` from a Flint Git checkout after installing the
[Starter's browser tools](../README.md#build-and-check-flint) and pulling
`postgres:17-alpine` with Docker. The test exports the official template
at its pinned commit, starts with an empty Go module cache and installs
Flint from a local file proxy pinned to the current commit. It uses no
`replace`. Set `FLINT_FIRST_LOGIN_TEMPLATE` to an existing local clone of
`laravel/go` containing the tag to avoid another clone. Set `FLINT_REPORT_DIR`
to a directory to retain the resulting `go.mod` and `go.sum`.

The test uses disposable PostgreSQL databases and Chromium to verify both
embedded clients, the owner CLI, host admission, the welcome page, the
version API and the first Access grant.

## Choose how to extend the panel

1. **Built-in UI.** Use the [model example below](#add-products-to-the-same-panel).
   The embedded clients need no Node.js, Starter application or separate login.
2. **Go module.** With host authorization, run
   `go run . flint:make:module --auth=host Catalog`. Pass a policy to the
   generated `CatalogModule(authorizeCatalog)` and add it to `flint.New`.
   A nil policy denies both navigation and the direct route. With Access
   installed, use `go run . flint:make:module Catalog` and explicitly grant
   the generated permission. The default generator still targets Access.
   Switching modes generates a different function signature. Use a fresh
   name to keep any local edits. For a new Access installation, see how
   [the host verifies the first owner](backoffice.md#install-and-extend).
3. **Custom UI.** For your first client, an absent `dist` or an incompatible
   manifest, run the standalone generator in the host Go module. It uses the
   installed Flint version and does not boot the host.

```sh
go run github.com/assurrussa/flint/cmd/flint-ui -client react
cd flint-ui/react
# Add your pages, fields or extensions here.
npm ci
npm run typecheck:extensions
npm run build
```

Use `vue` in both places for Vue. Point `Config.ClientFS` at the **contents**
of `dist` and register the matching [custom page](custom-pages.md) after
building. Once the app boots, `go run . flint:prepare-ui` refreshes its selected
SDK. In an existing client, run `npm install --package-lock-only ./flint-sdk.tgz`
before `npm ci` to refresh the archive integrity. Keep your Vite configuration.
For older clients, [adopt the extension check](catalog-package.md#check-installed-extensions)
and merge any missing development dependencies before refreshing the lockfile.
Keep your existing TypeScript settings and local overrides.
Run `go run . flint:doctor --json` from the host root after startup succeeds.

### Match a custom client to the registered resources

The embedded React and Vue clients include the Slug editor. A custom
contract-9 build can keep serving resources that do not need that editor
after a Go-only upgrade. If an editable resource uses the built-in Slug
control, including in an independently saved section, registration requires
`slugEditor: true` in `flint-manifest.json`. This applies to the Starter's
editable `demo-sellers.slug` field. A plain text field named `slug` does
not require this capability.

Registration stops before Artisan is available when the selected client
lacks a required editor. The error identifies the resource and field.
From the host module, refresh the installed client with the standalone
command. Use `vue` instead of `react` in both places for Vue.

```sh
go run github.com/assurrussa/flint/cmd/flint-ui -client react
cd flint-ui/react
npm install --package-lock-only ./flint-sdk.tgz
npm ci
npm run typecheck:extensions
npm run build
```

Deploy the complete new `dist` directory. To roll back, restore the previous
server and its matching directory together. Never add a capability flag by
hand to an older build.

Once the host starts, inspect the `info` object from `flint:doctor --json`.
`goModuleVersion` identifies the installed Go module when build information
provides a version. Local replacements can omit it. `sdkVersion` and
`sdkFingerprint` identify the SDK used to build the selected client.
Older clients can omit both. `contract` identifies the manifest format and
`capabilities` lists the features the client declares. `bundleVersion`
identifies the deployed files, including host extensions. The server still
checks every asset listed in the manifest against its SHA-256 digest.

### Check deployment readiness

After applying migrations, check the same configuration that the web process
will use. Run this command before directing traffic to the new version.

```sh
go run . flint:doctor --strict --json
```

The command returns exit code 1 and a JSON report with `ok: false` if a
required check fails. Read the failed check's `connection` and `id`.

| Check | What to verify |
| --- | --- |
| `database.connection` | The writer is reachable and can read the migration ledger and schema metadata. |
| `database.migrations` | Run the missing migrations on the indicated writer. |
| `database.schema` | Inspect the reported table, its required columns and the configured prefix. Restore the intended settings before retrying. |

The strict check reads the actual tables of enabled built-in storage modules
under the resolved panel prefix. It also checks journal and business import
storage on their own connections. With a configured journal, resource exports
and staff profile edits require journal tables on the application writer even
when record history uses a separate database. A host-authenticated dashboard with no
storage modules needs no database. Application tables and external packages
with their own storage still need their own deployment checks. For custom
module migrations, Flint checks their registration in the migration ledger.

Doctor never runs migrations or repairs tables. Without `--strict`, the
existing diagnostic mode treats pending panel migrations as warnings and
does not require physical schema verification for the panel.

### Running HTTP services

Registering `panel` in `options.Packages` fits a host that owns the lifecycle.
To let Flint manage the panel's HTTP services, use `return panel.Run(options)`
at your command entry point. It registers the package, dispatches Laravel's
commands and joins the services before closing the app. Only a serving HTTP
host starts them. Migrations, console commands and queue workers do not.

### Keep list policies efficient

Create the lookup once during panel composition with
`lookup := laravel.OnceFor(loadStaff)`. Key it by the verified Flint principal
and any tenant that affects the read. Share directory reads within the
current HTTP request and check each row independently.
See [Measure list policies](access.md#measure-list-policies).

## Add products to the same panel

Start with your application's [Product model](../examples/laravel-resource/models/product.go)
and migrations. Declare `Revision int64` and `DeletedAt *time.Time` directly on
the model. Use a big integer `revision` column for concurrent edits and a
nullable `deleted_at` timestamp for [reversible deletion](datagrid.md#resource-trash).
Every writer must advance the revision. Import `github.com/assurrussa/flint/resource/fields`
for the field declarations.

In the [existing site](#existing-site-with-a-staff-policy), import your
model package as `models`. Use the following body of `main` with your
staff policy, product scope and operation policy. This assumes
`bootstrap.Options()` already registers the site's sign-in route. If you
register routes in `main`, keep those options and pass them to `panel.Run`.

```go
products := flint.Model(flint.Resource[models.Product]{
    Key: "products", Title: "Products",
    Fields: []flint.Field{
        fields.Text("name", "Name", fields.Editable(), fields.Required(), fields.Searchable()),
        fields.Integer("price", "Price in cents", fields.Editable(), fields.Required(), fields.Sortable()),
        fields.Boolean("active", "Active", fields.Editable(), fields.Filterable()),
    },
    Concurrency: flint.Concurrency{RevisionColumn: "revision"},
    SoftDelete:  true,
}, flint.ModelOptions[models.Product]{
    Scope: productScope, Authorize: authorizeProduct,
})
panel := flint.New(flint.Config{
    Client:    flint.Client(os.Getenv("FLINT_CLIENT")),
    BasePath:  os.Getenv("FLINT_BASE_PATH"),
    LoginURL:  "/staff/sign-in",
    Authorize: authorizeStaff,
}, flint.Dashboard(), flint.Sidebar(), flint.CRUD(products))
if err := panel.Run(bootstrap.Options()); err != nil {
    log.Fatal(err)
}
```

Open `/admin/products` to search by name, sort by price and filter by activity.
Both embedded clients provide the list, record preview and CRUD forms.

In the [working example and SQLite test](../example_model_test.go), the host
admits one Laravel account to a single catalogue. Its scope returns the query
unchanged. In a multi-tenant application, restrict the query to the caller's
tenant. Flint applies the `deleted_at` filter for the catalogue and the trash.
The product policy allows staff to list, create, edit and restore products.
Only inactive products can move to the trash.

### Extend the product catalogue

1. To select a category, add `flint.BelongsTo[models.Product]` to
   `ModelOptions.Relations`. The [product example](../examples/laravel-resource/admin/products.go)
   uses the model's native relation and excludes categories in the trash.
2. Put `name`, `price` and `active` on a Product tab and `category` on a
   Catalogue tab using [Presentation.Tabs](resource-forms.md). Both forms
   can share the layout.
3. Add an Activate [row action](datagrid-resource-map.md#validate-a-resource-and-add-a-row-action)
   to `Resource.Actions`. Authorize it for inactive products and have
   `Changes` return `map[string]any{"active": true}`. Flint checks the
   revision and both the update and action policies when the user clicks.
4. To create products from the seller editor or link existing stores, add
   a [relation manager](relation-manager.md) to the saved parent resource.
5. To group products with a custom page, use a [Go module](modules.md#extending-flint-and-laravel)
   with `Resources: []flint.Registration{products}` and the same route pattern as
   the [About module](../examples/minimal/main.go). Keep one `flint.CRUD()`
   without registrations in the panel. `StandardModules()` already includes it.

For a custom React or Vue component, see [Add an admin page](custom-pages.md).
For a read-only product preview from Go, see [Read a registered resource](../README.md#read-a-registered-resource).
