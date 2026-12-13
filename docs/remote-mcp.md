# Read Flint resources from a remote MCP client

A staff member can give a registered OAuth application read access to selected
model resources for 30 days. The client connects to the application's HTTPS
endpoint. It can call `flint_catalog`, `flint_list_records` and
`flint_read_record`. The [local MCP command](mcp.md) remains available
separately, including its optional proposal tools.

## Try the starter

Use the [independent starter](../examples/starter/README.md#run-the-example)
with built-in Access and the demo catalogue. Configure your authorization
server for a preregistered client, Authorization Code with S256 PKCE, resource
`https://panel.example.com/mcp` and scope `flint.read`. Register the client's
exact callback URL there. The authorization server must support discovery
and the [introspection profile](#introspection-profile) below. Its login
can be independent of panel sign-in.

Replace the example hosts and IDs with your own. The client ID on the
access token identifies the assistant. The introspection credentials belong
to the HTTP service. Store its secret in the server's secret settings.

```dotenv
FLINT_MCP_REMOTE=true
FLINT_MCP_REMOTE_URL=https://panel.example.com/mcp
FLINT_MCP_REMOTE_ISSUER=https://auth.example.com
FLINT_MCP_REMOTE_CLIENT_ID=inventory
FLINT_MCP_REMOTE_INTROSPECTION_URL=https://auth.example.com/introspect
FLINT_MCP_REMOTE_INTROSPECTION_CLIENT_ID=flint-resource-server
FLINT_MCP_REMOTE_INTROSPECTION_CLIENT_SECRET=<server-secret>
FLINT_MCP_REMOTE_ACCOUNTS='{"17":"staff-subject-42"}'
```

The map keys are existing numeric Flint account IDs from **Access →
Administrators**. Values are unique, verified OAuth subject IDs at the
configured issuer. Check them with the identity administrator. Never infer
a match from a name or email. The example grants no rights by itself.

1. Run `go run . migrate` from the starter and restart it. For Dokploy,
   [redeploy the starter](../examples/starter/README.md#deploy-the-starter-on-dokploy)
   with environment file creation and automatic migrations enabled. Only
   `admin` receives the remote settings. Route both the MCP endpoint and
   its metadata path to that service over trusted HTTPS ingress.
2. Give the employee global `mcp.use` and `mcp.remote` and the ordinary
   `resource.demo-products.list` permission. Sign in to Flint as that employee.
3. Open **Settings → MCP clients**, choose **Grant access**, select
   **Inventory assistant** and **demo-products**, then confirm with your
   password and any required second factor.
4. Connect the client to the displayed URL and complete OAuth. Ask for
   the catalogue and list products. Read the price of a visible product
   with its exact string ID. The [field conventions](mcp.md#query-the-catalogue)
   and server policies are shared with local reads.
5. Revoke the grant and repeat the request. Even an unexpired token loses
   access. Revocation covers every device using that client for this employee.

![A remote grant in React](starter-mcp-clients-react.png)

[View the mobile grant form in Vue](starter-mcp-clients-mobile-vue.png).

The starter exposes only demo products over HTTP, even with local proposals
enabled. `FLINT_MCP` independently controls local keys and the stdio command.
Both transports default to off. Disabling either keeps its stored data.
A custom client bundle must include `Flint/Settings/MCPClients` for remote
access and the [applicable local pages](mcp.md) for stdio.
Rebuild custom bundles with the matching SDK. The panel checks the form
revision against the current client, identity binding, partition and visible
fields. A stale revision returns HTTP 409. Loss of access to the client or
account can return HTTP 403. Neither response replaces an existing grant.
Reload the form and review the permissions before confirming.

## Embed the integration

Import `github.com/assurrussa/flint/integrations/mcp` as `flintmcp`. Register
one module alongside Settings and your compiled CRUD models.

```go
products := flintmcp.Resource("products").
    List("id", "name", "price").Detail("id", "name", "price").PageSize(25)
orders := flintmcp.Resource("orders").
    List("id", "status").Detail("id", "status", "total")

remote := flintmcp.Remote("https://panel.example.com/mcp").
    OAuth("https://auth.example.com", verifyAccessToken).
    Accounts(resolveAccount).
    Clients(
        flintmcp.Client("inventory", "Inventory assistant").Read("products"),
        flintmcp.Client("analytics", "Analytics assistant").Read("products", "orders"),
    )

modules = append(modules, remote.New(flintmcp.Config{}, products, orders))
```

Use `remote.WithStdio().New(...)` for both transports or the original
`flintmcp.New(...)` for local access alone. Supply `Config{Scope: scope}`
for [tenant-bound records](mcp.md#connect-a-host-model). The panel captures the
trusted partition at issuance and checks it on each read. Use a different
OAuth client ID for another partition, including after revocation.

- `verifyAccessToken(context.Context, string) (flintmcp.Identity, error)`
  authenticates a user access token. Return `flintmcp.ErrInvalidToken`
  for invalid credentials. Other errors indicate an unavailable provider.
- `resolveAccount(context.Context, flint.Principal) (string, error)` returns
  the employee's unique subject at the configured issuer. Fail on an absent
  or ambiguous mapping. Only this trusted binding identifies the employee.
  See the [starter adapter](../examples/starter/mcp_remote.go).

The checked grant stores the approved projection, an identity digest, the
account security version, MFA verification, expiry and last use. Replacing
a grant retires the previous ID atomically. A token's issuance second must
be strictly later than the grant creation second. If a token was issued in
the same second, obtain another one. A new token from an existing refresh
grant can qualify after reissue. Revoke the OAuth authorization at the
provider too if the client should lose its ability to refresh.

Every request rechecks the binding, grant, account and permissions. Fields,
filters and sorts remain limited to the intersection of the confirmed and
current declarations. Removing a role can suspend access while leaving
personal revocation available. The response is buffered until a final
check against the writer and the application policies for the resources
in the response. Row visibility is checked during the query. The final
check does not reload records. Data already delivered cannot be recalled.

## Introspection profile

The starter sends an authenticated HTTPS POST to the configured
[RFC 7662](https://www.rfc-editor.org/rfc/rfc7662.html) endpoint for every
bearer request. It uses client secret Basic authentication, a three-second
timeout, a 64 KiB response limit, no redirects and no token cache. Configure
the endpoint to report only user access tokens as active for this resource.
ID tokens, refresh tokens and service credentials must be rejected. The
provider must supply the following claims, some of which are optional in
the RFC.

- `active: true`, `token_type: Bearer`, matching `iss`, a user `sub` and a
  registered `client_id`
- `aud` containing the exact public resource URL, as a string or array
- space-separated `scope` including `flint.read`, Unix seconds `iat` and
  `exp`, and a valid `nbf` when present

## Transport and diagnostics

The supported [Streamable HTTP revision](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http)
is `2026-07-28`. Use a stateless client with JSON responses and the
[standard authorization flow](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization).
For `/mcp`, public discovery is at `/.well-known/oauth-protected-resource/mcp`.
The canonical URL comes from configuration. Clients send one POST with a
Bearer header, no query string, and a matching Origin when one is present.
Neither a panel cookie nor a personal MCP key authorizes this route.

| Response | Action |
| --- | --- |
| 401 with metadata challenge | Obtain a valid access token for the resource |
| 403 with insufficient scope | Request the indicated scope |
| Other 403 | Check HTTPS, host, origin, client registration, binding, grant, issuance time and current panel permissions |
| 405 | Use POST for the MCP endpoint |
| 413 | Reduce the request body to 64 KiB or less |
| 429 | Back off. The process accepts 16 simultaneous calls and 120 per minute per registered client ID |
| 503 | Check provider availability, request deadlines and server diagnostics |

Requests have a five-second budget, a 64 KiB input limit, a 256 KiB response
limit and at most 25 records per page. Custom HTTP middleware must preserve
read and write deadline support. A Go response writer wrapper can expose
the underlying writer with `Unwrap() http.ResponseWriter`. At a trusted TLS
proxy, forward the public host and port unchanged and configure the host
application to trust only that proxy. Keep Authorization headers, tokens,
arguments, query strings and response bodies out of proxy and application
logs. The panel audits issuance and revocation. Tool diagnostics include the
grant ID, outcome, duration and row count.

To reproduce the end-to-end OAuth test locally, run
`go test -C examples/starter -count=1 -run '^TestStarterRemoteMCP' .`
from the repository root. It uses the official Go SDK, local TLS servers,
a test issuer and a disposable database. No provider credentials are required.
