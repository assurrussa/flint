# Use Flint from a local MCP client

For HTTPS clients, see [Remote MCP with OAuth](mcp.md). Personal
keys belong to the local command. Both transports support reviewed proposals.
For an IDE that needs the panel's structure, see
[Developer MCP](mcp.md). It has its own command and credential.

A local client launches the application's `flint:mcp` command over stdio.
It can discover selected model resources, list visible records and read an
active record. With explicit permission it can also propose a creation or an
update. Only the key owner can apply a proposal in the panel. Hosts may
also enable [summaries](#summarize-visible-orders) and delegate
[direct edits](#delegate-updates) of selected fields. The command has
no network listener. The [Go integration](../integrations/mcp) owns the SDK
dependency. Applications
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
| `demo-orders` | `id`, `status`, `total` | `id`, `status`, `fulfillment`, `total` | Filter by `fulfillment` or `status`, sort by `id` or `total` |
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
Orders never expose the delivery address or order items. Seller lookup
requires a separate selection when proposals are enabled.

The server accepts pages 1 through 100, at most 25 records per page and
one sort with direction `ascending` or `descending`. It allows five seconds
per tool call, accepts one JSON message per line up to 64 KiB excluding
the line ending and checks the 256 KiB result
budget including both text and structured content. An oversized result
fails as a whole with `result_too_large`. Narrow the filter or ask the host
to reduce the page size. A proposal whose diff exceeds the output budget
is rejected before storage, even when only the previous value is large.
Missing, deleted and out-of-scope IDs return `not_found`.

## Summarize visible orders

Grant global `mcp.summary` in addition to `mcp.use` and the order read
permissions. Select summaries for **Demo orders** when issuing a key.
Call `flint_summary` with the same choice values as `flint_list_records`.

```json
{"resource":"demo-orders","filters":{"fulfillment":"pickup","status":"draft"}}
```

Compare `count` and `sums.total` with the table filtered to draft pickup
orders. The result includes all matching rows visible to this employee
across pages. The starter's initial order fixture returns
`{"count":1,"sums":{"total":"360000"}}`. The string is an exact integer
in kopecks, or RUB 3,600. Check the catalog currency and minor units before
displaying a sum. A failed visibility check discards the result.

Declare `.Summary("total")` on a model projection listing the non-null
integer field. The client can use declared filters. It cannot submit
arbitrary expressions, raw SQL, or an alternate tenant.

## Propose a change

The starter ships with proposals off. To try both operations, follow the
[starter setup](#try-the-starter) with `FLINT_MCP=true`,
`FLINT_MCP_PROPOSALS=true` and the default `FLINT_DEMO_AUDIT=true`. Rerun
`go run . migrate` in the starter, rebuild the executable and restart both
the panel and the local command. The module adds the prefixed
`mcp_proposals` table when proposals are enabled. Upgrading an existing
installation also requires migration. It preserves earlier encrypted
proposals and their request IDs. For [both transports](#embed-the-integration),
the starter controls remote proposals separately with `FLINT_MCP_REMOTE_PROPOSALS`.

Grant members global `mcp.use` and `mcp.propose` plus the resource permissions
below. Issue a new key under **Settings → MCP keys**. Existing keys retain
their original read access. Select each operation separately.

| Goal | Select when issuing the key | Required resource permissions |
| --- | --- | --- |
| Suggest a price | Read products and propose updates | `resource.demo-products.list`, `resource.demo-products.update` |
| Suggest a new product | Read products, read sellers and propose creation | `resource.demo-products.list`, `resource.demo-products.create`, `resource.demo-sellers.list` |

Check `flint_catalog` for the effective `proposeCreate` and `proposeUpdate`
fields. A basic read key exposes the three read tools. A key with either
operation also exposes `flint_proposal_status` and the corresponding proposal
tool. No tool accepts a decision.

For `flint_propose_create`, first list `demo-sellers`. This projection contains
only `id` and `name`. Use the chosen seller's **string ID** from that list.
For example, if the chosen seller has ID `"1"`, send

```json
{
  "resource": "demo-products",
  "requestId": "studio-lamp-001",
  "values": {"name": "Studio lamp", "price": "48900", "seller": "1"}
}
```

For `flint_propose_update`, read the product and send the field to change.
For a price of RUB 1,299 on product 17, send

```json
{
  "resource": "demo-products",
  "id": "17",
  "requestId": "catalogue-price-0001",
  "values": {"price": "129900"}
}
```

Send integers as exact decimal strings and booleans as JSON booleans. For
money, read `currency`, `minorUnits` and `fractionDigits` from the field in
the catalogue. For instance, `"129900"` represents RUB 1,299.00 with two
fraction digits, JPY 129,900 with zero or KWD 129.900 with three. Flint
does no currency conversion. The starter sets the product field to RUB.

A pending result includes `proposalId`, `operation`, `status`, `changes`,
`expiresAt` and the panel-relative `reviewPath`. An update with no difference
returns `unchanged` without a review link. To check a pending proposal, call
`flint_proposal_status` with `{"proposalId":"<returned ID>"}` using the same
key. It returns only the ID and current status.

### Review in the panel

Open the returned link or go to **Settings → MCP keys → MCP proposals** in the
same account and partition. Check the key name, resource, record, seller
name and ID where applicable, and each proposed value. Review an update
against its original values. Within **15 minutes**, choose **Apply** or
**Reject**. The private review request binds the decision to this browser
session and the displayed snapshot. If the response is lost, the client
checks the current status before offering another decision.

![Reviewing the old and proposed price of a Desk Mat in React](starter-mcp-update-react.png)

The [mobile Vue example](starter-mcp-create-mobile-vue.png) shows a new
product with its seller and price before the first save.

Applying rechecks the account, key, permissions, scope, record revision,
original values, related records and model validation. A stale proposal
cannot overwrite another edit. Review the current record and send a new
request. A successful write, its history entry with `proposal_id`, the
decision and the security audit commit together. A second click cannot
apply the change twice. Final statuses are `applied`, `rejected`, `expired`
and `stale`. Inaccessible records and revoked keys cannot be reviewed.

Use a nonblank `requestId` of up to 128 characters. Retry the same operation
and inputs with that ID and key to recover the result for 24 hours from
submission. Different inputs with the same ID conflict. New requests are
limited to 10 per minute per key. Local and remote proposals share a limit
of 25 pending per account and partition. Revoked and expired keys or remote
grants release their pending slots.

Flint encrypts proposal snapshots with the application key. After 24 hours
they become inaccessible. New submissions prune up to 100 old rows at a
time. The resource's audit history has its own retention policy.

## Delegate creation

The employee can narrow the creation fields for each personal key or
remote client. Required fields stay selected. A client sends exactly the
fields listed in the grant’s `proposeCreate` catalogue entry. The server
rechecks the complete developer contract and the selected fields when
preparing, reviewing and applying the change. Changing the developer
contract can invalidate an older grant.

For an application that permits direct creation, explicitly declare the
ceiling on the resource. For example, a notes resource can permit a title
on its own and require approval when the grant also includes a memo.

```go
notes := flintmcp.Resource("notes").
    Detail("id", "title", "memo").
    ProposeCreate("title", "memo").
    DirectCreate("title")
```

Select **Write directly** for each permitted field when issuing the grant.
The employee needs `mcp.use`, `mcp.propose`, `mcp.write` and the ordinary
list and create permissions. A remote application must explicitly allow
`ProposeCreate("notes").DirectCreate("notes")` on its client registration
and request `flint.read flint.propose flint.write`.

Call `flint_create_record` with `resource`, `values` and a unique
`requestId`. All fields must allow direct creation for immediate execution.
One review-only field puts the whole record up for approval. A forbidden
field rejects the request. Reuse the request ID only to retry an identical
call. `flint_propose_create` always requests a panel review, including
when direct creation is enabled. The starter keeps direct creation off.

## Delegate updates

In the starter, enable `FLINT_MCP_COMMANDS=true` alongside
`FLINT_MCP=true`, `FLINT_MCP_PROPOSALS=true` and `FLINT_DEMO_AUDIT=true`.
Migrate and restart both web and worker processes. Keep
`FLINT_BACKGROUND_OPERATIONS=auto` and a durable queue for queued edits.
Issue a fresh key. Existing keys and pending reviews retain their original
limits. The starter uses the following field declarations.

```go
products := flintmcp.Resource("demo-products").
    List("id", "name", "price").Detail("id", "name", "price").
    ProposeUpdate("name", "price").
    DirectUpdate("name").BulkUpdate("name", "price").QueueUpdate("name")
```

| Selection | Additional global permission | Result |
| --- | --- | --- |
| Propose updates | `mcp.propose` | The employee can review selected fields. |
| Direct update | `mcp.write` | Selected update fields can be saved immediately. |
| Bulk update | `mcp.bulk` | The client can send an explicit list of IDs and versions. |
| Queue update | `mcp.bulk` | Selected bulk fields may run in background batches. |

All four require `mcp.use`, current resource permissions and a matching
grant. Direct and bulk selections must be subsets of the update selection.
A bulk selection alone requires review. A denied field rejects the command.
If even one allowed field needs review, **the whole command waits**. For
example, sending both name and price leaves both unchanged until approval.
Calling `flint_propose_update` always requests a review.

Read each record with `flint_read_record`. Copy its opaque `_version` into
the corresponding change sent to `flint_update_records`.

```json
{
  "resource": "demo-products",
  "requestId": "inventory-rename-1",
  "changes": [
    {"id": "1", "version": "<copy _version>", "values": {"name": "Desk mat"}}
  ]
}
```

A foreground command accepts up to 100 distinct records of one resource.
A conflict or denial rolls back the whole transaction. Set `"queued": true`
for up to 1,000 records. The 64 KiB input and 256 KiB response limits also
apply. To edit a filtered selection, collect explicit IDs and versions.
Changing a filter later cannot add records to a submitted command.

Each worker transaction commits up to 100 records and its progress together.
The worker checks current identity, grant, permission and row policy on
every batch. Open **My operations** to check progress or stop a job.
A stop, conflict or revocation preserves completed batches. Poll
`flint_proposal_status` using the original grant. An accepted job can be
`queued`, `running`, `applied`, `stopped` or `failed`. Lost access also
prevents reading its status.

### Register a custom section

The starter maps `my-posts`, `trash-my-posts` and `cancel-orders` to
[`mcp.Section` callbacks](../examples/starter/bootstrap/mcp.go) via
[`flintmcp.Config.WithSection`](../examples/starter/main.go).
`my-posts` restricts titles to the current author and checks the revision
under lock. `cancel-orders` offers a reviewed reason and comment through
the existing record action. To request reversible removal of a personal
post, grant `trash-my-posts` separately and propose `{"state":"trash"}`
with `flint_propose_update`. The host checks `posts.view`, `posts.delete`,
the author and the revision. A reviewer must approve the transition.
The author can restore the post in the panel with `posts.restore`.
The client cannot choose an arbitrary action
or invoke a panel route.

To search personal titles, pass `{"resource":"my-posts","filters":{"title":"winter"}}`
to `flint_list_records`. The host applies the filter to the author's active
posts. A host that opts into `Summary` implements a callback receiving the
same allowed filters and the granted integer fields. Aggregate all visible
rows regardless of the current page. Return the count and one canonical
decimal string per requested field in `mcp.SummaryResult.Sums`.
Flint discards invalid output or a result computed while access was lost.

For creation, declare the allowed detail fields in `ProposeCreate` and
mark mandatory keys in `mcp.Section.RequiredCreate`. Authorize
`resource.Create`, validate with `ValidateCreate` and insert in `Create`.
Return the new record ID. Flint reads it back through the section policy
and checks the submitted values before commit. Preserve the host's
transactional history. Existing `Validate` and `Apply` callbacks handle
updates only. Business actions and reversible trash operations remain
separate grants.

Authorize the section and every record in the host. Keep validation free
of side effects. Check ownership and revision again in `Apply` and use
the supplied Laravel transaction. External effects need their own durable
handoff after commit. A database rollback cannot undo a sent message.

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
        Filters("fulfillment", "status").Summary("total").Sorts("id", "total").PageSize(25),
    flintmcp.Resource("demo-sellers").
        List("id", "name").Detail("id", "name").PageSize(25),
    flintmcp.Resource("demo-products").
        List("id", "name", "price").
        Detail("id", "name", "price").
        ProposeCreate("name", "price", "seller").
        ProposeUpdate("price").PageSize(25),
))
panel := flint.New(config, modules...)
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

Omit both proposal methods for read-only access. For proposals, configure
`Config.Journal`, record revisions and history on the model. Use editable,
non-nullable text, textarea, integer or boolean fields visible in `Detail`
and tracked unmasked in history. The model's validation runs during preview
and again on apply. Keep preview callbacks free of side effects. Reactive
forms and repeaters are unsupported. Declare the complete creation input,
including every required field. Updates can use any nonempty subset of
the declared update fields.

Creation can also use an existing `BelongsTo` field. Register one matching
target resource with its ID and text title field in both `List` and
`Detail`. The key must explicitly include that target. Flint checks its
row policy and the relation's allowed choices. Changing the creation
contract can require a fresh key. Changing a relation on update is
unsupported.

Install `adminauth.Module(...)` and built-in `access.Module(...)` with no external
source. Use `Config.Authorize` for additional admission rules that must
also run in the CLI. A custom
bundle must include `Flint/Settings/MCPKeys` and, when proposals are
enabled, `Flint/MCP/Proposals`. Run the application's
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

Each key belongs to one account and can be revoked separately.
At issuance choose 1, 7, 30, 90 days or a custom positive whole number of
days within the host limit. A day is 24 hours. The defaults are 30 days
and a 90-day maximum. A smaller maximum caps an omitted default.
Set `flintmcp.Config{DefaultGrantDays: 7, MaxGrantDays: 120}` to change
the policy for newly issued keys and remote grants. Stored deadlines,
existing field grants and the 15-minute review window remain unchanged.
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


## Use Flint from a remote MCP client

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

### Try the starter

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

### Propose a change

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

#### Review and retry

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

### Delegate client operations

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

### Embed the integration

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

### Introspection profile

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

### Transport and diagnostics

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


## Developer MCP for Flint

Ask an IDE assistant where the product editor puts the price, which controls
depend on a draft, or which components the current Vue bundle declares.
`flint:mcp-dev` serves this information from the panel registered by the
local application. Rebuild and restart the command after changing Go
declarations or embedded assets.

The command runs over stdio. It exposes no record reads, proposals, HTTP
endpoint, SQL, shell, source browsing or file editing. The IDE uses its own
workspace access to inspect code and propose edits. For employee access to
records, see [personal keys](mcp.md) or [Remote MCP](mcp.md).

To ask about Flint's public Go and SDK APIs without connecting to a host,
use [Context7](context7.md).

### Connect an IDE to the starter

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

### Inspect a panel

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

### Register the module in a host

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
