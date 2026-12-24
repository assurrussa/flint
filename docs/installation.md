# Installation

This guide targets Flint `v1.0.0-rc.3` (pre-release candidate on Go 1.27.5
and Laravel Go `v0.5.0`; the earlier published release tag is
[`v1.0.0-rc.1`](https://github.com/assurrussa/flint/releases/tag/v1.0.0-rc.1)
for Laravel Go `v0.4.0`). Choose the track that matches your project.

| Component | Tested version |
| --- | --- |
| Go | `1.27.5` |
| Laravel Go (`go.laravel.com`) | `v0.5.0` |
| Node.js (for custom clients) | `24` |
| Vite (for custom clients) | `8` (`^8.0.0`) |

| Goal | What you need |
| --- | --- |
| [5-minute Quickstart (new app, SQLite)](#new-project-without-a-site-login) | Git and Go (no Node.js or external database required) |
| [Mount Flint on an existing site](#existing-site-with-a-staff-policy) | Your Laravel session, login route and staff policy |
| [Preview the interface locally](#try-flint-locally) | Git, Go, Node.js 24 and Make |

React is the default client. Prebuilt React and Vue clients are distributed in
the zero-dependency `github.com/assurrussa/flint-assets` module so Go-only
projects need no Node.js toolchain. When you add custom React or Vue screens,
install `@assurrussa/flint-react` or `@assurrussa/flint-vue` from npm and run
Vite HMR in development.

For a complete first project, [build a posts panel](posts-tutorial.md) with
drafts, trash, restore and a server-authorized publish action.

## Try Flint locally

To preview the panel before adding it to your own application, clone the
repository and start the minimal example:

```sh
git clone https://github.com/assurrussa/flint.git
cd flint
make deps ui-build
make minimal-vue
```

Once `v1.0.0-rc.3` is tagged, you can pass `--branch v1.0.0-rc.3` to `git clone`.
Use `make minimal-react` for React. The command prints a local address and
temporary password. Open the URL, choose **Open Flint** and sign in.

For a full application with independent accounts, roles, sample resources,
queues and uploads, follow [Run the starter](../examples/starter/README.md#run-the-example).

### Check a source change

From the Flint checkout, use `make check-fast` during development and
`make check` before submitting changes. The latter exercises SQLite and
both clients, React and Vue, in Chromium. CI runs the fast
suite for code and adds build and tooling checks by changed path.
Maintainers run `make verify-release` locally for the complete database,
browser and installation matrix. See [Starter checks](../examples/starter/README.md#check-a-starter-change)
and [CI checks](../CONTRIBUTING.md#what-ci-checks).

## Add Flint to your Laravel Go app

Choose how to integrate Flint into your Laravel Go application: start with a
[new project on SQLite](#new-project-without-a-site-login) if you do not have a
login flow yet, or [mount Flint on your existing site](#existing-site-with-a-staff-policy)
to keep your current authentication and sessions.

### New project without a site login

This 5-minute walkthrough uses Go 1.27.5, the
[Laravel Go v0.5.0 template](https://github.com/laravel/go/tree/v0.5.0) and
local SQLite.

```sh
git clone --branch v0.5.0 --depth 1 https://github.com/laravel/go.git shop
cd shop
cp .env.example .env
```

In `.env`, configure a local SQLite database and session driver (no external
database server required):

```dotenv
APP_URL=http://127.0.0.1:8000
DATABASE_URL=sqlite:./database/shop.sqlite
SESSION_DRIVER=database
```

Register `sqlite.Driver` in `bootstrap/app.go` (the `laravel/go` template enables
PostgreSQL by default):

```go
package bootstrap

import (
    "go.laravel.com/db"
    "go.laravel.com/db/postgres"
    "go.laravel.com/db/sqlite"
)
// In Options(): Drivers: []db.Driver{sqlite.Driver, postgres.Driver},
```

Run `go mod tidy` after adding the SQLite driver so the fresh application
can load its dependencies. Then generate the application key once.

```sh
go mod tidy
go run . key:generate
```

#### Install the Go module

Install Flint and the prebuilt React (or Vue) asset module in your project
directory:

```sh
go get github.com/assurrussa/flint@v1.0.0-rc.3
go get github.com/assurrussa/flint-assets@v1.0.0-rc.3
go list -m github.com/assurrussa/flint go.laravel.com
```

Expect `github.com/assurrussa/flint v1.0.0-rc.3` and `go.laravel.com v0.5.0`.
`v1.0.0-rc.3` is the target pre-release candidate (distinct from the earlier
published `v1.0.0-rc.1` tag on Laravel Go `v0.4.0`, which predated
`flint-assets`; until `v1.0.0-rc.3` is published, resolve it from a local
checkout or staged module proxy). Install
[optional adapters](integrations.md#install-matching-versions) separately at
`v0.1.0-rc.3` only when your application needs them.

If your site already has its own sign-in page, continue with
[Existing site with a staff policy](#existing-site-with-a-staff-policy).

#### Register independent authentication

Before wiring Flint into `main.go`, you can scaffold `internal/panel/panel.go`
directly with the standalone CLI:

```sh
go run github.com/assurrussa/flint/cmd/flint install --client=react --auth=independent
```

Or replace `main.go` with the [complete entry point](../testdata/first-login/main.go)
using prebuilt `github.com/assurrussa/flint-assets/{react,vue}`:

<!-- source: testdata/first-login/main.go | package main -->
```go
package main

import (
    "log"
    "os"

    "app/bootstrap"

    "github.com/assurrussa/flint"
    "github.com/assurrussa/flint/adminauth"
    flintreact "github.com/assurrussa/flint-assets/react"
    flintvue "github.com/assurrussa/flint-assets/vue"
)

func main() {
    client := flint.Client(os.Getenv("FLINT_CLIENT"))
    assets := flintreact.FS()
    if client == flint.Vue {
        assets = flintvue.FS()
    }
    panel := flint.New(flint.Config{
        Client:   client,
        ClientFS: assets,
        BasePath: os.Getenv("FLINT_BASE_PATH"),
    }, adminauth.Module(), flint.Dashboard())
    if err := panel.Run(bootstrap.Options()); err != nil {
        log.Fatal(err)
    }
}
```

Migrate, create the first panel owner and start the server:

```sh
mkdir -p database
go mod tidy
go run . migrate
go run . flint:admin:create owner@example.test
SERVER_HOST=127.0.0.1 go run . serve
```

Open `http://127.0.0.1:8000/admin` and sign in at `/admin/login`. The first
account becomes the [independent owner](admin-auth.md#set-up-the-first-administrator).
The entry point above supports both clients. To switch to Vue and a custom
prefix, stop the server and restart it with these settings.

```sh
FLINT_CLIENT=vue FLINT_BASE_PATH=/office SERVER_HOST=127.0.0.1 go run . serve
```

The login URL moves to `/office/login` automatically.

The host application's own Inertia welcome page at `/` still uses its own Vite
build (`npm ci && npm run build`). Flint's prebuilt panel works immediately
without building Node assets.

### Existing site with a staff policy

Install [Flint and `flint-assets`](#install-the-go-module) in your existing
Laravel Go module. Keep your site's login form, session guard and routes. Omit
`adminauth.Module()`, pass your login route and staff admission policy to
`flint.Config`, and call `panel.Run(bootstrap.Options())`:

```go
panel := flint.New(flint.Config{
    Client:    flint.React,
    ClientFS:  flintreact.FS(),
    BasePath:  os.Getenv("FLINT_BASE_PATH"),
    LoginURL:  "/staff/sign-in",
    Authorize: authorizeStaff,
}, flint.Shell()...)
if err := panel.Run(bootstrap.Options()); err != nil {
    log.Fatal(err)
}
```

The [complete host example](../testdata/first-login/host/main.go) checks a
host-owned `users.is_staff` flag via `authorizeStaff(context.Context, flint.Principal)`.
Return `resource.ErrForbidden` for non-staff visitors (HTTP 403). Guests redirect
to `LoginURL` (default `/login`). Use `panel.URL("/")` after site login to land
on the configured panel prefix. `flint.Shell()` adds no database tables.

Run `go mod tidy` and start your server. Verify three visits to `/admin`:

1. Guest → redirects to your site login.
2. Signed-in customer → HTTP 403.
3. Approved staff member → renders the dashboard while existing site routes stay intact.

Next, [add your first section](host-application.md#declare-a-section-once) or
[enable roles and permissions](access.md#move-an-existing-site-to-access).

### Troubleshoot the first request

| Symptom | Likely cause | Fix and verify |
| --- | --- | --- |
| The browser opens a missing `/login` | Default `LoginURL` is still active. | Set `LoginURL` to your site's login route and retry in a private window. |
| No client assets configured at startup | `Config.ClientFS` is nil outside a Flint checkout. | Set `ClientFS: flintreact.FS()` (or `flintvue.FS()`) from `github.com/assurrussa/flint-assets`. |
| Signed-in employee sees 403 | Staff policy rejected the principal or a resource permission is missing. | Inspect `Namespace`, `Subject` and your staff policy or role grants. |
| `flint:admin:create is unavailable` | The host owns login (`IndependentAuth` is off). | Sign in through your site login, or enable `adminauth.Module()` and migrate. |
| `flint:admin:create` missing from `go run . list` | Panel package is not registered in `laravel.Options`. | Register `panel` via `panel.Run(...)` or `options.Packages`. |
| Custom client fails at startup | Missing page or editor capability in `flint-manifest.json`. | [Update the npm SDK and rebuild](#match-a-custom-client-to-the-registered-resources), then run `go run . flint:doctor --json`. |

### Reproduce the first login

From a Flint checkout with Docker and Playwright installed, run
`make docs-test-install` to execute this guide's installation in a fresh Laravel
Go template with an empty module cache, or `make test-first-login` to test the
current local commit against a local file proxy without `replace`.

## Choose how to extend the panel

[Build your first page](first-panel.md) with pure Go, then grow only where needed:

1. **Built-in UI (Go-only).** Declare standalone grids, forms or [model resources](#add-products-to-the-same-panel) using `flint-assets` with zero frontend build.
2. **Go modules & generators.** Scaffold resources, grids, forms, actions, cells or modules with Artisan:
   - `go run . flint:make:module --auth=host Catalog`
   - `go run . flint:make:resource Product`
   - `go run . flint:make:grid SalesReport --auth=host`
   - `go run . flint:make:form InvitePartner --auth=host`
   - `go run . flint:make:action ApproveOrder --form`
   - `go run . flint:make:relation-manager OrderItems`
   - `go run . flint:make:cell StatusBadge --client=react`
3. **Custom React or Vue UI with Vite HMR.** Scaffold a client workspace and develop locally with hot module reload:

```sh
go run github.com/assurrussa/flint/cmd/flint install --client=react --ui
cd flint-ui/react
npm install
npm run dev
```

Pass `--client=vue` for Vue (or run `go run . flint:install --client=vue --ui`
once Flint is registered). In `APP_ENV=local`, set `Config.Vite = vite.New("flint-ui/react")`
so Vite serves live HMR updates without building `dist/`. Before deploying to
production, typecheck and build:

```sh
npm run typecheck:extensions
npm run build
```

Point `Config.ClientFS` at the **contents** of `dist` (for example via
`os.DirFS("flint-ui/react/dist")` or `embed.FS`) and verify with
`go run . flint:doctor --json`.

### Match a custom client to the registered resources

At startup, Flint checks `flint-manifest.json` against the pages and editors
required by your registered modules and resources (for example `slugEditor: true`
when a resource uses the editable Slug control). If startup reports a missing
page or capability, update your npm SDK package and rebuild:

```sh
go run . flint:upgrade --apply
cd flint-ui/react
npm install @assurrussa/flint-react@1.0.0-rc.3
npm run typecheck:extensions
npm run build
```

For Vue, use `flint-ui/vue` and `@assurrussa/flint-vue@1.0.0-rc.3` (pre-release
SDK packages are published on the `next` dist-tag; stable releases use `@latest`).
Deploy the complete `dist` directory alongside the matching Go binary. Inspect
`info` in
`go run . flint:doctor --json` (`goModuleVersion`, `sdkVersion`,
`sdkFingerprint`, `contract`, `capabilities`, `bundleVersion`) to verify the
deployed bundle.

## Check deployment readiness

Apply migrations and verify every module, writer and manifest before opening
production traffic:

```sh
go run . migrate
go run . flint:doctor --strict --json
```

See [Configuration](configuration.md#check-the-deployed-application) to
diagnose individual checks.

### Running HTTP services

`panel.Run(options)` starts and stops panel HTTP services automatically. If
your application calls `app.Serve` directly, see
[Running HTTP services](host-application.md#running-http-services).

### Keep list policies efficient

Share directory lookups [within one request](access.md#measure-list-policies)
while checking each record's access independently. For large tables, check your
composite index prefixes with `go run . flint:doctor --index-prefix=...` and
choose [cursor pagination](datagrid-advanced.md#pagination) when deep offset scans grow slow.

## Add products to the same panel

Follow [Your first resource](resources.md) to add search, filters, revision
checks, trash and restore on a typed Laravel Go model, or complete the
[posts tutorial](posts-tutorial.md).

### Extend the product catalogue

See [Extend the product catalogue](resources.md#extend-the-product-catalogue) to
add categories, custom actions and relation managers.
