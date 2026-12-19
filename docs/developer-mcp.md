# Developer MCP for Flint

Ask an IDE assistant where the product editor puts the price, which controls
depend on a draft, or which components the current Vue bundle declares.
`flint:mcp-dev` serves this information from the panel registered by the
local application. Rebuild and restart the command after changing Go
declarations or embedded assets.

The command runs over stdio. It exposes no record reads, proposals, HTTP
endpoint, SQL, shell, source browsing or file editing. The IDE uses its own
workspace access to inspect code and propose edits. For employee access to
records, see [personal keys](mcp.md) or [Remote MCP](remote-mcp.md).

To ask about Flint's public Go and SDK APIs without connecting to a host,
use [Context7](context7.md).

## Connect an IDE to the starter

Use a trusted local checkout. The IDE launches the application itself and
can receive project metadata. Review which services the IDE can forward
that information to.

1. Use the [starter's local configuration](../examples/starter/README.md#run-the-example)
   with an application key and built web assets. Developer MCP works on an
   empty SQLite database without migrations, seeding, sign-in or a running web
   server. Either login mode works with `FLINT_MCP=false` and `FLINT_MCP_REMOTE=false`.
2. Generate a dedicated key and calculate its fingerprint in a private shell.
   The key consists of 64 hexadecimal characters. Hash those exact characters
   without a trailing newline.

   ```sh
   FLINT_MCP_DEV_TOKEN="$(openssl rand -hex 32)"
   printf '%s' "$FLINT_MCP_DEV_TOKEN" | openssl dgst -sha256 -r | cut -d ' ' -f 1
   ```

3. Set these entries in `examples/starter/.env`, replacing the placeholder
   with the printed fingerprint. The starter requires an explicit local
   environment before it applies example defaults.

   ```dotenv
   APP_ENV=local
   FLINT_MCP_DEV=true
   FLINT_MCP_DEV_TOKEN_SHA256=<fingerprint>
   ```

4. Store the original key in the IDE's secret store. Supply it to the child
   process as `FLINT_MCP_DEV_TOKEN`. Keep the key out of project files, command
   arguments, shared environment settings and Dokploy. A key supplied only
   by the application's `.env` is rejected.
5. From `examples/starter`, build the binary and check command discovery.

   ```sh
   go build -o ./tmp/flint-starter .
   ./tmp/flint-starter list
   ```

   The list should include `flint:mcp-dev`. Set the IDE's working directory
   to `examples/starter`. For clients using an `mcpServers` map, configure
   the launcher as follows and inject the secret separately.

   ```json
   {
     "mcpServers": {
       "flint-developer": {
         "command": "./tmp/flint-starter",
         "args": ["flint:mcp-dev"]
       }
     }
   }
   ```

   For development with automatic recompilation, use `go` with arguments
   `["run", ".", "flint:mcp-dev"]`. The process waits for MCP messages on
   stdin. Only protocol messages go to stdout. Diagnostics go to stderr.

The example trusts one fingerprint at startup. To revoke the key, stop all
running developer commands, replace the fingerprint and update the IDE secret
before restarting. To disable the command, set `FLINT_MCP_DEV=false` and
restart. Remove the original key from the shell with `unset FLINT_MCP_DEV_TOKEN`.

<details lang="ru">
<summary>Как посмотреть доступные инструменты разработки</summary>

В каталоге приложения выполните `go run . list` и проверьте наличие `flint:mcp-dev`.
Подключите локальный процесс к редактору. Для поиска по публичному руководству Flint
достаточно Context7.

</details>

## Inspect a panel

| Tool | Example input | Result |
| --- | --- | --- |
| `flint_dev_catalog` | `{}` | Permitted resources in key order with title, versioning and soft deletion |
| `flint_dev_describe_resource` | `{"resource":"demo-products"}` | Declared fields, filters, layouts, relationships, repeaters and upload hints |
| `flint_dev_client_contract` | `{}` | Client, contract version, HTML editor support, pages, field components and slot components |

Try asking **Which tab should contain an old price next to the current
product price?** With the editable starter catalogue, the price is a sortable
integer in RUB minor units. The `product` tab has separate sections for
`name`, `price` and the media uploads. The host-login example
declares a read-only catalogue. The starter exposes `demo-products` and
`demo-sellers`. Turning off `FLINT_DEMO_CATALOG` leaves just the client tool.

The form description preserves tab and section order and places unassigned
controls in General. It includes the heading and image preview keys when
those fields are visible. A field with `savedFileStatus: true` can appear in
the edit layout to show processing status for an existing file, even when
`update` is false. Computed fields, dynamic choices and conditions are
marked without evaluating them. Repeaters describe the child controls, item
bounds and reorder support. No initial values, choices, formulas, stored
rows, storage paths or internal columns are included. Declared create and
update flags do not establish the permissions of an employee or a draft.

The client result describes the selected build. A bundled page can belong
to a disabled module. `fieldComponents` lists custom field renderers, so it
can be empty even when the standard editors are available. Only stock IDs
present in that build, custom components attached to visible fields and
visible resource preview slots are included. Arbitrary custom pages and
unrelated slots stay private.

## Register the module in a host

Import `github.com/assurrussa/flint/integrations/mcp` as `flintmcp`. Append the
module to the same panel that registers the resources. Enable it only in
the local application. Reuse the existing `panel.Run` entry point and configure
`LOG_CHANNEL=stderr` for this command.

```go
func localDeveloper(verify flintmcp.VerifyDeveloper) flint.Module {
    return flintmcp.Developer().
        Authorize(verify).
        Resources("demo-products", "demo-sellers").
        ClientContract().
        New()
}
```

`VerifyDeveloper` accepts a context and a dedicated token and returns
`(flintmcp.DeveloperAccess, error)`. Authenticate the developer, check token
purpose, expiry and revocation, and honor context cancellation. The callback
may run concurrently and several times per request. Return
`flintmcp.ErrInvalidToken` for a rejected key. Other errors temporarily
prevent disclosure. Keep credentials and arguments out of logs.

For example, a verified developer with access only to products and the
client contract can receive this grant.

```go
return flintmcp.DeveloperAccess{
    Subject:        principal.ID,
    Resources:      []string{"demo-products"},
    ClientContract: true,
}, nil
```

The module declaration caps each grant. Either resource or client access
can be enabled alone. Empty grants provide no access. Unknown or repeated
resource declarations, repeated options, a missing authorizer or no declared
capabilities fail registration. Neither panel membership nor an OAuth or
personal key provides developer access.

With this grant, the product's `seller` selector remains visible. The
`seller.name` column and the target resource ID require access to both
resources and an unambiguous model registration. A related column also
requires a readable matching field on the target. These restrictions apply
to descriptions, filters, layouts, nested fields and component discovery.

The service checks access when opening a session, during discovery and on
every tool call. It rechecks permissions before returning metadata. A changed
subject or rejected credential ends the session. Missing and forbidden
resources both return `not_found`. The command allows five seconds per tool
call, 64 KiB per input line and 256 KiB per result including text and
structured content. An oversized response fails with `result_too_large`.

See the [starter verifier](../examples/starter/mcp_developer.go) and the
[order metadata test](../examples/starter/mcp_developer_test.go) for a
host that explicitly adds the order resource. The optional module adds no
migrations or background services. Host bootstrap and credential validation
can still depend on the host's own services.
