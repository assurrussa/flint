# Flint architecture

Flint is a Laravel Go package that adds an admin panel to a host application. An application can expose a model with `flint.Model` or register its own business action through `flint.Module`. The host owns its users, business models, record scope and business policies.

## Package boundaries

The root `flint` package exposes panel constructors, module descriptors and resource registration. It assembles the panel and registers routes, migrations and assets with Laravel Go. `internal/modules` contains the built-in Go modules. Their shared web contract in `internal/panelweb` uses Laravel Go and Inertia. The identity contract in `internal/panel` uses the Go standard library. React and Vue consume the same panel protocol through the existing UI packages.

Built-in modules use the shared web contract. Modules that need the current principal also import the identity package. Hosts can use `flint.NewWithModules` with both built-in constructors and their own `flint.Module` values. The public `flint/crud` package supplies typed model filters.

## Communications ownership

The host uses Laravel Go's own Mail, Notifications and Queue APIs to send application messages. Installing the panel does not register mailers or notification channels, choose recipient routes or replace a queue connection. An optional integration package can register a typed Laravel notification channel; the host selects it per notification. NotifyHub is one such connector and is not a public starter dependency at runtime. The Go module currently also uses the public GoNotify template renderer for Flint security email; that code dependency is not a connection to NotifyHub.

The separate admin sign-in may use Flint's confidential, revocable security outbox when enabled and configured with a delivery sender. This protects the lifetime and handoff of login and recovery messages. It is not the queue for the host's business notifications.

## Identity, sessions and permissions

The [access guide](access.md) describes how to install and operate role-based access. `internal/rbac` holds the transport-independent model. The SQL store reads consistent generations from primary, and a separate RCU runtime publishes one immutable generation at a time. Web and direct operations use the same admission and record policies. Host transports own authentication and connection lifecycle.

A panel principal is a stable pair of namespace and subject. A web request resolves the principal through the active authentication adapter before authorization. The default adapter uses the host's Laravel session. An explicit resolver can use the host's other trusted identity sources. An absent principal from that resolver starts the usual sign-in flow. A resolver error or malformed principal yields a server error. The panel policy, operation policy and record scope apply independently.

The host can use one user catalog and maintain explicit admin membership. An account can hold both customer and admin access if the host grants them. Account linking and session sharing are separate decisions. Link identities through an explicit mapping of stable IDs. Email and overlapping local IDs are insufficient to establish that mapping.

The personal locale and color mode stores derive their keys from the principal. The default Laravel adapter uses the existing lowercase hex SHA-256 of the original user ID. The `laravel` namespace is reserved for it. Custom adapters use a namespace of up to 128 ASCII bytes and a subject of up to 4096 bytes with a non-whitespace character.

The `p1` preference key encodes the namespace and subject as raw bytes. Each is preceded by its unsigned four-byte big-endian length. Flint hashes the concatenation with SHA-256, encodes the digest with RFC 4648 `base32.StdEncoding` without padding, converts it to lowercase and prepends `p1`. The resulting 54-character key fits the existing 64-character columns. It supports lookup or deletion given the original pair. A namespace alone cannot identify its hashed rows.

## Application operations

`Panel.ReadProjectAppearance` and `Panel.SaveProjectAppearance` use the same built-in module as the browser. The Go caller supplies an application context carrying an authenticated `Principal`. Panel membership and the configured shared host policy check admission on every call. The appearance module checks the same edit policy for both entry points. The HTTP adapter owns request decoding, statuses and notifications. Go callers receive the result and typed errors.

Project appearance uses a use case with a read and compare-and-swap storage contract. The use case validates input, normalizes the draft, checks the expected revision and decides whether to write. The Laravel adapter performs the database read and conditional update. On conflict the use case returns the latest state, so consumers can review it before resubmitting.

`Panel.ReadRecordForUpdate` and `Panel.UpdateRecord` use the resource compiled during registration. The host defines record scope with its Laravel model query and checks the selected record with its operation policy. The update use case checks the expected revision, validates the supplied fields, compares them with the stored values and returns whether it wrote a change. If the caller supplies a transaction, its outer commit still controls durability. The Laravel adapter supplies a transaction for the scoped lock, write, re-read and `AfterWrite` hook. The HTTP adapter translates the existing JSON request into the same operation and maps its outcome to the existing web response.

## Schema ownership

One naming policy supplies the physical names used by Flint migrations and repositories. The panel resolves the prefix at registration from `Config.TablePrefix`, the Laravel environment variable `FLINT_TABLE_PREFIX`, or the default `flint_`. Choose the prefix before migrating the database. An explicit schema move is required to change it later. Prefer the standard names for upgrading an existing installation.

## Implementation sequence

1. **Panel identity and configuration.** Resolve the principal once, preserve Laravel-host preferences and support custom identity sources. Centralize Flint table names and provide a runnable starter environment template.
2. **Server module packages.** Place the Go modules under `internal/modules`. Keep the host-facing constructors in the root package. Verify that both embedded clients and an independent Go consumer compile and run.
3. **Independent Flint sign-in.** Enable `Config.IndependentAuth` to provision admins without a host `users` record. Bare Laravel routes use an encrypted, host-only cookie scoped to `/admin` and a dedicated database session for identity, CSRF and Inertia flash. The server revokes that session at logout and expires idle sessions after 120 minutes. Installations can still use the host session. An explicit association between account catalogs is a separate integration.
4. **Transport-independent use cases.** Start with project appearance and resource updates. A use case accepts a trusted participant and an operation command. It decides authorization, revision, state change and transaction outcomes. HTTP, RPC and event adapters map requests and results. Host-specific business actions can use the same pattern through the host's own application code.
5. **Roles, permissions and RCU.** Add opt-in cached snapshots for admin membership, roles and effective permissions. Publish a complete generation and use one generation per decision. Apply revocations when each process installs the new generation. Ordinary permission checks use the local snapshot, while management checks the authoritative catalogue. Verify session validity independently and re-evaluate permission for each protected command on a long-lived connection.
