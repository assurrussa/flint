# Use Flint from a local MCP client

For HTTPS clients, see [Remote MCP with OAuth](remote-mcp.md). Personal
keys belong to the local command. Both transports support reviewed proposals.
For an IDE that needs the panel's structure, see
[Developer MCP](developer-mcp.md). It has its own command and credential.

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
proposals and their request IDs. For [both transports](remote-mcp.md#embed-the-integration),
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
[`flint.MCPSection` callbacks](../examples/starter/bootstrap/mcp.go) via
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
decimal string per requested field in `flint.MCPSummaryResult.Sums`.
Flint discards invalid output or a result computed while access was lost.

For creation, declare the allowed detail fields in `ProposeCreate` and
mark mandatory keys in `MCPSection.RequiredCreate`. Authorize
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

Install `flint.IndependentAuth(...)` and built-in `flint.Access(...)` with no external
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
