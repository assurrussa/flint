# Use Flint from a remote MCP client

See [Delegate creation](mcp.md#delegate-creation) for the separate permissions
needed to create records directly. Existing connections keep their previous
limits when an application enables new operations.

A staff member can give a registered OAuth application read access to selected
model resources for a chosen [duration](mcp.md#key-lifecycle), 30 days by
default. Over HTTPS the client can call `flint_catalog`,
`flint_list_records` and `flint_read_record`. With separate consent it can
[propose a change](#propose-a-change). Only the employee who granted access
can apply or reject it in Flint. MCP exposes no decision tools. Direct edits require separate
[field and client grants](#delegate-client-operations).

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
FLINT_MCP_REMOTE_PROPOSALS=false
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

The [starter](../examples/starter/README.md#remote-mcp-client) exposes only
demo products over HTTP until you enable remote proposals. Local access
uses independent switches, `FLINT_MCP` and `FLINT_MCP_PROPOSALS`. All four
switches default to off. Disabling a transport keeps its stored data.

<details lang="ru">
<summary>Как ограничить чтение записей через удалённый MCP</summary>

Зарегистрируйте приложение OAuth и разрешите только нужные ресурсы и поля. Проверьте
`flint_read_record` для доступной и закрытой записи. Выдавайте согласие на предложения
изменений отдельно.

</details>

## Propose a change

1. Set `FLINT_MCP_REMOTE_PROPOSALS=true` alongside `FLINT_MCP_REMOTE=true`.
   Keep `FLINT_DEMO_AUDIT=true` and set `APP_URL` to the panel's public HTTPS
   origin, such as `https://panel.example.com`, without the panel path.
   Run `go run . migrate` in the starter and restart the application.
   The migration preserves existing [local proposals](mcp.md#review-in-the-panel).
2. Grant the employee `mcp.propose` in addition to the read permissions
   above. Allow `flint.propose` for the client at the OAuth provider.
3. Issue a new grant under **Settings → MCP clients**. Existing read grants
   stay read-only. Select product reads and each desired operation separately.

| Operation | Additional employee permissions | Extra selection in Flint |
| --- | --- | --- |
| `flint_propose_update` | `resource.demo-products.update` | Update proposals for product prices |
| `flint_propose_create` | `resource.demo-products.create`, `resource.demo-sellers.list` | Seller reads and creation proposals for products |

![Proposal permissions for Inventory in React](starter-mcp-remote-permissions-react.png)

Configure the assistant to request **`flint.read flint.propose`** when
connecting. The initial OAuth challenge requests only `flint.read`. A
read-only token hides proposal tools and fields. Calling an otherwise
permitted proposal tool directly can trigger an HTTP 403
`insufficient_scope` challenge for both scopes. Additional OAuth scopes
cannot override the employee's grant or the resource policies.

With the [Go SDK v1.8.0](https://github.com/modelcontextprotocol/go-sdk/blob/v1.8.0/auth/authorization_code.go),
set `ScopeFilter` before creating the assistant's handler. Here `cfg` is
the client's configured `*auth.AuthorizationCodeHandlerConfig`. See the
[starter OAuth test](../examples/starter/mcp_oauth_test.go) for a full connection.

```go
cfg.ScopeFilter = func(_ []string) []string {
    return []string{"flint.read", "flint.propose"}
}
handler, err := auth.NewAuthorizationCodeHandler(cfg)
```

Ask the assistant to propose a price of RUB 1,299 for product 17. The
[tool inputs](mcp.md#propose-a-change) match stdio, including the exact
string `"129900"` in kopecks. For a new desk lamp priced at RUB 2,490, list
`demo-sellers` first. Submit the name, price `"249000"` and a visible
seller's string ID.

### Review and retry

Open the returned `reviewUrl` or go to **Settings → MCP clients → MCP
proposals**. For pending proposals Flint builds this URL from `APP_URL`
and the panel-relative `reviewPath`, including any custom prefix. The link
grants no access. Sign in with the same account and partition, check the
client, record and proposed values, then choose **Apply** or **Reject**.
An unchanged price returns `unchanged` without a link.

[Review a proposed price on a phone in Vue](starter-mcp-remote-review-mobile-vue.png).

The deadline is the earliest of 15 minutes after submission, the grant's
expiry and the original access token's expiry. Refreshing a token cannot
extend the deadline. Flint does not store the token or check its revocation
at the provider during browser review. **Revoke or replace the grant in
Flint** to block pending proposals. Reissuing access cannot revive them.

If a reply is lost, repeat the exact request with its original `requestId`
within 24 hours using the same grant. A fresh token with both scopes works.
Changed inputs with that ID conflict. `flint_proposal_status` takes
`proposalId` and returns only the ID and status under the original grant
and current operation permissions. Each grant allows 10 new proposal
requests per minute. The employee may have 25 pending proposals per
partition across both transports.

## Delegate client operations

Declare the [update fields](mcp.md#delegate-updates) on the model. Grant
resource keys separately to each remote application. For example, an
inventory client allowed to update selected product fields can use

```go
inventory := flintmcp.Client("inventory", "Inventory assistant").
    Read("demo-products").ProposeUpdate("demo-products").
    DirectUpdate("demo-products").BulkUpdate("demo-products").
    QueueUpdate("demo-products")
```

The starter exposes this option with `FLINT_MCP_REMOTE=true`,
`FLINT_MCP_REMOTE_PROPOSALS=true` and `FLINT_MCP_COMMANDS=true`.
The employee chooses fields and duration under **Settings → MCP clients**.
Existing grants keep their previous permissions and deadlines. Direct
edits additionally require `flint.write` in the OAuth token alongside
`flint.read flint.propose`, global `mcp.write`, and the selected fields.
Bulk edits require `mcp.bulk`. The original token expiry also bounds queued
work. Review and queued execution recheck the employee's grant.

For [summaries](mcp.md#summarize-visible-orders), declare the summed
fields on the resource and `.Read("orders").Summary("orders")` on the
client. Grant `mcp.summary` to the employee and select the resource for
summaries. The starter keeps its order summary on stdio.

## Embed the integration

Import `github.com/assurrussa/flint/integrations/mcp` as `flintmcp`. Register
one module alongside Settings and your compiled CRUD models with independent
sign-in and built-in Access. Configure `flint.Config.Journal`, record revisions and
[model history](mcp.md#connect-a-host-model) for proposals.

```go
products := flintmcp.Resource("demo-products").
    List("id", "name", "price").Detail("id", "name", "price").PageSize(25).
    ProposeCreate("name", "price", "seller").ProposeUpdate("price")
sellers := flintmcp.Resource("demo-sellers").
    List("id", "name").Detail("id", "name").PageSize(25)

inventory := flintmcp.Client("inventory", "Inventory assistant").
    Read("demo-products", "demo-sellers").
    ProposeCreate("demo-products").ProposeUpdate("demo-products")
analytics := flintmcp.Client("analytics", "Analytics").
    Read("demo-products")
pricing := flintmcp.Client("pricing", "Pricing assistant").
    Read("demo-products").ProposeUpdate("demo-products")

remote := flintmcp.Remote("https://panel.example.com/mcp").
    OAuth("https://auth.example.com", verifyAccessToken).
    Accounts(resolveAccount).
    Clients(inventory, analytics, pricing)

modules = append(modules, remote.New(flintmcp.Config{}, products, sellers))
```

Resource methods name **fields**. Client methods name **resource keys**.
Declare each operation once with all keys. Proposal targets and related
lookups must be readable by that client. Omit both proposal methods on
clients that should only read. For proposals set `APP_URL` to the panel's
HTTPS origin. Local development also accepts an HTTP loopback origin.
Rebuild custom bundles with the matching SDK. Include `Flint/Settings/MCPClients`
for remote access, `Flint/Settings/MCPKeys` for stdio and `Flint/MCP/Proposals`
when proposals are enabled. Run the application's migrations before use.

Use `remote.WithStdio().New(...)` to also offer all declared resources
and operations to personal keys. For local product reads alone, use
`remote.WithStdioReadOnly("demo-products").New(flintmcp.Config{}, products, sellers)`
instead. Use [`flintmcp.New(...)`](mcp.md) for stdio alone.

Supply `flintmcp.Config{Scope: scope}`
for [tenant-bound records](mcp.md#connect-a-host-model). The panel captures the
trusted partition at issuance and checks it on each call. Use a different
OAuth client ID for another partition, including after revocation.

- `verifyAccessToken(context.Context, string) (flintmcp.Identity, error)`
  authenticates a user access token. Return `flintmcp.ErrInvalidToken`
  for invalid credentials. Other errors indicate an unavailable provider.
- `resolveAccount(context.Context, flint.Principal) (string, error)` returns
  the employee's unique subject at the configured issuer. Fail on an absent
  or ambiguous mapping. Only this trusted binding identifies the employee.
  See the [starter adapter](../examples/starter/mcp_remote.go).

The form revision binds the client, account, partition, available fields,
operations and required reads. On HTTP 409, reload the form and review the
options again. Loss of access can return HTTP 403. Neither error replaces
an existing grant.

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
in the response. Ordinary reads check row visibility during the query.
For proposal snapshots the final check also reviews the record and its
relationships again. Data already delivered cannot be recalled.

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
- space-separated `scope` including `flint.read` and, for proposals,
  `flint.propose`, plus `flint.write` for direct edits, Unix seconds `iat` and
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
