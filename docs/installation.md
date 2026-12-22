# Installation

This guide uses [Flint v1.0.0-rc.1](https://github.com/assurrussa/flint/releases/tag/v1.0.0-rc.1),
the first release candidate, with Go 1.27.5 and Laravel Go v0.4.0.
Choose one way to start.

| Goal | What you need |
| --- | --- |
| [Preview the interface](#try-flint-locally) | Git, Go and Make |
| [Mount Flint on a site](#existing-site-with-a-staff-policy) | A Laravel session, a login route and a staff policy |
| [Create a separate login](#new-project-without-a-site-login) | The Laravel Go template and a database for administrator accounts |

React is the default. Both embedded clients ship with the Go module. You
can switch to Vue without installing npm packages.

For a complete first project, [build a posts panel](posts-tutorial.md).
You will publish your first draft through a Go action.

## Try Flint locally

If you want to see the panel before installing it into your app, clone the
repository and start the minimal example.

```sh
git clone --branch v1.0.0-rc.1 https://github.com/assurrussa/flint.git
cd flint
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
```

#### Install the Go module

To install Flint in a new Laravel Go application with Go modules, run
these commands in the directory containing `go.mod`. The second command
shows the versions Go selected for Flint and the framework.

```sh
go get github.com/assurrussa/flint@v1.0.0-rc.1
go list -m github.com/assurrussa/flint go.laravel.com
```

In the fresh application, expect `github.com/assurrussa/flint v1.0.0-rc.1`
and `go.laravel.com v0.4.0`. Keep the resulting `go.mod` and `go.sum`.
The template starts with `go 1.27` and Flint raises it to `go 1.27.5`.

The [posts tutorial](posts-tutorial.md) uses the same core tag.
Install [optional adapters](integrations.md#install-matching-versions)
separately at `v0.1.0-rc.1` if your application needs them.

If your application already has a sign-in form, continue with
[the staff policy](#existing-site-with-a-staff-policy).

<details lang="ru">
<summary>Как подключить Flint к Laravel Go</summary>

В каталоге приложения с `go.mod` установите Flint командой
`go get github.com/assurrussa/flint@v1.0.0-rc.1`. Проверьте версии через
`go list -m` из примера выше и сохраните `go.mod` и `go.sum`.
Для встроенных клиентов React и Vue отдельная сборка не нужна.

</details>

#### Register independent authentication

Replace `main.go` in this fresh project with the [complete entry point](../testdata/first-login/main.go).

<!-- source: testdata/first-login/main.go | package main -->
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
    }, flint.IndependentAuth(), flint.Dashboard())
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

From your application's Go module, install [the same Flint version](#install-the-go-module).
Keep the site's Laravel session guard, migrations and sign-in form. Leave
`IndependentAuth` out. Import `github.com/assurrussa/flint`, `log` and `os`.
Use the following registration in the [entry point](../testdata/first-login/host/main.go)
with a real staff check for your directory. Pass your existing bootstrap
options to `panel.Run` in place of `laravel.Run`.

```go
panel := flint.New(flint.Config{
    Client:    flint.Client(os.Getenv("FLINT_CLIENT")),
    BasePath:  os.Getenv("FLINT_BASE_PATH"),
    LoginURL:  "/staff/sign-in",
    Authorize: authorizeStaff,
}, flint.Shell()...)
if err := panel.Run(bootstrap.Options()); err != nil {
    log.Fatal(err)
}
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

Run `go mod tidy` and start the host. Visit `/admin` as a guest, as a
signed-in customer and as an approved employee. Expect a redirect to your
login, a 403 response and a dashboard, respectively. Confirm that the
site's own routes still work. With a working session, [add your first
section](host-application.md#declare-a-section-once) or [enable role
management](access.md#move-an-existing-site-to-access).

### Troubleshoot the first request

| Symptom | Likely cause | Fix and verify |
| --- | --- | --- |
| The browser opens a missing `/login` | The default login URL is still active. | Set `LoginURL` to the site's sign-in route. Open the panel in a private window and check the redirect. |
| A signed-in employee sees 403 | The staff policy rejected the principal or the resource requires another grant. | Check `Namespace`, `Subject` and the staff directory. Compare the dashboard and the direct resource URL for an editor and a reader. |
| `flint:admin:create is unavailable` | The site owns login. | Sign in as site staff. For separate accounts, enable `flint.IndependentAuth()` (`FLINT_INDEPENDENT_AUTH=true` in Starter), migrate and run the command again. |
| `flint:admin:create` is missing from `go run . list` | The entry point did not register the panel. | Register the panel in your Laravel options. Check `go run . flint:admin:create --help` in either login mode. |
| `flint.Shell` is undefined | Go resolved a different version. | Check `go list -m github.com/assurrussa/flint`, the active workspace and replacements. Install the documented version and rebuild. |
| The dashboard loads but the welcome page fails | The site has no Vite assets. | Run `npm ci && npm run build` in the site and reload `/`. |
| The custom client fails at startup | A registered page or editor is missing from its manifest. | [Rebuild the matching SDK](#match-a-custom-client-to-the-registered-resources), restart and check `go run . flint:doctor --json`. |

### Reproduce the first login

From a Flint checkout, install the [Starter's browser tools](../CONTRIBUTING.md#build-and-check-flint)
and pull `postgres:17-alpine` with Docker. Run `make docs-test-install` to
execute this guide's `go get` in the official template with an empty Go
module cache. It uses the public Go proxy, verifies the module checksums
and builds the entry point printed above.

To test a change before publication, `make test-first-login` uses a local
file proxy pinned to your current commit. Neither path uses `replace`. Set `FLINT_FIRST_LOGIN_TEMPLATE` to an existing local clone of
`laravel/go` containing the tag to avoid another clone. Set `FLINT_REPORT_DIR`
to a directory to retain the resulting `go.mod` and `go.sum`.

The test uses disposable PostgreSQL databases and Chromium to verify both
embedded clients, the owner CLI, host admission, the welcome page, the
version API and the first Access grant. It runs the generated access test,
publishes a draft from the row menu and tries a **Publish** button on the
host site. It removes the host resource without deleting data, then
builds the [Analytics page](custom-pages.md#start-with-one-page) for both SDKs.

## Choose how to extend the panel

[Build your first page](first-panel.md) with a Laravel handler and the
embedded client. Then choose what to add.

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
SDK. For an existing project, [match the Vite peer and refresh the lockfile](upgrading.md#refresh-an-existing-custom-client)
before `npm ci`. Keep your Vite configuration.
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
npm pkg set devDependencies.vite=8.3.8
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

## Check deployment readiness

Apply the migrations and run `go run . flint:doctor --strict --json`.
[Diagnose a failed check](configuration.md#check-the-deployed-application)
before sending traffic to the new version.

### Running HTTP services

`panel.Run(options)` manages the HTTP services for enabled modules.
If you serve the application yourself, follow the
[host lifecycle](host-application.md#running-http-services).

### Keep list policies efficient

Share directory reads [within one request](access.md#measure-list-policies).
Keep each row's access decision separate. When deep pages are slow,
[compare pagination strategies and query plans](../maintainers/client-profile.md#profile-an-order-list)
before adding an index.

## Add products to the same panel

Follow the [tested product resource](resources.md) to add search, filters,
revision checks, trash and restore to your existing modules.
For a first project with working forms and a publish command, see
[the posts tutorial](posts-tutorial.md).

### Extend the product catalogue

[Add a category, action or related records](resources.md#extend-the-product-catalogue).
