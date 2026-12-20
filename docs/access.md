# Panel access

For a simple site policy, start with [admitting employees](authorization.md).
Use this guide when administrators need to assign and revoke permissions.

Enable role-based access control with `flint.Access(...)`. It works with the host's Laravel session, a custom identity resolver, or the independent Flint login. Each panel selects its existing login mode. Users gain membership through an explicit grant to their `Principal`. For example, `laravel/42` and `flint-admin/42` identify different participants.

If the host already owns organization membership, see
[show different order fields to managers and accountants](organization-fields.md).
That example keeps the site's existing roles.

## Move an existing site to Access

Keep the site's login, session middleware and user identifiers. When moving
staff admission to `AccessConfig.Policies.Admission`, remove
`Config.Authorize` in the same change. Flint rejects a configuration with
both admission callbacks. If you keep `Config.Authorize` alone alongside
Access, users also need catalogue membership. That mode cannot bootstrap
a manager from an empty catalogue.

The [working host example](../testdata/first-login/host/main.go) uses
the site's verified `users` rows. The test host has two additional boolean
columns, `is_staff` and `can_manage_access`. Ordinary staff can enter the
panel. Only an eligible manager may receive the initial grant. Both checks
read the writer so they work before any Flint assignments exist.

```go
panel := flint.New(flint.Config{LoginURL: "/staff/sign-in"},
    flint.Dashboard(),
    flint.Access(flint.AccessConfig{
        Policies:              &flint.AccessPolicies{Admission: admitStaff},
        VerifyBootstrapTarget: verifyManager,
    }),
)
return panel.Run(bootstrap.Options())
```

`admitStaff` checks the authenticated `req.Principal` on each request.
`verifyManager` checks the candidate named on the command line, including
the namespace, canonical identifier, email verification, staff flag and
management eligibility. It returns `resource.ErrForbidden` for an unknown
or ineligible account and propagates lookup errors. Adapt these functions
to your own directory before running the command.

```sh
go run . migrate
# Use the actual ID of a verified manager in your host.
go run . flint:admin:access:bootstrap laravel 42
go run . serve
```

Open `/admin/access` with that account. Repeating the command for the same
eligible manager preserves the existing grant. A denied target leaves the
catalogue unchanged. For [independent accounts](admin-auth.md#set-up-the-first-administrator),
keep `IndependentAuth`, add `flint.Access()` and migrate. The first
independent owner can already manage the built-in catalogue.

### Assign roles and permissions to panel users

For a panel with [independent login](admin-auth.md), enable the built-in
administrator directory and role assignments together. Keep the existing
authentication options in `login`.

```go
access := flint.Access(flint.AccessConfig{Administrators: true})
panel := flint.New(cfg, flint.Shell(login, access)...)
```

After migrating, sign in as the owner. Create a role in **Access**, give
it the permission for one registered list and assign it to an ordinary
administrator. Sign in as that administrator. Verify the list opens and a
direct write without the corresponding permission is denied. The resource
policy still decides which rows the administrator may see.

<details lang="ru">
<summary>Как включить назначаемые роли и права доступа в админке</summary>

При входе через сайт подключите модуль `flint.Access` к существующей
панели. Перенесите проверку допуска из `cfg.Authorize` в `admitStaff`.
Функция `verifyManager` проверяет по данным сайта, кому можно выдать
право управления ролями `access.manage`.

```go
// Роли и права доступа для сотрудников сайта
modules = append(modules, flint.Access(flint.AccessConfig{
    Policies:              &flint.AccessPolicies{Admission: admitStaff},
    VerifyBootstrapTarget: verifyManager,
}))
panel := flint.New(cfg, modules...)
```

Выполните `go run . migrate`. Для первого руководителя выполните
`go run . flint:admin:access:bootstrap laravel 42`, заменив `42` на
идентификатор проверенного сотрудника. При отдельном входе через Flint
достаточно подключить `flint.Access()` и выполнить миграции. Первый
владелец уже может управлять ролями.

1. В разделе **Доступ → Роли** создайте роль «Читатель» с правом
   `posts.view`, которое зарегистрировал [модуль постов](authorization.md#let-administrators-assign-roles).
2. Найдите сотрудника на вкладке **Участники**. В **Назначениях**
   выдайте ему роль для всей панели.
3. Войдите под его учётной записью. Список откроется, а прямой запрос
   формы создания поста вернёт 403. Приложение определяет, какие
   записи читатель увидит в списке.

</details>

## Enable and run

Install `flint.Access(accessCfg)` in `flint.New` to add the Access page to React and Vue (or set `AccessConfig.Headless: true` for the API without the page). The management API is available through the registered panel with or without the page.

With built-in storage, `flint:admin:access:bootstrap NAMESPACE SUBJECT`
grants global `access.manage` to an eligible principal. If a broadcast bus
is configured, it sends the committed generation to running panels.

- Host identities and custom admission policies require a read-only
  `AccessConfig.VerifyBootstrapTarget` check against the authoritative
  directory. An older integration that supplied only a namespace and ID
  must add this check before the command can succeed.
- With the default membership gate, bootstrap can restore rights only for
  an existing catalogue member. For an empty host catalogue, use the
  [host policy and verifier above](#move-an-existing-site-to-access).
- For independent login, use `flint-admin` and the stored account ID. The
  account must already exist, remain active and have panel membership.
  Provision credentials separately with `flint:admin:create EMAIL`.

`panel.Run(bootstrap.Options())` and
[`panel.RunServerRuntime`](modules.md#optional-server-services) manage the
Access worker automatically. Use the following code only when the host
starts each service individually. Start the worker after
constructing the Laravel app and before serving requests. Use a context
canceled on shutdown. Defer `StopAccess` after the app's close defer so
Flint closes its subscription before the database and Redis clients close.
CLI and migration discovery can register the panel without starting the
worker.

```go
if err := panel.StartAccess(app.Context(ctx)); err != nil {
    return err
}
defer panel.StopAccess()
if err := panel.WaitAccessReady(ctx); err != nil {
    return err
}

return app.Serve(ctx, addr)
```

Starting Access binds the installation writer for built-in management.
By default the panel and independent sign-in wait for the first successful
publication. The loader retries temporary failures. The Access page and
catalogue operations always wait for that publication.

For a host that serves operational routes during startup, start the worker and serve immediately. Keep liveness tied to process health. In the host's readiness handler return 503 when `panel.AccessReady()` is false or another required component is unavailable. Return success once all checks pass. Keep the readiness handler outside `/admin`. A waiting caller can use its own deadline without stopping the loader. [Kubernetes readiness probes](https://kubernetes.io/docs/concepts/workloads/pods/probes/#readiness-probe)

With the built-in source, the loader reads the catalogue and its generation in one transaction on the writer pool. This works with `DB_WRITE_URL` and `DB_READ_HOSTS` configured. The snapshot holds the members, roles and assignments for the panel. Size it for a staff or operator catalogue with hundreds or thousands of participants. Its memory and reload costs grow with the number of memberships, assignments and role permissions.

## Bind permissions to operations

A role groups registered permissions. An assignment gives the role to one principal over the whole panel or in a `ScopeRef{Kind, ID}`. Multiple roles add permissions. Built-in resource keys come from `flint.ResourcePermission` with `resource.List`, `resource.Create`, `resource.Update` and `resource.Delete`. A zero-value scope denotes the whole panel. Project appearance edits require global `appearance.update`. Existing host policies continue to apply.

A [record action](resource-actions.md) can add a role permission with
`.Permission("orders.cancel")`. Flint registers the key automatically when
the resource is installed. This requires `AccessConfig`. The actor still
needs the resource's list and update permissions and must pass the Go policy
on each record. Role preview suppresses all mutations.

An enabled [collection export](resource-export.md) registers
`flint.ResourcePermission(key, resource.Export)`. The user needs both list
and export access in the requested scope. A read-only operator may hold
both without receiving update access. Role preview disables downloads.

An enabled [import](resource-import.md) registers
`flint.ResourcePermission(key, resource.Import)`. In the starter, grant
`resource.demo-products.list`, `resource.demo-products.import` and
`resource.demo-sellers.list`. Each row also needs the corresponding
`resource.demo-products.create` or `resource.demo-products.update` permission.
The same grants apply to preview and confirmation. Flint rechecks current
access on apply and before returning a saved report on retry. A signed
confirmation cannot grant access. The host enables writes separately with
`AllowApply()`. Role preview hides **Import** and blocks both endpoints.

For a scoped model, supply both `ModelOptions.AccessScopes` and `ModelOptions.AccessScopeQuery`. The first resolves the exact scope of a stored record or validated write candidate and any ancestors verified by the host. Use trusted application data when resolving containment. The second converts the reader's typed grants into a correlated `EXISTS` subquery for the model. For example, it can join an organization grant to a team through the membership table inside the subquery. Flint applies it together with the host's existing `Scope` before count and pagination. A model with neither callback requires a global assignment. The list grant also governs the visibility of individual records. A visible record with a denied edit returns 403, and an out-of-scope record returns 404. Creation checks the target, and a move checks both scopes. A successful write returns only the record ID if the caller lacks read access to the result.

Declare host permissions in `AccessConfig.Permissions`. Assign a global requirement to a custom route through `Route.Permission`. In a Go use case call `panel.CheckAccess(ctx, key, scopes...)` with the Laravel app context and authenticated `Principal`. Bind the scope to the command's actual target. For a key in `AccessConfig.Delegated`, the host policy supplies the authoritative grants, including their scopes. Flint applies them to collections and command targets after verifying panel membership. Apply finer collection restrictions through the model's SQL scope. Delegation errors fail the operation with `ErrAccessUnavailable`.

A WebSocket or event adapter verifies identity and session validity independently. Call `EvaluateAccess` for a protected operation to get the decision and its source observation. A revoked right ends delivery for the affected subscription. An unavailable decision suspends protected delivery. The adapter can close the underlying connection if its own session policy requires it. See the [optional WebSocket integration](../realtime/README.md).

### Replace panel admission or business policy

Set `AccessConfig.Policies.Admission` to make the host policy decide whether a verified account enters the panel. A host with `Config.Authorize` may migrate it to `Admission`. With no replacement, Flint checks panel membership and runs any configured admission policy.

For a business permission, `Policies.ByPermission` takes precedence over `Policies.Default`. A key explicitly assigned to legacy `Delegated` retains its existing membership and grant behavior. Other keys without a host decision use the local snapshot. Given an applicable replacement, Flint uses its decision directly. A denial never falls through to the snapshot or another policy. The application's existing route and model authorization callbacks and model query scopes still apply where configured. Management retains its authoritative check for global `access.manage`.

The callback receives the verified participant, permission, intent and trusted scopes in `AccessRequest`. `Socket` describes a verified socket and, for delivery, the event under consideration. `SnapshotView` describes one immutable generation. Its `Member`, `Allows` and `Grants` methods return `ErrAccessUnavailable` when the request has no usable snapshot. A policy can use the snapshot, consult its own source, or combine both. Return `AccessDeny`, `AccessAll` or `AccessScopes`. A zero result or empty set of scopes grants nothing. Only explicit `AccessAll` grants the whole panel. For `AccessQueryGrants`, return the scopes the model can use to constrain its SQL query before count and pagination.

`Policies.AllowColdStart` requires explicit admission and business policies. It lets independent sign-in and autonomous policy paths run during initialization. Any operation that calls for snapshot rights still needs a usable snapshot. An autonomous policy can use its own ready source even when the snapshot has expired. `AccessReady()` remains the readiness of the snapshot.

For renewable delivery authorization, a typed host decision supplies `ObservedAt` from the start of its authoritative read. `ValidUntil` can shorten the authorization. Flint uses the oldest observation of the conditions that approved the operation and applies any applicable snapshot expiry. Legacy callbacks do not establish freshness for a renewable socket lease. Callbacks may return ordinary grants without timing metadata for use with HTTP and Go operations.

### Share one employee lookup per HTTP request

When an existing staff directory decides who can enter the panel and read
reports, wrap its lookup once with [`laravel.OnceFor`](https://github.com/laravel/go-framework/blob/v0.4.0/docs/context.md#keyed-values).
Pass the same wrapped function to `Policies.Admission` and the
`Policies.ByPermission["reports.view"]` callback. Use the verified
`flint.Principal` as the key so identical subjects in different namespaces
stay separate. Each policy evaluates its own rule against the employee record.
Other permissions keep their existing policies.

Laravel shares the lookup result and any directory error within the request.
Return errors to Flint and deny missing or inactive employees. The next HTTP
request reads the directory again, so a revoked grant takes effect then.
Use the scoped context supplied by Laravel. Background work derived from that
context can share its values. The example denies socket access because renewable
leases require their own freshness checks.

Run the [staff directory example](../access_external_example_test.go) with
`go test . -run '^ExampleAccessPolicies_externalStaff$' -count=1`.

### Use Laravel Go policies

Use `flint.AuthorizeModel(policy)` when each call has the matching Laravel
guard. A missing guard or a different user type denies access. Direct Go
code can attach an already verified user with `auth.WithUser`. Setting a
Flint principal alone does not create a Laravel guard.

For one [Laravel Go policy](https://laravel.com/go/docs/authorization)
shared by HTTP, direct Go and queue workers, give Flint a typed lookup.
Here the host directory checks current membership and account status.

```go
resolveStaff := func(ctx context.Context, p flint.Principal) (*Staff, error) {
    if p.Namespace != "staff" {
        return nil, resource.ErrForbidden
    }
    return directory.ActiveStaff(ctx, p.Subject)
}
policy := flint.ModelPolicy[Staff, Report]{
    List:   policies.ViewReports,
    Export: policies.ExportReports,
    Update: policies.UpdateReport,
}
opts.Authorize = flint.AuthorizeModelFor(policy, resolveStaff)
```

| Entry point | Source of the verified principal |
| --- | --- |
| HTTP | Flint resolves the authenticated principal for the request. |
| Direct Go | The trusted caller supplies `flint.WithPrincipal(ctx, principal)` after authentication. |
| Background operation | The worker restores the queued owner and any configured operation scope. It has no browser session. |

The lookup runs on each configured policy check. Resolve the exact namespace
and subject together, including any mapping for independent Flint accounts.
Avoid carrying a cached actor across jobs. A revoked account must fail even
if the work was queued while it was active. A missing principal, missing
user or unconfigured ability denies access. The explicit adapter never falls
back to a user in the Laravel guard.

Both model adapters call `auth.AuthorizeFor` and preserve hidden denials
(`auth.DenyAsNotFound()` maps to `resource.ErrNotFound`). Other policy denials
map to `resource.ErrForbidden`. Return directory and infrastructure errors to
Flint so callers can distinguish an outage from a denial. The adapter does
not replace panel admission, resource scopes or per-operation checks.

Run the HTTP, direct Go and queue example with
`go test . -run '^TestAuthorizeModelForHTTPGoAndWorker$' -count=1`.

A host that already uses an ACL can return permitted scopes for selected keys through `AccessConfig.Delegated`. A normal denial returns an empty scope set. To own the whole membership and role catalogue, provide an `AccessSource` that maps the host's data into Flint snapshots. Each installation defines its identity and permission mappings explicitly.

### Measure list policies

Build the lookup once when composing the panel. Memoize a directory read
only when every check in that request can use the same result. For example,
an HTTP-only list can share an actor while each ability checks its own row.

```go
lookup := laravel.OnceFor(resolveStaff)
opts.Authorize = flint.AuthorizeModelFor(policy, lookup)
```

Here `resolveStaff` is the function above, keyed by the full `flint.Principal`.
If membership also depends on a tenant, use a comparable key containing both
the principal and trusted tenant. Use a scoped Laravel context. A background
task derived from the request can inherit its cached values. Use a fresh
lookup for a write or worker that must observe a later revocation.

Run `go test . -run '^TestListPolicyProfile$' -v -count=1` to reproduce the
[SQLite profile](../access_profile_test.go). It measures warmed HTTP requests
with two roles, an organization and team hierarchy, a SQL scope and an eager
loaded owner. Each visible record still receives separate update and delete
checks. A withdrawn directory entry removes edit links and prevents opening
the editor on the next request.

The fixture compares a list without a directory lookup, a directory read
on each row decision, and a shared read keyed by principal. The first three
SQL statements count records, fetch the page and eager load its owners.

| Rows | SQL without lookup | SQL per-check lookup | SQL with OnceFor | Row decisions | Scope resolutions |
| ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | 3 | 5 | 4 | 2 | 2 |
| 25 | 3 | 53 | 4 | 50 | 50 |
| 100 | 3 | 203 | 4 | 200 | 200 |

Each scope resolution builds a team and its parent organization from the
row, without extra SQL. Measure this step separately if the host needs a
directory query for ancestors. These counts describe this fixture only.

## Manage rights and observe propagation

`ReadAccess` reads from the authoritative source and verifies global `access.manage`. `ChangeAccess` requires the generation from that read. Built-in mutations use a separate writer transaction and reject a surrounding Laravel transaction. A conflicting generation returns `ErrAccessConflict` and HTTP 409. The built-in store prevents a change that would leave the catalogue without a global manager.

Once `flint.Access` is installed, use `CreateRole` and `AssignRole` to manage
roles from Go. Both take an expected generation. Use the committed
generation returned by a successful write for the next one.
Here `ctx` carries the verified manager, `operator` is an existing member, and
`reports.view` is a registered permission:

```go
catalogue, err := panel.ReadAccess(ctx)
if err != nil {
    return err
}
generation, err := panel.CreateRole(ctx, catalogue.Generation, flint.AccessRole{
    ID: "report-reader", Name: "Report reader", Permissions: []string{"reports.view"},
})
if err != nil {
    return err
}
_, err = panel.AssignRole(ctx, generation, flint.AccessAssignment{
    Principal: operator, RoleID: "report-reader",
    Scope: flint.ScopeRef{Kind: "store", ID: "42"},
})
return err
```

The same authorization, scope, conflict, and publication rules apply. For other
catalogue operations, use `ChangeAccess` directly. No HTTP endpoint is added.

The **Create role** form sends `AccessCreateRole` (`create_role`). If the ID is already in use at the submitted generation, the store returns `ErrAccessRoleExists` (HTTP 409, `access_role_exists`); the existing role, its assignments and the generation remain unchanged. Edit the existing role explicitly or choose a different ID. The **Edit role** form uses the existing `AccessPutRole` (`put_role`) upsert.

If a module is disabled or a permission is no longer registered, its previously saved grants remain on their roles but do not grant access, including through `SnapshotView`. These grants resume if the same key is registered again. An ordinary edit preserves them. To permanently revoke one while it is inactive, select it under **Inactive permissions** and save. From Go use `AccessChange.RemoveDormantPermissions` (JSON `removeDormantPermissions`) on `AccessPutRole`. Each listed key must already be inactive on that role and must not also appear in the submitted permission list. A put may carry a previously stored inactive key for that same role, but neither creation nor editing can add an unregistered key. Omitting a registered permission still removes it as before.

**Access** separates three actions: define permissions under **Roles**, admit existing accounts under **Members**, and assign a role to an admitted member under **Assignments**. Members lists admitted identities and their assigned roles with scope; it is not a list of every registered local account. The tabs can be linked with `#tab-roles`, `#tab-members` and `#tab-assignments` on the Access URL. The **Owner** badge reflects an existing system-superuser designation, not an ordinary role assignment. Removing membership revokes panel access and its assignments without deleting the account; deleting a role removes all assignments of that role. Revoking an assignment affects only that member, role and scope.

For independent Flint authentication, pass `flint.Access(flint.AccessConfig{Administrators: true})` to add the **Administrators** directory and group it with **Roles**. It requires global `access.manage`, also checks the authoritative catalogue on direct requests, and lists the local Flint accounts, including accounts without membership. It does not query Laravel users or an external SSO directory. The original Access route and API are unchanged.

With the built-in access store and a current SDK, a local owner can **Move to trash** an ordinary account and **Restore** it from the **Deleted** filter. No current owner can be moved to trash, even if there are several owners. Remove the target’s ownership explicitly first. The action leaves the email reserved and ordinary roles untouched; trash is not removal from the **Members** catalogue. The server fences password, linked SSO, browser sessions and realtime access while trashed. Restoring an account requires a fresh sign-in; previous sessions do not revive. There is no physical delete action. Non-owner managers, external access sources and older SDKs retain a read-only live directory.

On **Access → Roles**, choose **Create role** or **Edit**. Permissions are grouped by resource or key prefix. Each group shows how many rights are selected: a dash in its checkbox means partially selected. Toggle a group to select or clear it, or change individual actions. The exact permission key is shown under each action. Search filters the display, not the selection; a group with hidden matches cannot be changed in bulk. Saving a role defines permissions but does not give them to anyone.

Under **Assignments**, select the member, role, and an explicit scope. **Entire panel** is panel-wide. **One application scope** requires both the kind and the ID. For example, use `project / 42` only if the host actually resolves that type and ID and uses it when authorizing its operations. Flint has no built-in project directory: suggestions come from existing assignments, not from a host project catalogue. These controls are the same in React and Vue.

To use an external catalogue, implement `AccessSource` for full consistent generations. Include stored inactive permission keys in its snapshots. Increase the generation on every committed change. Implement `AccessManager` to enable writes from Flint. Its `Apply` must verify the actor, reject stale generations, preserve a global manager and report the committed generation atomically. Implement `AccessCreateRole` as insert-only in that same transaction; do not map it to the existing upsert. For `AccessPutRole`, Flint reconciles inactive keys against the authoritative snapshot at the expected generation before calling `Apply`; the manager receives the complete replacement role. The generation check in `Apply` prevents stale edits from restoring grants removed by another writer. The host can call `NotifyAccessChange` after any change it commits outside Flint. The bootstrap CLI applies to the built-in store.

Configure `AccessConfig.RedisConnection` using a named Laravel Redis connection or provide a custom broadcast `AccessBus`. Set a distinct `InstallationID` for each installation sharing Redis. Replicas of an installation use the same ID. Start the local runtime before changing permissions when a broadcast bus is configured. If omitted, the Redis channel uses the Laravel environment and Flint table prefix. Each process subscribes independently and reloads from the source after commit. A successful change means it has committed. Each process applies it when its local snapshot is replaced.

The refresh interval defaults to 30 seconds. `MaxAge=0` keeps using the latest successful snapshot through a prolonged source outage. A positive `MaxAge` starts at the beginning of the successful source read. Operations that need the snapshot return 503 after expiry until the next successful reload. Access management can still use the authoritative source for recovery. If Redis is down at startup, the worker waits briefly, loads from the source and relies on the timer until subscribing. A restored subscription triggers a reload.

Expose `AccessStatus()` through the host's authenticated operations or health interface. It gives the local generation, snapshot observation, last successful reload and sanitized source and bus diagnostics. This interface remains usable while the authorization snapshot is unavailable. `WatchAccessChanges(ctx)` observes applied generations. It reports participant changes when they can be attributed safely. A changed role, a generation gap or an ambiguous update requests a full recheck.

### Choose a refresh policy for several replicas

For a staff panel that can tolerate up to two minutes without a successful
catalogue read, start with this configuration. Import `time` and use the
same installation ID on each replica of this installation. Give staging its
own ID. Use a connection name from the host's Laravel Redis configuration.

```go
access := flint.Access(flint.AccessConfig{
    RefreshInterval: 30 * time.Second,
    MaxAge:          2 * time.Minute,
    RedisConnection: "default",
    InstallationID:  "shop-production",
})
```

Redis notifies other replicas of a change. The periodic read also covers a
missed notification. Choose `MaxAge` from the longest period your business
can accept decisions based on stale permissions. Leave room for a full
refresh and a retry. If no stale decisions are acceptable, check critical
operations against the authoritative host service at execution time.

Monitor the age of each replica's last good read and an expired snapshot's
503 responses. Rehearse an outage and recovery using the steps below.
An in-flight request keeps the decision it already acquired.

### Verify a revocation across replicas

Keep the generation returned by `ChangeAccess`. For each web process, check
`AccessStatus().Available` and wait for its `Generation` to reach or exceed
the committed generation. `AccessReady()` alone can still describe an older
usable snapshot. Each ordinary HTTP or direct Go resource decision keeps
the snapshot it started with. A second replica can therefore still show
an edit link and accept an edit while its refresh is pending.

When restoring a queued import, Flint reads the access source again.
With the built-in store this reads the panel's primary database, even if
the worker also serves HTTP with an older snapshot. Revoking import before
the worker starts prevents that write. A later revocation cannot undo an
already committed business transaction.

| What failed | What to expect |
| --- | --- |
| Broadcast delivery | Check `BusConnected`, `BusLastError` and `PublishError`. Periodic reloads still work while the source is reachable. |
| Access source only | `LastError` reports a refresh failure. An authoritative management read fails immediately. Ordinary checks can use the last snapshot within its configured lifetime. |
| Snapshot expired | With positive `MaxAge`, checks that require the snapshot return HTTP 503 and Go returns `ErrAccessUnavailable`. Once a new snapshot confirms a revoked permission, a protected operation returns HTTP 403 and `resource.ErrForbidden`. |

An access-source or bus outage does not invalidate a healthy independent
Flint session. After recovery, the same session can use the remaining
permissions. This assumes the account and session store remain reachable
and the session has not expired.

Run `go test . -run '^TestAccessReplica' -count=1` to exercise two panel
instances with a shared SQLite access catalogue, a separate business
database and controlled notification delivery. The tests also cover an
[export grant revoked while the list is open](background-operations.md#revoke-export-access-with-an-open-list).
The outage test uses a switchable access source and a real independent browser session.

## Observe administrator trash and restore

Register typed handlers in the host's Laravel `Options.Listeners`, for example
`laravel.Listen(func(ctx context.Context, e flint.AdministratorTrashed) error { ... })`
and a separate handler for `flint.AdministratorRestored`. Both events carry
only the local `AdministratorID` and `ActorID`. Flint dispatches them after
the built-in directory commits a successful state change, never for a denied
or stale request. This is separate from Laravel model observers and does not
observe direct database edits.

If a listener returns an error, Laravel reports it and the account change
remains successful. Dispatch is synchronous and not durable: there is no
persisted event or retry between the commit and the listener. Route optional
side effects through the host's own listeners rather than relying on these
events for a security control or guaranteed audit delivery.

## Optional role preview

Install `flint.RolePreview()` alongside your RBAC configuration and a profile module
to add **Role preview** to the account menu. The full starter enables it when
`FLINT_INDEPENDENT_AUTH=true` and `FLINT_ACCESS=true`, unless
`FLINT_ROLE_PREVIEW=false` is explicitly set.
The new global permission is `flint.AccessPreview` (`access.preview`); independent
owners have it automatically under Flint's built-in policy. Assign it explicitly
to other roles when needed. It does not grant `access.manage`. On each request
the module uses the one generation already bound by the normal RCU access
decision. Preview reads do not reload access from the database or Redis.
Revocation takes effect when the new generation is published, subject to the
installation’s normal RCU refresh and expiry policy.

Select an existing role to open the actual Flint pages in a separate read-only
URL namespace. The normal server-side navigation and Inertia components are
reused. The selected role narrows the signed-in viewer's verified permissions and
record scopes; it cannot broaden them, replace the session, or simulate a
specific member's personal policies or assignment scopes. Permissions delegated
to a host policy are not simulated. Write routes are not installed in this view.

The module supplies only a permission ceiling to the existing `Check` and
`Grants` methods. The same backend route, navigation and element callbacks
run in both modes through the ordinary route registry; there is no separate browser rule engine. The Access extension owns route selection and the exit notice. CRUD and other modules receive ordinary action capabilities and do not inspect preview state. Without the module
there is no read-only mount and no permission ceiling. A module can build an
element's props with `panel.CheckAccess(r.Context(), "reports.export") == nil`
in either mode. Use `Grants` through the existing resource layer when the
operation needs record scopes. The preview does not invent a second callback
or a second cache.

The built-in CRUD, access and supported settings routes opt into this mode.
A host can opt in a side-effect-free GET with `Route.ReadOnlyView`. The
original feature gate, permission and host policy still apply. Check that
all callbacks are safe for reads and never redirect to a mutation.
The host must not mount routes under Flint's preview URL namespace.

Mark each side-effect-free module or route middleware with
`flint.AllowInPreview(guard)` to run it in both modes. Middleware runs in
module order followed by route order, under the narrowed decision. If any
middleware is unmarked, preview omits the route from navigation and returns
404 on direct requests. A restricted home displays a denial and the exit
link. Unmarked middleware still runs normally outside preview.

Custom components must use the URLs returned in page props, not hard-coded
links to the live panel. `Module.ShareReadOnly` is a separate opt-in for read-only shared
props. Personal account pages, host security links and unmarked custom GETs
remain outside preview. The banner offers only **Exit preview**, even if the role
has no visible destinations. Exit returns to the original panel page when safe,
or to panel home. To select another role, exit first and open the picker again.
Preview forms use the ordinary page contracts. The backend omits write action URLs.

In a custom handler or share hook, authorize the action and call
`flint.PanelMutationURL(r, "/reports")` to build its URL. An empty result
means the request cannot mutate. Render the control only when the URL is
present and enforce authorization in the mutation handler.

Use `layoutNotice.linkUrl` for the exit target.

<details lang="ru">
<summary>Как посмотреть админку с правами роли</summary>

Установите `flint.RolePreview()` и выдайте право `flint.AccessPreview` тем, кто проверяет
роли. Просмотр сужает права текущего сотрудника. Откройте разрешённую страницу, проверьте
отказ в записи по прямой ссылке и выйдите из режима просмотра.

</details>
