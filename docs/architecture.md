# Flint architecture

Flint is a Laravel Go package that adds an admin panel to a host application. An application can expose a model with `flint.Model` or register its own business action through `flint.Module`. The host owns its users, business models, record scope and business policies.

## Follow a request through the panel

1. The host boots Laravel with [the chosen modules](modules.md). Flint
   checks routes, required pages and dependencies at registration.
2. Laravel resolves the session. The panel [checks admission](authorization.md)
   and the destination's policies. The host still scopes every record.
3. A [handler](routing.md) returns a page, a grid, a form or an HTTP
   response. The shared Inertia shell supplies authorized navigation.
4. A write enters its own route. The [host request](requests.md) validates
   input before an application use case changes data. For a registered
   resource, the model adapter supplies the standard write path instead.
5. The client displays the result. React and Vue consume the same server
   decisions. A disabled module contributes no routes or menu items.

For a concrete example, follow a post from the [grid and editor](standalone-forms.md)
to the [application transaction](../examples/starter/posts/usecases.go).
A panel can combine this path with model-backed screens in the same shell.

## Package boundaries

The root `flint` package exposes panel constructors, module descriptors and resource registration. It assembles the panel and registers routes, migrations and assets with Laravel Go. `internal/modules` contains the built-in Go modules. Their shared web contract in `internal/panelweb` uses Laravel Go and Inertia. The identity contract in `internal/panel` uses the Go standard library. React and Vue consume the same panel protocol through the existing UI packages.

Built-in modules use the shared web contract. Modules that need the current principal also import the identity package. Hosts can use `flint.New` with both built-in constructors and their own `flint.Module` values. The public `flint/crud` package supplies typed model filters.

The [module extraction walkthrough](../maintainers/walkthrough.md) maps public entry points to their implementations and describes how to verify registration, access decisions and queued data across upgrades.

## Contracts to preserve when changing adapters

| Boundary | Stable behavior | Executable example |
| --- | --- | --- |
| Resource and model | The server projects readable fields, evaluates policy on each row and rechecks scope, revision and rules on write. An action accepts a revision and computes changes under lock. | [Model and action tests](../internal/modules/crud/actions_test.go) |
| Navigation and settings | The server supplies permitted destinations, groups, local URLs and actions. The React and Vue clients use identical props. | [External module](../examples/starter/web/tests/module-composition.spec.js) |
| HTTP and files | The panel admits the request before dispatch. A file handler checks access to the row and field, then supports range reads without running UI sharing hooks. | [File and range tests](../examples/laravel-resource/tus_test.go) |
| SDK and browser | The page manifest declares supported pages. Drafts survive cancelled navigation. A successful save permits the redirect. | [Form navigation](../examples/starter/web/tests/admin.spec.js), [attachments](../examples/starter/web/tests/richtext.spec.js) |

Keep model inspection and SQL shape checks in the Laravel adapters and
`internal/modelscope`. The HTTP handlers in `internal/modules/monitor` build
authorized views of queues and workflows. Workflow queries live in
`internal/modules/workflowmonitor`. The renderer needs no journal or queue
access. These divisions let another backend reuse the client
contracts and run the same browser scenarios. When adding a feature, check
the disabled case with stored data and a changed panel prefix as well as
the enabled case. Use `make ui-build` for SDK changes and `make check` to
exercise the packaged clients and consumers.

## Identity, sessions and permissions

The [access guide](access.md) describes how to install and operate role-based access. `internal/rbac` holds the transport-independent model. The SQL store reads consistent generations from primary, and a separate RCU runtime publishes one immutable generation at a time. Web and direct operations use the same admission and record policies. Host transports own authentication and connection lifecycle.

A panel principal is a stable pair of namespace and subject. A web request resolves the principal through the active authentication adapter before authorization. The default adapter uses the host's Laravel session. An explicit resolver can use the host's other trusted identity sources. An absent principal from that resolver starts the usual sign-in flow. A resolver error or malformed principal yields a server error. The panel policy, operation policy and record scope apply independently.

The host can use one user catalog and maintain explicit admin membership. An account can hold both customer and admin access if the host grants them. Account linking and session sharing are separate decisions. Link identities through an explicit mapping of stable IDs. Email and overlapping local IDs are insufficient to establish that mapping.

The personal locale and color mode stores derive their keys from the principal. The default Laravel adapter uses the existing lowercase hex SHA-256 of the original user ID. The `laravel` namespace is reserved for it. Custom adapters use a namespace of up to 128 ASCII bytes and a subject of up to 4096 bytes with a non-whitespace character.

The `p1` preference key encodes the namespace and subject as raw bytes. Each is preceded by its unsigned four-byte big-endian length. Flint hashes the concatenation with SHA-256, encodes the digest with RFC 4648 `base32.StdEncoding` without padding, converts it to lowercase and prepends `p1`. The resulting 54-character key fits the existing 64-character columns. It supports lookup or deletion given the original pair. A namespace alone cannot identify its hashed rows.

## Application operations

`Panel.Records().Read` shares its exact record lookup with the web preview opened
from search. The registered resource supplies its list policy, active-row
scope and relation loaders. The lookup checks the resolved row scopes before
formatting values. Direct reads do not evaluate update, delete or row action
policies. The web adapter still computes its own controls. Neither
`RecordNavigation` nor a browser session is required for direct reads.

Missing identity returns `flint.ErrUnauthenticated`, another application's
context returns `flint.ErrPanelNotRegistered` and an uninstalled resource
returns `flint.ErrOperationUnavailable`. A denied list operation returns
`resource.ErrForbidden`. A malformed ID returns `resource.ErrInvalidQuery`.
An absent, trashed or out-of-scope row returns `resource.ErrNotFound`.

Treat Go callers as trusted host code. `Records().List` can include storage keys
and values intended for different screens. The [MCP module](mcp.md) compiles
separate scalar projections from the registered model bindings. `ext.MCP(panel).Open`
binds a reader to a personal key. For [Remote MCP](remote-mcp.md),
`ext.MCP(panel).OpenRemote` binds one HTTP request to a verified OAuth identity and
the employee's grant. Each call intersects the grant with the running
declarations, checks current access on the writer and applies the model's
row scope. Registering a model alone grants no external access.

Both transports can prepare [proposals](remote-mcp.md#propose-a-change)
under explicit permissions. The encrypted proposal belongs to its original
key or remote grant. Only the granting employee can decide in a panel
session. Approval rechecks access and the proposed values under lock and
commits the change, history, decision and audit in one transaction.

`Panel.Appearance().Read` and `Panel.Appearance().Save` use the same built-in module as the browser. The Go caller supplies an application context carrying an authenticated `Principal`. Panel membership and the configured shared host policy check admission on every call. The appearance module checks the same edit policy for both entry points. The HTTP adapter owns request decoding, statuses and notifications. Go callers receive the result and typed errors.

Project appearance uses a use case with a read and compare-and-swap storage contract. The use case validates input, normalizes the draft, checks the expected revision and decides whether to write. The Laravel adapter performs the database read and conditional update. On conflict the use case returns the latest state, so consumers can review it before resubmitting.

`Panel.Records().ReadForUpdate` and `Panel.Records().Update` use the resource compiled during registration. The host defines record scope with its Laravel model query and checks the selected record with its operation policy. The update use case checks the expected revision, validates the supplied fields, compares them with the stored values and returns whether it wrote a change. If the caller supplies a transaction, its outer commit still controls durability. The Laravel adapter supplies a transaction for the scoped lock, write, re-read and `AfterWrite` hook. The HTTP adapter translates the existing JSON request into the same operation and maps its outcome to the existing web response.

An [independent section](resource-forms.md#save-one-section-at-a-time) uses
the same locked update path. Its signed snapshot binds the verified
principal, panel table prefix, current partition, configured access scope,
resource, record, section, stored values and conditional drivers. After
authorization, the writer compares the snapshot with the locked row
and validates the candidate against
current data. A changed versioned row advances once. The response supplies
fresh section snapshots and a separate digest of the other editable data
so the client can detect stale drafts before a full save. Full saves still
check their own revision or whole-record snapshot. Custom pages can obtain
one section through [`flint.EditSection`](custom-pages.md#save-a-resource-section).

## Schema ownership

One naming policy supplies the physical names used by Flint migrations and repositories. The panel resolves the prefix at registration from `Config.TablePrefix`, the Laravel environment variable `FLINT_TABLE_PREFIX`, or the default `flint_`. Choose the prefix before migrating the database. An explicit schema move is required to change it later. Prefer the standard names for upgrading an existing installation.

## Implementation sequence

1. **Panel identity and configuration.** Resolve the principal once, preserve Laravel-host preferences and support custom identity sources. Centralize Flint table names and provide a runnable starter environment template.
2. **Server module packages.** Place the Go modules under `internal/modules`. Keep the host-facing constructors in the root package. Verify that both embedded clients and an independent Go consumer compile and run.
3. **Independent Flint sign-in.** Install `flint.IndependentAuth(...)` to provision admins without a host `users` record. Bare Laravel routes use an encrypted, host-only cookie scoped to `/admin` and a dedicated database session for identity, CSRF and Inertia flash. The server revokes that session at logout and expires idle sessions after 120 minutes. Installations can still use the host session. An explicit association between account catalogs is a separate integration.
4. **Transport-independent use cases.** Start with project appearance and resource updates. A use case accepts a trusted participant and an operation command. It decides authorization, revision, state change and transaction outcomes. HTTP, RPC and event adapters map requests and results. Host-specific business actions can use the same pattern through the host's own application code.
5. **Roles, permissions and RCU.** Add opt-in cached snapshots for admin membership, roles and effective permissions. Publish a complete generation and use one generation per decision. Apply revocations when each process installs the new generation. Ordinary permission checks use the local snapshot, while management checks the authoritative catalogue. Verify session validity independently and re-evaluate permission for each protected command on a long-lived connection.
