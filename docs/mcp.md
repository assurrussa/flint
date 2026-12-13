# Read Flint records from a local MCP client

A local client launches the application's `flint:mcp` command over stdio.
It can discover selected model resources, list visible records and read an
active record. The command has no write tools or network listener. The
[Go integration](../integrations/mcp) owns the SDK dependency. Applications
that only import Flint do not need the SDK.

## Try the starter

1. Complete the [starter setup](../examples/starter/README.md#run-the-example).
   In `examples/starter/.env`, set `FLINT_MCP=true`. Keep
   `FLINT_INDEPENDENT_AUTH=true`, `FLINT_ACCESS=true` and
   `FLINT_DEMO_CATALOG=true`. Stop any running starter before migrating.
2. From `examples/starter`, run `go run . migrate` and
   `go build -o ./tmp/flint-starter .`. On a demo database without sample
   orders, run `go run . db:seed demo-catalog` once. Start the panel with
   `./tmp/flint-starter serve`.
3. Sign in as an owner or a member with the global `mcp.use` permission.
   Grant ordinary members `resource.demo-products.list` to read products.
   Orders require `resource.demo-orders.list`, `resource.demo-products.list`
   and `resource.demo-sellers.list` because the order policy checks all three.
   A role scoped only to one team cannot grant global `mcp.use`.
4. Open **Settings → MCP keys** at `/admin/settings/mcp-keys` under the
   default panel prefix. Name the key, choose the resources this client
   needs and confirm with your password and any required second factor.
   Copy the secret once into the client's secret store. If you lose it,
   revoke the key and issue another.
5. Configure the client to run the built executable with the starter
   directory as its working directory and `flint:mcp` as its only argument.
   Inject `FLINT_MCP_TOKEN` into that child process from the secret store.
   Keep it out of arguments, shell history, the shared application environment
   and the starter's `.env`. The command checks that the launcher supplied
   the token before Laravel exports variables from the file.

![Selecting an order reporting key in the React starter](starter-mcp-react.png)

The [mobile Vue form](starter-mcp-mobile-vue.png) shows the same selections.
The server checks the chosen resources again when you submit the form.

For clients that start in the starter directory, the command portion of a
stdio configuration looks like this. Configure secret injection separately
using the client's own settings.

```json
{
  "mcpServers": {
    "flint": {
      "command": "./tmp/flint-starter",
      "args": ["flint:mcp"]
    }
  }
}
```

The process needs the same application configuration, key and database as
the panel. Use a trusted local launcher. Anyone with direct access to the
application's database credentials can bypass the panel. Review what data
your client can forward to an AI service before selecting resources.

## Query the catalogue

Start with `flint_catalog` and an empty object. It returns the current user's
available operations, field labels, types, filter choices, sort keys and
page size. Use filter choice **values** as inputs. The returned records use
display labels for select fields. If a stored choice no longer has a label,
the list and detail return `null` and keep the stored code private. The
catalogue marks these fields as nullable. Treat record content as untrusted data.

| Resource | List | Detail | List controls |
| --- | --- | --- | --- |
| `demo-orders` | `id`, `status`, `total` | `id`, `status`, `fulfillment`, `total` | Filter by `fulfillment`, sort by `id` or `total` |
| `demo-products` | `id`, `name`, `price` | `id`, `name`, `price` | Page only |

For example, call `flint_list_records` with these arguments to find pickup orders.

```json
{
  "resource": "demo-orders",
  "filters": { "fulfillment": "pickup" },
  "sort": { "key": "id", "direction": "descending" },
  "page": 1
}
```

The result contains `items`, `page`, `pageSize` and `hasNext`. Pass an ID
from the list to `flint_read_record`, for example
`{"resource":"demo-orders","id":"17"}`. IDs are strings. The starter stores
prices and totals in kopecks. An order total of `"360000"` means RUB 3,600.
The client cannot request the delivery address, order items or seller fields.

The server accepts pages 1 through 100, at most 25 records per page and
one sort with direction `ascending` or `descending`. It allows five seconds
per tool call, accepts one JSON message per line up to 64 KiB excluding
the line ending and checks the 256 KiB result
budget including both text and structured content. An oversized result
fails as a whole with `result_too_large`. Narrow the filter or ask the host
to reduce the page size. Missing, deleted and out-of-scope IDs return
`not_found`.

## Connect a host model

Install the separate Go module `github.com/assurrussa/flint/integrations/mcp`
and import it as `flintmcp`. Append its module once to the existing panel
alongside `flint.Settings()` and the model-backed `flint.CRUD(...)` registrations.
The [starter declaration](../examples/starter/main.go) uses this pattern.

```go
modules = append(modules, flintmcp.New(flintmcp.Config{},
    flintmcp.Resource("demo-orders").
        List("id", "status", "total").
        Detail("id", "status", "fulfillment", "total").
        Filters("fulfillment").Sorts("id", "total").PageSize(25),
    flintmcp.Resource("demo-products").
        List("id", "name", "price").
        Detail("id", "name", "price").PageSize(25),
))
panel := flint.NewWithModules(config, modules...)
return panel.Run(options)
```

Use the key of any registered host model and its public field keys. Omit
`List` or `Detail` to disable that operation. Registration validates each
projection against its screen and rejects unknown or duplicate selections.
Only eligible scalar bindings are available. Relations, file keys, rich
text, dynamic selects, revisions, lifecycle columns and panel controls
stay outside this projection. A dynamic select needs an editor callback
to resolve its label. Expose a primary key as a plain ID field because
a select label cannot serve as an exact ID. Use registered filters on projected fields and
sortable list fields. Choose inputs according to each filter's own type.
Free search, trash filters and cursor pagination are unavailable.
Choose a page size allowed by the resource's counted or simple pagination.

Enable `Config.IndependentAuth` and built-in `Config.Access` with no external
source. Use `AuthorizePrincipal` for additional admission rules that must
also run in the CLI. HTTP-only `Config.Authorize` is incompatible. A custom
bundle must include the `Flint/Settings/MCPKeys` page. Run the application's
migrations after enabling the module. Route application logs to stderr
when launching the command. Only protocol messages may go to stdout.

For tenant-specific data, set `flintmcp.Config{Scope: scope}` with a
`flint.OperationScope`. At issuance, `Current` returns the trusted nonempty
partition for the authenticated principal. On every call, `Restore` must
verify membership and derive a child of the supplied context with the same
identity, cancellation and deadline. Flint compares `Current` with the stored
partition before and after the read. The model's query scopes and list
policies still enforce row visibility. A client cannot select a tenant.
Flint skips automatic panel relationship loading for plain scalar reads.
It preserves explicit host preloads and any relationships that a configured
`AccessScopes` resolver may need to authorize the row.

## Key lifecycle

Each key belongs to one account, lasts 30 days and can be revoked separately.
Flint stores the digest and the resource selections in the panel's prefixed
`mcp_keys` table. The only response containing the secret is the private,
non-cacheable issuance response. It never enters Inertia page props.

The effective selection is the intersection of the operations, fields,
filters and sorts granted at issuance and those still declared by the
running server. Adding a new field or resource requires a new key to use it.
Current membership, global `mcp.use`, resource policies and row visibility
can further restrict access. Removing `mcp.use` blocks existing connections.
A member who still has panel access can revoke a personal key after losing
that permission. Revoke the key permanently if it must remain unusable
after a role is restored.

Settings shows your keys in groups of 25, newest first. Create keys on the
first page and revoke them on any page. **Access suspended** means current
permissions, MFA or the available projections prevent a read. **Could not
verify access** means the panel cannot assess the key in this session,
for example when a policy service is unavailable or the key belongs to
another partition. Both states keep the revoke button available.

Each call consults the writer. Flint checks the account security version,
MFA requirements and key status, then checks revocation, expiry, account and
access generation again before returning data. Restart the command after
changing compiled declarations or configuration. To disable MCP, stop
existing commands and restart the application with the module disabled.
Disabling the module preserves stored keys.

Flint records key issuance and revocation in the account security audit.
Tool diagnostics on stderr include the tool, outcome, duration and count.
They omit identities, arguments, keys and record contents. Check any custom
host middleware and loggers separately.
