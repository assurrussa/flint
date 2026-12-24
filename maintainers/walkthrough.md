# Phase 7 module extraction

An application still calls `flint.New(cfg, modules...)` and registers the panel with Laravel Go. The public constructors, aliases and `*Panel` methods stay in the root package. A host can keep its existing imports, migrations and client bundle.

## Where to follow a request

The root package binds the host's policies and services when it compiles a panel. [The registry](../internal/panelregistry) orders modules, expands routes and collects navigation, permissions, settings, widgets and slots. [Client validation](../internal/clientbundle) checks the selected bundle against those requirements at startup. [The HTTP handler](../panel.go) applies panel admission and route policy before rendering.

| Entry point | Implementation | Responsibility |
| --- | --- | --- |
| `NotificationPreferences`, `NotificationCenter` | [notifprefs](../internal/modules/notifprefs), [inbox](../internal/modules/inbox) | Resolve a verified contact, bind the recipient and isolate stored notifications by partition. |
| `BackgroundOperations` | [operations](../internal/modules/operations) | Claim durable jobs, reauthorize the owner, manage private files and deliver notices. |
| `ext.MCP` (`Open`, `OpenRemote`, `OpenDeveloper`) | [mcp](../internal/modules/mcp) | Validate credentials, scope reads and handle reviewed changes. |
| `Access`, `RolePreview` | [access](../internal/modules/access), [rolepreview](../internal/modules/rolepreview) | Bind one request decision. Preview may narrow it and must deny mutations. |
| `IndependentAuth` | [adminauth module](../internal/modules/adminauth), [account services](../internal/adminauth) | Register guest and account flows, including MFA, SSO, recovery and invitations. |
| `QueueMonitor`, `WorkflowMonitor`, `AuditLog` | [monitor](../internal/modules/monitor), [workflowmonitor](../internal/modules/workflowmonitor), [auditlog](../internal/modules/auditlog) | Apply visibility rules before exposing job, workflow and event data. |
| `DashboardWidgets`, `NavigationBadges`, `RecordNavigation` | [dashboard](../internal/modules/dashboard), [sidebar](../internal/modules/sidebar), [search](../internal/modules/search) | Resolve authorized contributions from registered resources and providers. |
| `Model`, `ExtendResource`, `Page` | [panelweb](../internal/panelweb) | Compile a fresh resource draft and preserve the page policy on its API endpoints. |
| `PrepareUI`, `flint:doctor` | [commands](../internal/commands) | Prepare an embedded SDK scaffold and inspect the registered panel. |

## Compatibility checks

- A module declaration may be reused across panels. [The inbox test](../e2etest/inbox_test.go) exercises two registrations. A worker from a superseded panel registration must stop before claiming a job, consuming a delivery attempt or running maintenance. [The worker test](../e2etest/background_notifications_test.go) checks the persisted attempt counters.
- Host contributions survive compilation. [Preferences](../e2etest/notification_preferences_test.go) retain module middleware and validation, [operations](../e2etest/background_test.go) preserve the host share callback, and [MCP](../e2etest/mcp_test.go) validates extra routes and settings.
- [An access request](../e2etest/access_module_test.go) that resumes after another application registers the panel is rejected before the management write. Direct job calls with the operations module disabled return `ErrOperationUnavailable` before querying the database.
- [Queue name and payload tests](../internal/modules/operations/wire_test.go) pin `github.com/assurrussa/flint.BackgroundJob` and `github.com/assurrussa/flint.OperationNoticeJob`. Each job carries only its ID. The stored operation hash still uses byte-length-prefixed input. [The legacy payload test](../internal/modules/operations/payload_internal_test.go) checks decryption of an existing command.
- [The role preview boundary test](../role_preview_boundary_test.go) covers ordinary modules and the registry. [The access test](../internal/modules/access/decision_internal_test.go) checks that a proposal cannot restore permissions removed by a narrower decision.
- Independent authentication retains the session version key `flint.admin.secver`. [Return validation](../internal/modules/adminauth/return_test.go) is also available with host login. The Russian translations moved with the auth module. [The root assets](../assets.go) embed the document, browser files and native scripts.

## Verification

The baseline at `9051f35` had 20,013 lines of non-test Go in the root. The operations and MCP extraction left 12,779. The remaining modules and registration helpers reduced that count to 4,489, including public documentation. The target is fewer than 5,000.

Run these checks from the repository root with the [test fixtures](../CONTRIBUTING.md#build-and-check-flint) configured. Use disposable databases for the full SQL matrix.

```sh
find . -maxdepth 1 -name '*.go' ! -name '*_test.go' -print0 | xargs -0 wc -l | sort -nr | head
go build ./cmd/flint-ui ./authmail ./dashboard ./ext ./realtime
for dir in . examples/starter integrations/mcp integrations/gouploads integrations/mediaresizer
do
  go -C "$dir" test -count=1 -race ./... || exit 1
done
make check-all
```

For a host integration, compare `list`, `migrate:status` and `flint:doctor --json` on the same configuration before and after the upgrade. The starter CLI fixture reported 27 modules and 216 routes, with all 32 Flint migrations applied. The minimal preview has no database driver by default and accepts no CLI arguments. Its Laravel test harness can exercise the same commands with a temporary SQLite driver and database.
