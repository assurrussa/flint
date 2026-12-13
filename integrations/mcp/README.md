# Local MCP reads for Flint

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
scope, limits and revocation. The integration exposes only `flint_catalog`,
`flint_list_records` and `flint_read_record`.
