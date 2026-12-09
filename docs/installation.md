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

This checkout uses Go 1.27.4 and Laravel Go 0.3.0. Use the
[Laravel Go installation guide](https://laravel.com/go/docs/installation) if
you do not already have an application. While following the guide for the
current development branch, install Flint from that branch:

```sh
go get github.com/assurrussa/flint@main
```

For a deployed app, pin a reviewed revision or release and use its matching
documentation.

In your application bootstrap, register Flint alongside the packages you
already use. Keep your existing `laravel.Options` and supply a staff admission
policy from your application as `authorizeStaff` below:

```go
panel := flint.NewWithModules(
    flint.Config{AuthorizePrincipal: authorizeStaff},
    flint.Dashboard(),
)
options.Packages = append(options.Packages, panel)
```

Import `github.com/assurrussa/flint` as `flint`. The admission policy has
signature `func(context.Context, flint.Principal) error`: return `nil` only
for authorized staff, and `resource.ErrForbidden` for other signed-in users.
Do not grant access to every account merely because it can sign in.

Start the app as you normally do, then visit `/admin`. Flint uses your existing
Laravel identity and sends guests to the host's `/login` by default. Set
`Client: flint.Vue` to select the Vue bundle or `BasePath: "/panel"` to move the
panel without changing the host's routes. The dashboard itself adds no database
tables; if you enable a module that requires storage, run the normal
`go run . migrate` from your application.

To keep staff credentials separate from site accounts, follow
[Administrator authentication](admin-auth.md). To add your first screen,
continue to [Add an admin page](custom-pages.md).
