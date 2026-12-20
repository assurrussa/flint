# Upgrading a host application

These guides target a tested **pre-release** revision of Flint with
Laravel Go v0.4.0. Record the current versions before changing your app.
For the earlier Laravel Go 0.3 integration, follow the
[older host migration](upgrade-from-177.md) first.

## Record the running version

Run these commands in the application module. Save the dependency files
and the previous client build with the deployment record.

```sh
go list -m github.com/assurrussa/flint go.laravel.com
go run . flint:doctor --json
```

Note the panel path, login mode, table prefix, optional adapters, database
connections and enabled modules. Back up application data according to
the host's recovery policy before applying migrations.

## Update the Go modules

1. Use the exact [tested Go version and installation command](installation.md#install-the-go-module).
2. Update the [separate adapters](integrations.md#install-matching-versions)
   used by your application at the same revision. Check `go list -m all`.
3. Run `go mod tidy` and `go mod verify`. Check that no development
   replacement or workspace overrides the intended module.
4. Compile the host and run its tests. For a stock embedded client,
   the updated assets already ship with the dependency.

## Keep existing handlers

The shorter [route helpers](routing.md) accept the same Laravel handlers.
You can use them alongside existing `flint.Route` declarations. Keep
custom middleware, record authorization and request types. Register
`flint.Shell` once if it covers the same dashboard, sidebar, breadcrumbs
and navigation search you currently compose by hand.

If the panel already includes CRUD, retain it. `flint.StandardModules()`
includes CRUD, while `flint.Shell()` supplies the common UI only.
[Standalone grids](grids.md) and [forms](forms.md) can coexist with resource
screens. Verify route names, active sidebar states, direct denials and
return links when switching an existing section.

## Refresh an existing custom client

Run the standalone tool before booting a host whose current client is
incompatible. Preserve your local Vite configuration and custom pages.
The SDK declares an exact Vite peer. The current scaffold uses Vite
`8.3.8` for both clients. When upgrading a client generated with `8.3.3`,
update the development dependency before refreshing the lockfile or
npm will report `ERESOLVE`. Check the version in the selected SDK if
your application uses another revision.

For a React project, run the following from the host module.

```sh
go run github.com/assurrussa/flint/cmd/flint-ui -client react
cd flint-ui/react
npm pkg set devDependencies.vite=8.3.8
npm install --package-lock-only ./flint-sdk.tgz
npm ci
npm run typecheck:extensions
npm run build
```

For Vue use `-client vue` and `flint-ui/vue`. If an older app does not yet
have the extension check, see [the migration steps](extensions.md#upgrade-an-existing-client).
Deploy all of `dist` with the matching server, then return to the host root.

<details lang="ru">
<summary>Как обновить lock-файл при замене архива SDK</summary>

Извлеките SDK из той же версии модуля Go, что использует сервер. В каталоге клиента
выполните `npm install --package-lock-only ./flint-sdk.tgz`, затем `npm ci` и
`npm run build`. Проверьте совместимость версий Vite и зафиксируйте обновлённый
`package-lock.json`.

</details>

## Verify before switching traffic

Apply the host's reviewed migrations. Check the writer connections
used by the deployment.

```sh
go run . migrate
go run . flint:doctor --strict --json
```

For [administrator mail](admin-auth.md#configure-mail-and-server-services) or
[host OTP](otp.md#choose-a-sender) with a built-in Laravel transport,
verify `MAIL_FROM_ADDRESS` and the provider settings in the worker's
environment. A missing Resend key or invalid address stops the worker
before it claims mail. Restart with fresh configuration after a change.
Check one code through each enabled login or confirmation flow.

Exercise sign-in as a guest, an employee and an unauthorized account.
Test one list, a record, a rejected edit, an allowed edit and a stale
revision. Check the original site, links under the configured prefix,
worker startup and file access for any enabled adapters. Repeat for each
client you ship.

## Recover from a failed upgrade

Stop new writes if the schema or worker contracts are in doubt. Restore
the previous server, matching complete assets and worker version together.
Check migration compatibility before restarting. A binary rollback cannot
undo a database migration or an external effect. Use the application's
tested recovery procedure for persisted changes, then repeat the strict
check and admission tests.
