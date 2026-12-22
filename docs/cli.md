# Console commands

Run commands through the host entry point that registers Flint with
Laravel Go. From the directory containing the application's `go.mod`,
inspect the installed commands and help before changing anything.

```sh
go run . list
go run . flint:doctor --help
go run . flint:doctor --json
```

Which commands can run depends on the installed modules. The starter
supports [command discovery](../examples/starter/README.md#flint-console-commands)
even for disabled operations. Being listed does not grant access.

## Inspect a deployment

| Command | Use it to |
| --- | --- |
| `flint:install` | Scaffold `internal/panel/panel.go` with `flint-assets` or `--ui` custom Vite HMR workspace. |
| `flint:upgrade` | Inspect contract alignment, legacy tarball migration, and apply safe scaffold updates (`--apply`). |
| `flint:doctor --json` | Inspect the selected client, version information, migration warnings and module inventory. |
| `flint:doctor --strict --json` | Check required database schemas after migration. Exit code 1 indicates a failed check. |
| `flint:doctor --fields=invoices --strict --json` | [Check the registered bindings](resource-modules.md#inspect-registered-fields) on the resource writer. Omit `--strict` for the declaration alone. |
| `flint:prepare-ui` | Materialize a Vite + npm SDK workspace under `flint-ui/<client>`. |

An incompatible client can prevent startup. In that case run the
[standalone preparation tool](installation.md#match-a-custom-client-to-the-registered-resources)
before trying the host command again. Doctor never runs migrations.

<details lang="ru">
<summary>Как проверить панель и манифест клиента перед развёртыванием</summary>

Запустите команду Artisan `go run . flint:doctor --strict --json` в той же конфигурации,
что и веб-процесс. Проверьте код завершения и причину каждого отказа. Диагностика не
применяет миграции.

</details>

## Check the leading columns of an index

If an order list stays slow, check the composite index used to filter
and sort it. For example, a query filters by organization and status,
then sorts by time and ID. Take the table and column names from that SQL
and inspect the **default Laravel writer** from the host directory.

```sh
go run . flint:doctor --index-prefix=orders:organization_id,status,placed,id --json
```

The argument uses one physical table and unqualified column names in order.
Use the actual table name, including any application prefix. Flint does not
invoke a resource scope or switch to a resource's separate database. If the
query uses another connection, inspect its plan on that connection.

The `database.index-prefix` check compares leading column names reported
by Laravel. A longer index can match. Separate indexes on individual
columns cannot. A missing prefix or unavailable metadata produces a warning
and leaves the exit status unchanged, including with `--strict`.

A match says nothing about sort directions, included columns, partial indexes
or the planner's choice. [Compare the query plans](../maintainers/client-profile.md#profile-an-order-list)
with real filter values before changing a migration. The command only reads
schema metadata for this check.

<details lang="ru">
<summary>Как проверить составной индекс для медленного списка заказов</summary>

Выполните `go run . flint:doctor --index-prefix=orders:organization_id,status,placed,id`
с именами таблицы и столбцов из запроса. Команда читает схему основного
подключения. Совпадение первых столбцов индекса ещё не гарантирует, что
планировщик выберет его для сортировки. Сравните планы через `EXPLAIN`.

</details>

## Generate application code

Use the generators as starting points. Review the files and register
them in your app. Keep the model, migrations and business policy with
the host. Choose the commands that apply to your project.

```sh
go run . flint:make:module --auth=host Catalog
go run . flint:make:page Insights --auth=host --client both
go run . flint:make:widget Stats --auth=host --client both
go run . flint:make:field StockCode --client vue
```

| Command | What you supply |
| --- | --- |
| `flint:make:module NAME` | A module ID and policy mode when needed. Use `--kind=resources` for a group of existing registrations. |
| `flint:make:page NAME` | Page name, required authorization mode and optionally the client. |
| `flint:make:widget NAME` | Widget name, required authorization mode and optionally the client. |
| `flint:make:field NAME` | Field name and optional key, component and output directories. |
| `flint:make:grid NAME` | Standalone DataGrid screen without CRUD registration (`flint.GetGrid` / `flint.RenderGrid`). |
| `flint:make:form NAME` | Standalone Form screen and JSON submit handler (`flint.GetForm` / `flint.RenderForm`). |
| `flint:make:action NAME` | Typed `flint.Action` or `--form` `flint.FormAction` for `ModelOptions.Actions`. |
| `flint:make:relation-manager NAME` | `flint.Related` relation manager binding a parent relation to a child resource. |
| `flint:make:resource NAME` | Supply `--model` for an existing model. Preview with `--suggest`, then pick columns using `--fields`. Optionally [generate and check names for the editor](resource-modules.md#generate-names-for-the-editor). |

For example, create a resource for an existing Product. Substitute the
actual import path and physical column name.

```sh
go run . flint:make:resource Product --model example.com/shop/models.Product --revision-column revision --suggest
go run . flint:make:resource Product --model example.com/shop/models.Product --revision-column revision --fields=name,price,active
```

The preview writes no files. The second command creates a
[resource with read-only fields](resource-modules.md#choose-fields-from-a-model).
If the resource takes no arguments, the command also writes a test.
Run `go test ./internal/panel/resources` to verify its
default denial. Review its scope and policy before enabling access.
Omit both flags to
keep supplying fields and options at registration time.

Use [host, RBAC or panel authorization](extensions.md#generate-a-page-or-dashboard-widget)
deliberately. `--auth=panel` exposes the page to every admitted user.
Check the output directory before using `--force`, which may overwrite files.
See [resource modules](resource-modules.md) for registration.

## Manage administrators

| Command | Scope |
| --- | --- |
| `flint:admin:create EMAIL` | Creates an independent administrator. Enter the password at both prompts. Only the first account automatically becomes an owner. |
| `flint:admin:list` | Lists independent administrators and their MFA status (`--trashed`, `--json`). Never prints credentials or secrets. |
| `flint:admin:password EMAIL` | Resets an independent password and revokes existing sessions. |
| `flint:admin:mfa:reset EMAIL` | Emergency recovery: clears MFA factors and recovery codes and revokes active sessions (`--force`). |
| `flint:admin:owner EMAIL` | Grants ownership to an existing independent administrator. |
| `flint:admin:access:bootstrap NAMESPACE SUBJECT` | Grants the first Access manager permission after verification by the host. |
| `flint:invitations:recover` | Reconciles enabled administrator invitations. Use `--isolated` with shared locks where appropriate. |

See [independent login](admin-auth.md), [host bootstrap](access.md#move-an-existing-site-to-access)
and [invitation recovery](admin-invitations.md) before changing permissions.

## Optional adapters

| Command | When to run it |
| --- | --- |
| `flint:mcp-dev` | A local IDE needs [application metadata](developer-mcp.md). |
| `flint:mcp` | A local client uses [authorized record tools](mcp.md). |
| `flint:uploads:work` | [GoUploads](../integrations/gouploads/README.md) is explicitly configured for an external worker. |

Keep authentication material out of commands, screenshots and logs.
Laravel commands such as `migrate`, `serve` and `queue:work` retain their
normal application-specific configuration.
