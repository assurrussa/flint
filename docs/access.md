# Panel access

Enable role-based access control with `Config.Access`. It works with the host's Laravel session, a custom identity resolver, or the independent Flint login. Each panel selects its existing login mode. Users gain membership through an explicit grant to their `Principal`. For example, `laravel/42` and `flint-admin/42` identify different participants.

## Enable and run

Install `flint.Access()` in `NewWithModules` to add the Access page to React and Vue. The management API is available through the registered panel with or without the page.

For built-in storage, enable `Access` on the host's panel, run its migrations, then run the host command `flint:access:bootstrap NAMESPACE SUBJECT` with the exact ID of a verified account. Bootstrap grants global `access.manage` and is safe to repeat. When a broadcast bus is configured, it also sends the committed generation to running panels. Provision independent login credentials separately with `flint:admin:create EMAIL`. The namespace for those credentials is `flint-admin`, and the subject is the account's stored ID.

Bind the runtime to the host's server context. After constructing the Laravel app and before serving requests, start the worker as shown below. Defer `StopAccess` after the app's close defer, so Flint joins the worker and closes its subscription before the app closes its database and Redis clients. Use a context canceled on server shutdown. CLI and migration discovery can register the panel without starting the worker. Starting access binds the installation writer for built-in management. Management can use that writer while the first snapshot is loading or after a snapshot expires.

```go
if err := panel.StartAccess(app.Context(ctx)); err != nil {
    return err
}
defer panel.StopAccess()

return app.Serve(ctx, addr)
```

With the built-in source, the loader reads the catalogue and its generation in one transaction on the writer pool. This works with `DB_WRITE_URL` and `DB_READ_HOSTS` configured. The snapshot holds the members, roles and assignments for the panel. Size it for a staff or operator catalogue with hundreds or thousands of participants. Its memory and reload costs grow with the number of memberships, assignments and role permissions.

## Bind permissions to operations

A role groups registered permissions. An assignment gives the role to one principal over the whole panel or in a `ScopeRef{Kind, ID}`. Multiple roles add permissions. Built-in resource keys come from `flint.ResourcePermission` with `resource.List`, `resource.Create`, `resource.Update` and `resource.Delete`. A zero-value scope denotes the whole panel. Project appearance edits require global `appearance.update`. Existing host policies continue to apply.

For a scoped model, supply both `ModelOptions.AccessScopes` and `ModelOptions.AccessScopeQuery`. The first resolves the exact scope of a stored record or validated write candidate and any ancestors verified by the host. Use trusted application data when resolving containment. The second converts the reader's typed grants into a correlated `EXISTS` subquery for the model. For example, it can join an organization grant to a team through the membership table inside the subquery. Flint applies it together with the host's existing `Scope` before count and pagination. A model with neither callback requires a global assignment. The list grant also governs the visibility of individual records. A visible record with a denied edit returns 403, and an out-of-scope record returns 404. Creation checks the target, and a move checks both scopes. A successful write returns only the record ID if the caller lacks read access to the result.

Declare host permissions in `AccessConfig.Permissions`. Assign a global requirement to a custom route through `Route.Permission`. In a Go use case call `panel.CheckAccess(ctx, key, scopes...)` with the Laravel app context and authenticated `Principal`. Bind the scope to the command's actual target. For a key in `AccessConfig.Delegated`, the host policy supplies the authoritative grants, including their scopes. Flint applies them to collections and command targets after verifying panel membership. Apply finer collection restrictions through the model's SQL scope. Delegation errors fail the operation with `ErrAccessUnavailable`.

A WebSocket or event adapter verifies identity and session validity independently. It checks the current permissions before each command or protected delivery. `WatchAccess(ctx)` emits a coalesced local notification on publication. The adapter reads `AccessMembership` from memory for its active principals and closes connections whose membership was revoked, using code 1008 for WebSocket. A revoked individual permission ends its operation or subscription. An unavailable snapshot suspends protected delivery.

## Manage rights and observe propagation

`ReadAccess` reads from the authoritative source and verifies global `access.manage`. `ChangeAccess` requires the generation from that read. Built-in mutations use a separate writer transaction and reject a surrounding Laravel transaction. A conflicting generation returns `ErrAccessConflict` and HTTP 409. The built-in store prevents a change that would leave the catalogue without a global manager.

To use an external catalogue, implement `AccessSource` for full consistent generations. Increase the generation on every committed change. Implement `AccessManager` to enable writes from Flint. Its `Apply` must verify the actor, reject stale generations, preserve a global manager and report the committed generation atomically. The host can call `NotifyAccessChange` after any change it commits outside Flint. The bootstrap CLI applies to the built-in store.

Configure `AccessConfig.RedisConnection` using a named Laravel Redis connection or provide a custom broadcast `AccessBus`. Set a distinct `InstallationID` for each installation sharing Redis. Replicas of an installation use the same ID. Start the local runtime before changing permissions when a broadcast bus is configured. If omitted, the Redis channel uses the Laravel environment and Flint table prefix. Each process subscribes independently and reloads from the source after commit. A successful change means it has committed. Each process applies it when its local snapshot is replaced.

The refresh interval defaults to 30 seconds. `MaxAge=0` keeps using the latest successful snapshot even through a prolonged source outage. A positive `MaxAge` makes ordinary protected requests fail with 503 after expiry until the next successful reload. Startup requires a successful snapshot for ordinary requests. If Redis is down at startup, the worker waits briefly, loads from the source and relies on the timer until subscribing. A restored subscription triggers a reload.

Expose `AccessStatus()` through the host's authenticated operations or health interface. It gives the local generation, snapshot age, last successful reload and sanitized source and bus diagnostics. This interface remains usable while the authorization snapshot is unavailable.
