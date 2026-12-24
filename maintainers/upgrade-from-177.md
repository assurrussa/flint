# Upgrade a host from Flint #177

> [!NOTE]
> Historical migration guide for upgrading a `#177` checkout (`089c9c990c6a`,
> Laravel Go `v0.3.0`) to `v1.0.0-rc.2` / Laravel Go `v0.4.0`. For upgrading
> directly to `v1.0.0` (`go.laravel.com v0.5.0`, `github.com/assurrussa/flint-assets`,
> all 8 optional adapters and `cmd/flint`), follow [Upgrading Flint](../docs/upgrading.md).

The starting point is `089c9c990c6a` with Laravel Go 0.3.0. Choose one
reviewed Flint revision containing the full stack. Install the Go module
and extract any custom client from that **same revision**. The embedded
React and Vue clients need no npm step in a host.

## Required application changes

Use Go 1.27.5. Remove local Flint replacements from the host module before
verifying the installation. Run these commands in a core-only host to
install the first release candidate.

```sh
FLINT_REF=v1.0.0-rc.2
GOWORK=off go get "github.com/assurrussa/flint@$FLINT_REF" go.laravel.com@v0.4.0
GOWORK=off go mod tidy
GOWORK=off go list -m github.com/assurrussa/flint go.laravel.com
```

### Optional Go modules

The `gouploads`, `mediaresizer`, `mcp` and `analytics` adapters have their own Go
modules under `github.com/assurrussa/flint/integrations/`. If the host
imports an adapter, upgrade it together with Flint. Select each module's
version from the [matching adapters](../docs/integrations.md#install-matching-versions).
For example, a host using GoUploads can switch from commit references
to the published RC tags in one `go get` call.

```sh
FLINT_REF=v1.0.0-rc.2
FLINT_GOUPLOADS_VERSION=v0.1.0-rc.2
GOWORK=off go get "github.com/assurrussa/flint@$FLINT_REF" \
  "github.com/assurrussa/flint/integrations/gouploads@$FLINT_GOUPLOADS_VERSION" \
  go.laravel.com@v0.4.0
GOWORK=off go mod tidy
GOWORK=off go mod verify
GOWORK=off go list -m github.com/assurrussa/flint github.com/assurrussa/flint/integrations/gouploads
```

The Git tag `integrations/gouploads/v0.1.0-rc.2` maps to the Go module
version `v0.1.0-rc.2`. Use the corresponding module versions for Analytics,
MCP and MediaResizer. For a commit-based install, use the reviewed SHA for each
module. Adapter commits can follow the core commit to pin dependencies.

Check the resolved versions with `GOWORK=off go list -m all` from the
host. Local `replace` directives in the adapter do not apply to its
consumers. Mixing a pre-upgrade core with Laravel Go 0.4.0 can fail to
compile in the relationship adapter even when a local checkout builds.

### Laravel Go calls

The following changes belong to the framework. See the
[0.4.0 upgrade guide](https://github.com/laravel/go-framework/blob/v0.4.0/docs/upgrade.md)
for the full set of renames. No SQL rename is implied.

| Old call | New call | What to check |
| --- | --- | --- |
| `q.WhereHas(name, match)` | `q.HasWhere(name, match)` | The parent must have a matching relation. |
| `q.OrWhereHas(name, match)` | `q.OrHasWhere(name, match)` | Preserve the surrounding predicate group. |
| `q.WithQuery(name, filter)` | `q.WithWhere(name, filter)` | An empty related result still retains the parent. Use `WithRequiredWhere` only to require a match. |
| `model.Associate(&row, name, parent)` | `model.Associate(&row, parent, name)` | Keep the stored foreign key and relation name. |
| `model.CreateRelated(ctx, parent, name, child)` | `model.CreateRelated(ctx, parent, child, name)` | Pass the related model before the optional name. |
| Named `model.Attach` / `model.Detach` | `model.AttachTo` / `model.DetachFrom` | Keep the relationship name when passing IDs. Old calls with string IDs can compile and panic at runtime. |
| `r.ValidateInInto(bag, &form, rules...)` | `r.ValidateIntoBag(bag, &form, rules...)` | Keep the error bag and rules. |
| `r.OnFinish(cleanup)` | `r.AfterResponse(cleanup)` | Keep streamed files open until delivery finishes. |

Plain model structs still work. Embedding `model.Model` is optional. If
adopted, distinguish an unloaded relation from a loaded empty relation
with `RelationLoaded`. Check JSON null handling and the behavior of
`LoadMissing`, `Refresh` and `model.Is` before changing existing models.

### Flint registrations and behavior

Keep the existing `flint.New(cfg, modules...)`, host session and staff
policy. Nothing in this stack requires a second login, a new queue or a
separate editor application.

Use named fields in literals for `flint.WorkspaceOptions`, `flint.AuditFilter`,
`flint.Field`, `resource.GalleryUploadConfig`, `resource.Filter`, `flint.Module`,
`flint.DashboardWidget` and `flint.WidgetItem`. These structs gained fields.
Replace `flint.WorkspaceOptions{true}` with
`flint.WorkspaceOptions{DashboardWidths: true}`. With the new `Grids` map,
you can no longer compare these options with `==` or use them as a map key.

| Previous use | After upgrading |
| --- | --- |
| `flint.AuditLog()` | Still uses one journal. For multiple pools, use `flint.AuditLogFrom(flint.AuditSource{...}, ...)` and authorize each restricted source. `AuditFilter.Database` selects the journal. `Source` filters the event channel. Check `flint:doctor` for every journal. |
| Ordinary history on every edit | Built-in history supports `When` for ordinary events and `ConnectionName` for diagnostics. Lifecycle events, restoration and applied import changes retain their history. External history rejects both options at startup. |
| Attachment resource plus gallery | Bind both resources to one writer pool. A partial attachment set is read-only. Preserve private bytes when removing links. Recheck custom delete callbacks, version checks and `AfterWrite` rollbacks. |
| Multipart fallback for a TUS gallery | Use the declared transport and `uploadUrl`. Obtain a fresh signed receipt for previously staged TUS uploads. Tracked uploads require a shared writer with the claim store. A separate pool still supports multipart. See [gallery staging](../docs/files-and-richtext.md#resumable-staging). |
| [Managed Media Resizer](../integrations/mediaresizer/README.md) | Keep the resource and processor on the same writer. Processing an eligible file now fails if its admission would commit independently of the resource. Ordinary multipart uploads without managed processing are unaffected. |
| Arbitrary standalone grid keys | Declare each stable grid key and the authorized page that owns it in `WorkspaceOptions.Grids`. Avoid resource keys and the administrator directory. Normal registered lists keep their existing keys. |
| Ordinary panel actions | A request with `Precognition: true` cannot invoke an ordinary write handler. Register `Route.Precognition` explicitly or use `fields.Precognition` for simple model text fields. See [live validation](../docs/reactive-and-precognition.md). |
| Invitation reconciliation | Normal execution is unchanged. Use `flint:invitations:recover --isolated` with shared locks when multiple processes can start recovery. See [native services](../docs/background-operations.md). |

Use the host's ordinary migrations for any newly enabled module.
Check the application's journal and every business connection separately.
There is no atomic commit across different databases. The bulk write study
does not install an outbox, an importer or a background worker.

## React and Vue clients

Refresh the SDK for the installed client in its existing host directory.
Retain local page registrations, field components, slots and the lockfile
review. For example, use `vue` below or substitute `react`.

```sh
go run github.com/assurrussa/flint/cmd/flint-ui -client vue
cd flint-ui/vue
npm pkg set devDependencies.vite=8.3.8
npm install --package-lock-only --no-audit --no-fund ./flint-sdk.tgz
npm ci
npm run build
```

Publish the complete versioned asset set and the matching manifest together.
Smoke-test an old tab during deployment. Avoid mixing an existing application
entry with chunks generated by another build.

- **Sections.** Supply a stable `targetKey` when records share a `saveUrl`.
  Initialize every editable key in `values`. Snapshots are frozen, so use
  `setValue` for edits. On success or 409, return the same section key,
  `saveUrl`, a nonempty `snapshot` and all values under their original keys.
  Custom `load` and `save` handlers return complete `values` and a nonempty
  `version` in `data`. Any echoed `targetKey` must match the request.
  Add `loading` to manually constructed `StandaloneSectionState` objects.
  Use `useDraftGuard` for unsaved edits, passing a boolean in React or a
  getter in Vue. Preserve sibling drafts when saving a section.
- **Commands.** Gate preview and retry buttons with `canPreview` and
  `canRetry`. Respect `locked` when confirmation may have reached the server.
  Set `idempotent: true` only if the server durably deduplicates an identical
  request by actor, target, payload and request ID. A failed preview can be
  repeated. An uncertain write must be reconciled.
- **Tables.** Use `readGridWorkspace` and `saveGridWorkspace` with current
  page props. `fillColumn(key, value, [])` affects zero rows. Omit the last
  argument to fill all eligible loaded rows. Reopen a fresh descriptor after
  an uncertain batch result.
- **Validation.** For a custom route accepting `{ title }`, pass
  `precognition: ['title']` to `panelRequest`. Standard model forms send
  `?field=title` with `{ value }` and `precognition: ['value']`. Read
  `errors.value` on 422. Success returns 204. Validate again on save.

Use [the extension walkthrough](../docs/modules-and-slots.md) for the field generator and
the two independent consumer scenarios. Keep the host's existing policies
and record identifiers during the migration.

## Release checklist

1. Run `go test ./...`, `go vet ./...`, `go run . route:list` and the host's
   `flint:doctor`. Review missing migrations per connection before deployment.
2. Verify a guest, a denied user and an authorized editor under the actual
   base path. Check export completion, linked record filters and a scoped list.
3. Open two records in succession. Change a section while a previous save is
   in flight. Confirm a 409 retains local changes and a 422 focuses the right
   field. Confirm a lost response cannot duplicate a command.
4. Test permission revocation before an upload completes, retained private
   bytes on unlink, and business rollback on hook failure. Verify saved layouts
   do not leak across accounts or read-only role previews.
