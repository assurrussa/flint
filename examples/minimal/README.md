# Minimal Flint example

Start with your Laravel application, then add Flint as a package. This example serves its own home page at `/` and mounts the embedded Flint UI at `/admin`. [main.go](main.go) is the application and the integration. [preview.go](preview.go) provides only a local preview sign-in using Laravel's memory sessions and CSRF middleware.

From the Flint repository root (Go 1.27.5 and OpenSSL):

```sh
make minimal-react
# Or stop it and try Vue on a different port:
make minimal-vue PORT=8001
```

Make prints a random local preview password unless you provide
`FLINT_MINIMAL_PASSWORD`. Without Make, the equivalent React command is:

```sh
export FLINT_MINIMAL_PASSWORD="$(openssl rand -hex 16)"
printf 'Local preview password: %s\n' "$FLINT_MINIMAL_PASSWORD"
go run ./examples/minimal
```

Open <http://127.0.0.1:8000>, choose **Open Flint**, and sign in with the generated password. No database, migrations, Node, or UI build is needed for this example. It only listens on IPv4 loopback; do not expose it through a proxy, tunnel, or a public port. The preview has no user database; sessions are lost when you restart. Do not copy the preview sign-in into a production application.

Stop the example and rerun it in the same shell to change a setting:

```sh
FLINT_MINIMAL_CLIENT=vue FLINT_MINIMAL_EXTRA=0 go run ./examples/minimal
```

`FLINT_MINIMAL_CLIENT` defaults to React. The optional Go module in `main.go` is enabled by default. Click **About** from the host homepage or from the Flint sidebar to open `/admin/about` after signing in. Use `make minimal-vue EXTRA=0` or `FLINT_MINIMAL_EXTRA=0` for the bare panel. Both links disappear and the URL returns 404 for signed-in users. Set `FLINT_MINIMAL_PORT` if 8000 is occupied and open the same loopback address at that port.

The optional module contributes one destination. `flint.Shell(aboutModule())`
provides the dashboard, sidebar, breadcrumb trail and search. The quick
link on the dashboard uses the same authorized destination as the sidebar.
The [host integration guide](../../docs/host-application.md) shows how
to add named routes, permissions and your own Laravel handlers.

For a plain-text page in the shared panel layout, call `.Renders(flint.InfoPage).Menu(id, "About").Icon("document")`
on the route and return `flint.Info(r, title, body)` from its handler. Flint
includes the return link to the nearest accessible parent. Multiple modules
can use this Inertia component in both clients. See `aboutModule` in
[main.go](main.go) for the complete registration.

For a real application, use your existing Laravel sign-in, session middleware, and a policy that admits only the intended users. Add `flint.New` to `laravel.Options.Packages`. Omit `ResolvePrincipal` to use the authenticated Laravel user's ID. Add only the modules you need. If a module registers database migrations, run the application's native Laravel `migrate` command as part of deployment. See [Flint's full starter](../starter) for a database, resources, independent admin login and Dokploy.

Set `FLINT_MINIMAL_BASE_PATH=/panel` before running `make minimal-react` or
`make minimal-vue` to try a custom mount. If set to `/`, the preview website
moves to `/site` and the separate host sign-in stays at `/login`.

For repository development, `make test-browser-minimal` checks the host
with and without the module on React and Vue. It uses the starter's
Playwright installation and four loopback ports beginning at
`FLINT_MINIMAL_PORT` (default 17841). It builds only the Go app.
