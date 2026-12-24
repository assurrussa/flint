# Optional integrations

Start with the embedded panel. A standard list, form or product resource
can use Laravel Go directly. Add an adapter only for the feature the host
needs. Register it alongside the application's existing modules.

## Choose a package

| Requirement | Package or service | Configuration |
| --- | --- | --- |
| Store a small uploaded file | [Resource fields](../reference/go/resource-fields.md) and a Laravel disk | Declare a field, directory and server-side rules. |
| Resume a large upload after a disconnect | [GoUploads](../integrations/gouploads/README.md) | Install its module once. Keep a persistent spool. |
| Produce image or video variants | [Media Resizer](../integrations/mediaresizer/README.md) | Attach a processor to GoUploads and select a named profile on the field. |
| Give an assistant application metadata | [Developer MCP](developer-mcp.md) | Separate local credential and selected resource metadata. |
| Expose selected records to employees | [MCP integration](../integrations/mcp/README.md) | Choose local keys or remote OAuth. Configure read fields and proposals explicitly. |
| Deliver and update notices | [NotifyHub](../integrations/notifyhub/README.md) and [realtime](../realtime/README.md) | Use the host's verified recipient and transport. |
| Sign in with AuthHub | [AuthHub](../integrations/authhub/README.md) | Connect independent accounts to an AuthHub server. See [SSO](admin-auth.md#connect-independent-accounts-to-sso). |
| Sign in with OpenID Connect | [OIDC](../integrations/oidc/README.md) | Connect independent accounts to a confidential OIDC provider. See [OpenID Connect](admin-auth.md#use-openid-connect-on-its-own). |
| Coordinate leases across replicas | [Locks](../integrations/locks/README.md) | Add distributed locks over Laravel Redis. See [Coordinate work across replicas](go-api.md#coordinate-work-across-replicas). |
| Read GA4 or Search Console reports | [Analytics](../integrations/analytics/README.md) | Choose service accounts or per-site OAuth. Set view and connection policies. Run the scheduler and worker. |

## Install matching versions

Install [Flint core `v1.0.0-rc.3`](installation.md#install-the-go-module)
in your application first. Each adapter is a separate Go module on the matching
pre-release channel `v0.1.0-rc.3` (`v0.1.0-rc.3` is the target RC set paired
with `v1.0.0-rc.3`, distinct from the earlier published `v0.1.0-rc.1` tags for
`gouploads`, `mediaresizer`, `mcp`, and `analytics`). MediaResizer also depends on
GoUploads. You can install these modules without a local checkout of Flint.

```sh
go get github.com/assurrussa/flint/integrations/gouploads@v0.1.0-rc.3
go get github.com/assurrussa/flint/integrations/mediaresizer@v0.1.0-rc.3
go get github.com/assurrussa/flint/integrations/mcp@v0.1.0-rc.3
go get github.com/assurrussa/flint/integrations/analytics@v0.1.0-rc.3
go get github.com/assurrussa/flint/integrations/authhub@v0.1.0-rc.3
go get github.com/assurrussa/flint/integrations/notifyhub@v0.1.0-rc.3
go get github.com/assurrussa/flint/integrations/oidc@v0.1.0-rc.3
go get github.com/assurrussa/flint/integrations/locks@v0.1.0-rc.3
```

Import the selected adapters in your bootstrap before running `go mod tidy`.
Inspect `go list -m all` to confirm the selected module versions. A
consumer's Go module resolves its own dependencies. Local `replace`
directives in an adapter's development checkout do not transfer to the host.
The [Starter module](../examples/starter/go.mod)
lists the pinned versions under `require`. Leave its `replace` directives out
of your application. They point to a local Flint checkout.

### Diagnose a missing adapter

If Go reports that the parent Flint module does not contain an adapter,
first check the nested module at its own version. For example, run the
following for GoUploads.

```sh
go mod download -json github.com/assurrussa/flint/integrations/gouploads@v0.1.0-rc.3
```

Check the returned module path, version and checksums. If the module
proxy or checksum service is unreachable, restore access before retrying
`go get`. A project that does not use this adapter can skip the step.

## Keep uploaded data with the host

1. Choose the Laravel filesystem disk. Put shared defaults in
   `Config.UploadProfiles`. Set `UploadDirectory` for the resource and
   override individual fields on the server where needed.
2. Declare a [file field](../examples/laravel-resource/admin/products.go)
   on a registered resource. The application controls who may update
   that record. A resumable transfer needs a saved, authorized target.
3. For resumable video, install [the transport](../integrations/gouploads/README.md)
   once. Reuse the declared field and row policy at admission and
   completion. Keep staged bytes across process replacement.
4. For [processing](../integrations/mediaresizer/README.md), configure
   the endpoint and credentials on the server. Associate the processing
   profile with the field. Verify completion before presenting variants.

An upload and a successful change to a record are separate events.
Only a versioned save can unlink an existing optional upload. Let the
host decide retention and cleanup. The [starter media walkthrough](../examples/starter/VIDEO.md)
covers draft files, attachments, video, persistent storage and WebSockets.

## Connect a client safely

Use [Developer MCP](developer-mcp.md) for questions about installed
components, fields or pages. For data access, choose [local record
tools](mcp.md) or [remote MCP](remote-mcp.md). Begin with the smallest
readable field set. Grant proposals explicitly and let the authorized
employee review each change before it runs.

## Test the boundary

- Reject a different actor, record or field at upload completion.
- Retry delivery of an inbox event and confirm that its original read state survives.
- Remove a role and test direct API access as well as the menu.
- Disable the optional module and verify its routes disappear without deleting stored settings.
- Check the [adapter API](../reference/packages.md) and [upgrade steps](upgrading.md) before changing versions.
