# DataGrid resource map

A model-backed resource declares its fields and server-side policy once. Use
the same DataGrid for a resource index or a standalone page with its own source.

| Area | Flint interface | Implementation status |
| --- | --- | --- |
| Resource registration | `flint.Model` with a typed `flint.Resource[T]`, installed through `flint.CRUD`. | The resource gets an index, a row view and CRUD forms without separate client pages. Define scope and policy explicitly. |
| Field declarations | `fields.Text`, `fields.Textarea`, `fields.Boolean`, `fields.Integer`. | These helpers emit the existing field contract. Fields are read-only unless declared `Editable()`; editing a field does not grant permission to write. |
| Validation | `Required()` for the built-in check; Laravel Go validation and domain callbacks for other rules. | Separate rule declarations for create and update are not yet exposed by the helpers. |
| Presentation and sorting | Existing field visibility flags, `Filterable()`, and `Sortable()` for server-ordered resource lists. | Separate field visibility for the index and detail view is not yet implemented. |
| Filters | `ModelOptions.Filters`, with typed `crud.Scope` and `crud.Toggle` callbacks for custom conditions, or `fields.ToggleFilter` for an existing boolean field. | Filter predicates are applied on the server without widening the resource's scope. |
| Search | `SearchColumns` on the standalone Laravel model adapter. | The adapter uses an explicit allowlist. Global, full-text and relationship search are separate capabilities. |
| Row actions | `datagrid.Action[T].Visible` controls the actions sent for each row. | CRUD supplies Edit and Delete according to server policy. A general resource action registry is not yet implemented. Every action handler still checks authorization. |
| Relationships | [Laravel Go model relationships](https://laravel.com/go/docs/model-relationships) and explicit model loading. | A scoped native belongs-to selector supports batched labels and opt-in server-side search with `fields.SearchChoicesBy`. See [native belongs-to fields](datagrid.md#native-belongs-to-fields). |
| Authorization | `ModelOptions.Scope` and `Authorize`. | The server scopes records and enforces operation-specific policies. UI visibility never grants write access. |
| Resource lifecycle | Native model loading, page state, host navigation and transactional `AfterWrite`. | Additional page-size and post-write navigation options can be added to resources when needed. |

The [starter's Category declaration](../examples/starter/bootstrap/app.go)
uses these field helpers without changing its model, filters, authorization or
transaction hook. See [DataGrid acceptance](datagrid.md#resource-acceptance)
for the expected behavior in React and Vue.

The built-in administrator directory selects the DataGrid page only when
the loaded SDK advertises it. Clients that declare only the base directory page keep the
original read-only directory and its complete list of live accounts until they are rebuilt. The current
page searches and paginates on the server; permissions and assigned scopes
are unchanged. Search treats SQL wildcard characters as ordinary text. Case folding follows
the database; bare SQLite does not fold non-ASCII names.

## Laravel Go model lifecycle

The default Laravel-backed CRUD persists through the framework's
`model.Create`, `model.Update`, and `model.Delete`. A host can implement the
model hooks and register native `Created[T]`, `Updated[T]`, and `Deleted[T]`
listeners. Unchanged, rejected, or rolled-back writes do not reach ordinary
post-commit listeners. A host-supplied write callback owns its lifecycle;
bulk SQL on a builder is not equivalent to a model write.

Use `laravel.Listen` for work after commit and `laravel.ListenQueued` for
native queue handoff. Neither makes the domain commit and successful handoff
one atomic operation: a crash or queue outage after commit can lose delivery.
When the delivery is mandatory, persist an outbox intent in the same writer
transaction (for example via the resource's transactional `AfterWrite`),
and use a retrying worker and an idempotent consumer. Queue/outbox payloads
should contain only the identifiers and fields actually needed.
