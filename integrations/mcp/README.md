# MCP for Flint

Use [Developer MCP](../../docs/developer-mcp.md) to inspect declarations from
an IDE. Register `flintmcp.Developer().Authorize(verifyDeveloper).Resources("products").ClientContract().New()`
in the local host. The separate `flint:mcp-dev` command works with either
login mode and does not require personal keys, Settings or MCP migrations.

Use [Remote MCP](../../docs/remote-mcp.md#embed-the-integration) to serve
reads, optional summaries and delegated updates over HTTPS with an external OAuth provider. Register
`remote.New(cfg, resources...)` for HTTP alone or
`remote.WithStdio().New(cfg, resources...)` for both transports with all
declared resources available for personal keys. To limit those keys to reads
of specific resources, use `remote.WithStdioReadOnly("products").New(cfg, resources...)`.

## Remote proposals

Declare the permitted **fields** on the resource and the permitted
**resource keys** on each OAuth client. For a pricing assistant:

```go
products := flintmcp.Resource("products").
    List("id", "name", "price").Detail("id", "name", "price").
    ProposeUpdate("price")
pricing := flintmcp.Client("pricing", "Pricing assistant").
    Read("products").ProposeUpdate("products")
remote := flintmcp.Remote("https://panel.example.com/mcp").
    OAuth("https://auth.example.com", verifyAccessToken).
    Accounts(resolveAccount).Clients(pricing)
modules = append(modules, remote.New(flintmcp.Config{}, products))
```

Configure the journal, model history and revisions, and run migrations.
The employee needs `mcp.use`, `mcp.remote`, `mcp.propose` and the matching
resource permissions. Select each operation explicitly in **Settings →
MCP clients**. Existing read grants stay read-only until replaced.

The initial OAuth challenge requests `flint.read`. Configure the assistant
to request `flint.read flint.propose` to discover the proposal tools.
Each pending proposal contains a `reviewUrl` based on the application's
trusted public `APP_URL` and a panel-relative `reviewPath`. Only the employee
who granted access can apply or reject it in Flint.

For [direct and bulk edits](../../docs/remote-mcp.md#delegate-client-operations),
declare the updated fields, client resources and grant selections separately.
Choose `Config{DefaultGrantDays: 7, MaxGrantDays: 90}` to set the issuance
policy for both transports. See the [starter examples](../../docs/mcp.md#delegate-updates)
for versioned writes, mixed review, worker batches and custom sections.

## Local clients

Import `github.com/assurrussa/flint/integrations/mcp` as `flintmcp`.
Add one module to a Flint panel with independent authentication, built-in
Access, Settings and an existing model-backed resource.

```go
modules = append(modules, flintmcp.New(flintmcp.Config{},
    flintmcp.Resource("orders").List("id", "status").
        Detail("id", "status", "total").PageSize(25),
))
```

Run your Laravel Go migrations. A member with global `mcp.use` and the
resource's list permission can create a personal key under **Settings → MCP keys**.
Have the local client launch the application with the argument `flint:mcp`
and supply the key in the child process environment as `FLINT_MCP_TOKEN`.
Reserve stdout for MCP and send application logs to stderr.

The [host guide](../../docs/mcp.md) covers the starter, tool inputs, tenant
scope, limits and revocation. Read-only keys expose `flint_catalog`,
`flint_list_records` and `flint_read_record`.

To [enable proposals](../../docs/mcp.md#propose-a-change), configure the
journal, history and revisions. Add `ProposeCreate(...)` or `ProposeUpdate(...)`
to a resource with explicit field keys and run migrations. Each operation
requires global `mcp.propose`, the corresponding model permission and a
separate selection when issuing the key. The client can call
`flint_propose_create` or `flint_propose_update` as granted and check
`flint_proposal_status`. Only the key owner can apply or reject a proposal
in the panel.
