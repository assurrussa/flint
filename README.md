# Flint

Flint adds a model-backed admin panel to a Laravel Go application. Define a resource and its permitted fields in Go. Flint supplies the list, filter and forms through the embedded React client or the embedded Vue client.

## Add Flint to a Laravel application

Use Go 1.27.4 and Laravel Go v0.1.0. Add the Flint package to `laravel.Options.Packages` in your application's bootstrap. The host supplies the database driver, session, login route and a panel-level authorization function.

```go
flint.New(flint.Config{
    Authorize: policies.Panel,
    Resources: []flint.Registration{
        flint.Model(flint.Resource[models.Category]{
            Key: "categories",
            Title: "Categories",
            Fields: []flint.Field{{
                Key: "name", Column: "display_name", Label: "Name", Kind: "text",
                Read: true, Create: true, Update: true, Filter: true, Required: true,
            }},
            Concurrency: flint.Concurrency{RevisionColumn: "revision"},
        }, flint.ModelOptions[models.Category]{
            Scope: policies.CategoryScope,
            Authorize: policies.Category,
        }),
    },
})
```

Open `/admin/categories`. Set `Client: flint.Vue` for the Vue panel. Use a plain HTML link from the host application to `/admin` so the browser loads the panel document. The default login destination is `/login`. You can set `LoginURL` and `HomeURL` for another local path.

`Scope` restricts which records a user may see. `Authorize` checks operations and receives the selected model for updates and deletes. Return `resource.ErrForbidden` for a denial. Declare only data the panel is allowed to expose. `Column` defaults to `Key`. URLs, filters, forms and errors use the public key. Flint validates the binding during application startup.

Use an `int64` revision column to prevent overwriting concurrent changes. Every writer of the model must advance it. For legacy rows, use a nonnegative starting revision. A resource can explicitly permit last-write-wins or supply its own typed write callbacks. `AfterWrite` receives the transaction context. Use that context with the same database for any record that must commit or roll back alongside the change.

The runnable consumer in [examples/starter](examples/starter) includes policies, migrations, local login, a host React page and one resource shared by both Flint clients.

## Build a panel with a custom field

1. Select the client in your application configuration and run the package command `go run . flint:prepare-ui` from the application root. It creates `flint-ui/react` or `flint-ui/vue` with a Vite project and a local `flint-sdk.tgz`.
2. Place the component in that directory. In `vite.config.ts`, pass a key and component path in the `fields` option of `flintBuild`. Reference the same key in `flint.Field.Component`.
3. Run `npm ci` and `npm run build` in the generated directory. Embed the resulting `dist` in the application's Go binary, select it as an `fs.FS` rooted at `dist`, and set `flint.Config.ClientFS` to that filesystem.
4. Restart the application. Flint validates the client, contract and component registry at startup. The browser loads that bundle under `/admin`.

If an existing custom bundle is unavailable, prepare the SDK before booting the host with `go run github.com/assurrussa/flint/cmd/flint-ui -client vue`. Use `-client react` for React.

The generated SDK depends on the installed Go module version. Rerun the command after upgrading Flint. It replaces the SDK archive and preserves existing source, Vite configuration and lockfile. Refresh the lockfile with `npm install ./flint-sdk.tgz` in the separate build directory when the SDK archive changes. A component can support one client. A resource that requires it can start only with a bundle that includes it.

## Build and check Flint

```sh
cd ui
npm ci
npm run check
npm run build
npm run pack-sdk
cd ..
golangci-lint fmt --diff
golangci-lint run ./...
go test ./...
```

Rebuild the embedded client assets and SDK archives after changing the client code. See the example for database and browser test settings.
