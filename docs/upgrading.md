# Upgrading a host application

These guides target the first Flint release candidate, `v1.0.0-rc.1`,
with Laravel Go v0.4.0. Record the current versions before changing your app.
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

## Update Go callers before changing versions

If your Go code supplies struct fields by position, name them before
updating Flint. Otherwise a new optional field can break the build.
Skip replacements that already use field names. Run your application's
tests on the current version before changing dependencies.

### Panel, model and mutation literals

Between `a9e49f4a` and `6faa44f4`, the panel gained `Config.Inspector`,
model registration gained `ModelOptions.Wizard` and a resource write gained
`Mutation.WizardRevision`. A positional caller built at the first revision
and failed at the second. The [keyed caller](../testdata/upgrade/caller/keyed.go)
builds at both revisions. The API check builds it against the comparison
revision and the current source.

Replace positional values in all three literals. For example, name the
first two panel values `BasePath` and `Client`, the model callbacks
`Scope` and `Authorize`, and the first mutation value `Snapshot`.
Retain any other host settings and write inputs by name.

```go
panel := flint.Config{BasePath: "/office", Client: flint.React}
options := flint.ModelOptions[Invoice]{Scope: scope, Authorize: authorize}
input := resource.Mutation{Snapshot: snapshot, Values: values}
```

Leaving the new fields at their zero values preserves ordinary forms
and keeps Inspector off. This source change requires no data migration.

### Resource lists

In the resource definition, replace the two positional values
`{key, values}` in `GridFilterLinks` with named fields.

```go
resource.GridFilterLinks{
    Key:    key,
    Values: values,
}
```

Leave `Labels` unset to reuse badge text. Set it only to
[override shortcut labels](datagrid.md#filter-a-boolean-field).

For `GridPresentation`, replace `{summary, layout, views, empty}` as
shown below. Both list changes preserve existing URLs and need no
database migration.

```go
resource.GridPresentation{
    SummaryFields: summary,
    Layout:        layout,
    Views:         views,
    EmptyState:    empty,
}
```

### Independent sign-in

For `IndependentAuthConfig`, the old values
`{security, adapter, false, "", nil}` become the following.

```go
flint.IndependentAuthConfig{
    Security: security,
    SSO:      adapter,
}
```

Keep any invitations, setup token or profile settings your app uses.
If you already store SSO links, [migrate the links before switching traffic](#verify-before-switching-traffic).

### Generators

Check the other [pre-release changes](../CHANGELOG.md#breaking-changes)
that affect your app. In particular, scripts that generate a
[page or widget](extensions.md#generate-a-page-or-dashboard-widget)
now need an explicit `--auth` policy. Choose `--auth=panel` only if every
staff member admitted to the panel should have access. Use `--auth=host`
for an application policy or `--auth=rbac` for a registered permission.

## Update the Go modules

1. Use the exact [tested Go version and installation command](installation.md#install-the-go-module).
2. Update the [separate adapters](integrations.md#install-matching-versions)
   used by your application to `v0.1.0-rc.1`. Check `go list -m all`.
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

Check [group and route permissions](routing.md#protect-writes-in-a-route-group).
Repeated `.Can()` calls now require every listed permission. If a
[standalone grid action](grids.md#offer-row-actions) needs a row revision,
pass it in the action's `Body` and check it in the handler. `RenderGrid`
now sends only declared columns from `GridRow.Values`.

## Refresh an existing custom client

Skip this step for the embedded client. For standalone Form or DataGrid
packages, follow the [component archive update](components.md#update-a-standalone-package).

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
Stage the complete `dist` directory with the matching server, then return
to the host root.

<details lang="ru">
<summary>Как обновить lock-файл при замене архива SDK</summary>

Извлеките SDK из той же версии модуля Go, что использует сервер. В каталоге клиента
сверьте версию Vite с требованиями SDK. Выполните
`npm install --package-lock-only ./flint-sdk.tgz`, затем `npm ci`,
`npm run typecheck:extensions` и `npm run build`. Сверьте контрольную сумму
архива SDK с записью в `package-lock.json`.

</details>

## Verify before switching traffic

If you use the site's login, keep its existing authentication policy.
For independent accounts with old single-provider links, follow the
[SSO migration](admin-auth.md#upgrade-existing-sso-links) even if you keep
the single `SSO` adapter. Verify local owner access, stop old writers
including workers and take a consistent backup before migrating. If you
switch to `Providers`, give the original adapter the key `default`, keep
its callback and clear `SSO`.

Apply the host's reviewed migrations. Check the writer connections
used by the deployment.

```sh
go run . migrate
go run . flint:doctor --strict --json
```

If you already use [Analytics](../integrations/analytics/README.md#change-or-remove-the-binding),
keep it enabled during migration. Run `go run . migrate --force` for an
unattended upgrade before starting the new scheduler or workers. This
adds `flint_analytics_bindings.retry_after` for shared quota pauses.

For a custom client, compare the [SDK fingerprint and capabilities](installation.md#match-a-custom-client-to-the-registered-resources)
in the doctor report with your intended build. The SDK version can stay
the same when the archive changes.

After migrating SSO links, compare each account, issuer and subject with
the backup. Sign in again through each configured provider and verify
the linked account and permissions.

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

To roll back the SSO migration, stop new writers, account for changes
since the backup and restore it with the matching application version.
The old schema cannot represent multiple identities per account.
