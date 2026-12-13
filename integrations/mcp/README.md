# MCP for Flint

Use [Remote MCP](../../docs/remote-mcp.md#embed-the-integration) to serve
read-only tools over HTTPS with an external OAuth provider. Register
`remote.New(cfg, resources...)` for HTTP alone or
`remote.WithStdio().New(cfg, resources...)` for both transports.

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
