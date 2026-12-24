# Realtime updates (WebSocket)

The optional `github.com/assurrussa/flint/realtime` package protects Pusher
private and presence channels with Flint permissions over `gowebsocket`, while
enforcing session expiry and a bounded RCU revocation window.

## Connect an application

```go
rt, err := realtime.New(realtime.Config{
    Panel:              panel,
    AppID:              "shop",
    MaxRevocationDelay: realtime.DefaultMaxRevocationDelay,
    AppContext:         app.Context,
    Identity:           panel.Auth().RealtimeIdentity,
    ReadSession:        panel.Auth().ReadRealtimeSession,
    Channel:            resolveChannelAccess,
    RegisterBinding:    registerSocketBinding,
    NotifyInvalidation: notifySocketInvalidation,
})
```

Register matching Laravel channel patterns with `Module.RegisterPrivate` or
`Module.RegisterPresence` and run `Module.Run(ctx)` in each replica after the
panel's access runtime has started. In a multi-replica deployment, set
`RedisConnection` on `access.Config` so role changes and administrator bans
propagate between replicas, and watch `panel.Access().WatchChanges(ctx)` to
invalidate affected sockets by `PrincipalKey`.

For full gateway wiring (standalone vs. embedded `gowebsocket`), Echo reload
semantics, and the integration test command, see
[realtime/README.md](../realtime/README.md) and [Access](access.md).

## Security and edge-case guarantees

- **Independent session verification:** For independent login mode, use
  `panel.Auth().SessionMiddleware`, `panel.Auth().RealtimeIdentity`, and
  `panel.Auth().ReadRealtimeSession`. The session is verified on connect and on
  every lease renewal; a browser can never supply a principal or session
  reference directly.
- **Bounded revocation window (RCU):** `realtime.New` checks that
  `MaxRevocationDelay` (default 60 seconds via
  `realtime.DefaultMaxRevocationDelay`) and `RenewalReserve` fit the configured
  snapshot refresh interval and read timeout through
  `panel.Access().ValidateRevocationDelay`. A temporarily unavailable source
  cannot renew a lease.
- **Per-event delivery checks (`SocketDeliver`):** Set
  `ChannelAccess.CheckEvent` when policy checks depend on the event name or
  payload. Before delivering to a socket, the adapter calls
  `panel.Access().Evaluate` with the socket context and event name so revoked
  permissions or moved scopes do not leak events.
- **Lease-only mode:** Set `realtime.Config.DisableInvalidationSignals` to
  `true` to rely solely on lease renewal and expiry without `NotifyInvalidation`
  or `Module.Run(ctx)`.
- **Authoritative state:** Treat WebSocket events as invalidation signals and
  reload protected state from the application HTTP API after each subscription
  or reconnect. Clear protected state on HTTP 401/403 or session change.
