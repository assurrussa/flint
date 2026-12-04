# Flint WebSocket integration

Use this optional package when Flint permissions protect a Pusher private or presence channel. Configure Laravel and Echo for Reverb and point them at a compatible `gowebsocket` server. Keep an independent service credential in each direction when running it as a separate process.

## Connect an application

1. Set `realtime.Config.AppID` to the Pusher app ID. Implement `Identity` using the browser route's authenticated session. Return a revocable session reference that all application replicas can resolve. A browser must never be able to supply the principal or session reference directly. For personal channels verify that the requested channel belongs to the authenticated recipient.
2. Implement `ReadSession` against the application's session source. It returns `resource.ErrForbidden` when a session is gone. Record `ObservedAt` just before an authoritative read, or retain that time from a recent cached observation. Set `ExpiresAt` if the source supplies an earlier expiry. Set `AppContext` to the application's `Context` method.
3. Map each protected channel to its permission and trusted scope in `Channel`. Register corresponding Laravel channel patterns with `Module.RegisterPrivate` or `Module.RegisterPresence`. Keep Laravel's authentication and CSRF middleware on the browser route. Return only information intended for other channel members in `Identity.PresenceInfo`.
4. With a standalone gateway, use `NewControlClient` for bindings and mount `AuthorizationHandler` on an internal listener. Use a separate token for the listener and pass its origin and token in the gateway's application configuration. With an embedded gateway, call its `Register` method directly and map its authorization batch to `Module.Authorize`. Both gateway modes expose an `Invalidate` method for sending signals. The [integration fixture](../examples/starter/web/testdata/realtime/integration_test.go) shows both setups.
5. By default, configure `NotifyInvalidation` and run `Module.Run(ctx)` in each app replica after the panel's access runtime has started. After a logout commits, call `RevokeSession` for prompt invalidation.

Set `realtime.Config.DisableInvalidationSignals` to `true` to use lease renewal and expiry alone in either gateway mode. Omit `NotifyInvalidation` and the `Module.Run(ctx)` worker. If shared lifecycle wiring still calls `Run` or `RevokeSession`, those calls return without sending a signal. Keep the panel's access runtime, subscription binding, and shared session lookup active. Role changes and logout take effect for existing subscriptions within the configured `MaxRevocationDelay`, subject to the freshness of the authoritative access and session reads.

## Decide what a lease can authorize

For ordinary channels, one answer permits delivery of events on that channel until the observed state expires. The gateway checks the lease in memory before writing each frame. Set `ChannelAccess.CheckEvent` if the policy examines the event name or payload. The gateway then checks recipients in batches, and the result applies only to that event and subscription. Give a channel only payloads its audience may see.

`MaxRevocationDelay` defaults to 60 seconds and bounds how long an old observation can support delivery. This is measured from the start of the source read, including when the Flint policy later reads that same RCU snapshot. A cached host or session decision must carry its actual observation time. A temporarily unavailable source cannot renew a lease. Flint checks that the configured snapshot refresh interval and read timeout fit the window when the module is constructed. If using `Autonomous`, the application's admission and business policies must both derive their freshness from their own sources.

A change notification pauses affected protected subscriptions as soon as the gateway receives it. Expired presence members are removed by a background check even when no business events are published. The originating socket remains open if it still has other subscriptions. Echo can retain its old local subscription state until a reconnect or a new subscription attempt. See [Flint access policies](../docs/access.md) for the defaults and the policy override contract.

## Reload current state after connecting

Commit application changes before publishing an event. HTTP 200 from the standalone gateway confirms in-memory acceptance. If the process restarts before sending an accepted event, it loses that event along with its sockets and subscriptions. The application database remains the source for current state.

After each successful Echo subscription, including after reconnect, read current state from the application API. Check the caller's current session and access on each API request. Treat realtime events as signals to read again. If an event arrives during a read, discard the older response and read again when the active request finishes. Retry transient read failures with a capped delay, even when the channel is quiet. On HTTP 401 or 403 from the current state read or channel authorization, clear the protected state and wait for a successful subscription before reading again. Discard responses from disconnected attempts. The [standalone restart fixture](../examples/starter/web/testdata/realtime/restart.mjs) demonstrates this flow with real Echo.

The gateway can skip individual events while the connection stays open. If the last event is skipped, the displayed state can remain stale until the next application API read. If a screen has a maximum acceptable time to show stale data, also read the current state periodically within that interval.

A gateway connection is bound to one principal and session reference. After logout, an account change, or rotation of the session reference, disconnect the old Echo client and clear the previous session's protected state. For the new session, create a fresh Echo connection, subscribe again, and load its current state from the API.

A temporary HTTP error from `/broadcasting/auth` requires the application to leave and join again or reconnect. Echo reports the authorization error and waits for another subscription attempt. The gateway can send close code `4100` after the client sends `pusher:subscribe` and the gateway hits a temporary failure, such as a full presence roster. Echo then reconnects with backoff. After a permanent gateway refusal, other subscriptions on the socket can continue. Try the refused subscription again on a new connection once its authorization or configuration is corrected.

## Verify the integration

From the Flint repository root, set `GOWEBSOCKET_VERSION` to the gateway tag or Go pseudo-version you want to verify.

```sh
sh examples/starter/web/test-echo-integration.sh "$GOWEBSOCKET_VERSION"
```

The fixture loads the gateway from the public Go module proxy and uses Flint from the current checkout. Set `FLINT_ECHO_TEST_NGINX=1` to also verify a protected subscription over WSS through a loopback nginx reverse proxy. This check requires `nginx` and `openssl` in addition to the fixture's Chromium and Node.js prerequisites.
