# Batch Editing (`BatchEdit`)

Flint supports atomic multi-row, multi-cell editing of scalar columns on versioned Laravel Go resources. A manager can fill a column across selected rows, adjust individual cells, inspect a server-computed diff, and save the entire batch inside one database transaction.

## Declaring `BatchEdit` on a Resource

Add `BatchEdit` to `flint.Resource[T]` (or contribute it from another module via `flint.ExtendResource[T]`):

<!-- source: testdata/docs/guides/guides.go | func StorePriceBatchEdit -->
```go
func StorePriceBatchEdit(policy StorePricePolicy) flint.Registration {
    return flint.Model(flint.Resource[StorePrice]{
        Key:         "store-prices",
        Title:       "Store prices",
        Concurrency: flint.Concurrency{RevisionColumn: "revision"},
        Fields: []flint.Field{
            fields.Integer("id", "ID", fields.Sortable()),
            fields.Text("sku", "SKU"),
            fields.Integer("price", "Price", fields.Currency("RUB"), fields.Editable(), fields.Required()),
            fields.Boolean("active", "Active", fields.Editable()),
        },
        BatchEdit:      []string{"price", "active"},
        Scope:          policy.Visible,
        Authorize:      policy.Authorize,
        AuthorizeEdit:  canEditPrice,
        ValidateUpdate: validatePrice,
    })
}
```

### Compilation Rules

- Leaving `BatchEdit` empty disables the feature and registers no batch-edit routes.
- Requires a numeric `RevisionColumn`, the native Laravel model writer (`Update == nil`), standard page/cursor pagination (not `datagrid.LoadMore`), and no repeaters or reactive forms.
- Every listed key must be unique (both key and column), `Read && Update && !HideOnIndex`, plain scalar (`Text`, `Integer` including `Currency` minor units, `Boolean`, `Select` with static `Options`, `Date`, `Decimal`), with no custom wire decoder, `DisplayUsing`, uploads, relations, conditional `Presentation.Rules`, or columns owned by an explicit `RecordAction`.
- A [resource connection](resource-forms.md#use-a-separate-database-for-ordinary-forms) supports single-pool batch writes and read-only external history. Built-in history writes to the same business pool when enabled. [Spreadsheet import](resource-import.md#use-a-business-database) can share that writer. Ordinary file uploads remain unavailable.
- Disabled automatically in trash views and `RolePreview`.

## Two-Step Server Protocol

1. **Preview (`POST /<base>/<resource>/batch-edit/preview`)**:
   - Validates `1..100` unique valid IDs, canonical revisions, and batch-edit field keys before touching the database (`400` on invalid payload).
   - Loads targeted rows in **one SQL query** inside `Scope` and `AccessScopeQuery`.
   - Verifies `Authorize(List)`, `Authorize(Update, &row)`, `AuthorizeEdit`, revisions (`409` with fresh authorized values), decoding, `DiscardUnchanged`, and `ValidateUpdate` (`422` per row and cell) with zero DB writes or hooks.
   - Signs a short-lived (15 min) HMAC-SHA256 confirmation token (`internal/batchconfirm`) bound to principal, table prefix/partition, optional scope, resource key, and sorted normalized changes (never embedding business values). Empty diffs return no token.
2. **Apply (`POST /<base>/<resource>/batch-edit/apply`)**:
   - Authenticates `confirmation` before opening a transaction (`400` on tampering/expiry).
   - Opens one transaction on the resource connection, locks rows in deterministic sorted ID order, re-validates the full batch against the confirmation digest, and executes `recordupdate.Run` per changed row (re-checking authorization, revision, validation, audit history, and `AfterWrite` under the row lock).
   - Any error — including a preceding row's `AfterWrite` hook changing a subsequent row's revision — rolls back the **entire batch**.
   - On commit, dispatches `flint.BatchEdited[T]` via `go.laravel.com/event`.

## Custom Pages & UI SDK (`<BatchEditor>`)

Use `flint.DescribeBatchEdit(r, resourceKey, refs)` in a custom page loader to obtain `*resource.BatchEditDescriptor`, and render `<BatchEditor>` from `@assurrussa/flint-react` or `@assurrussa/flint-vue`:

```tsx
import { BatchEditor } from '@assurrussa/flint-react'

<BatchEditor edit={data.batchEdit} rows={data.rows} selectedIds={selectedIds} onRefresh={refreshPage} />
```

```vue
<script setup lang="ts">
import { BatchEditor } from '@assurrussa/flint-vue'
</script>
<template>
  <BatchEditor :edit="data.batchEdit" :rows="data.rows" :selected-ids="selectedIds" :on-refresh="refreshPage" />
</template>
```

Built on `writeState.ts`, `<BatchEditor>` freezes drafts while previewing, resets confirmation on any edit, focuses the first invalid cell on `422`, offers 3-way conflict resolution (`Original / Your change / Current`) on `409`, and never auto-retries `POST` writes on `5xx`/network errors.

A failed read-only preview can be retried with the current draft. If a
save has an unknown outcome, refresh the authoritative rows before trying
again. When a refresh omits an edited row or its editable fields, keep the
editor mounted so it can retain the draft. The editor hides unavailable
values and drops the previous confirmation. Restore the full set of rows
and preview again, or explicitly discard the draft. See the warning in
[React](starter-batch-recovery-react.png) and
[Vue](starter-batch-recovery-vue.png).

### Group fills on custom pages

Give each row a display-only `group` string to enable the group picker.
For example, group price rows by category or shift capacities by location.
A fill targets the intersection of the group, editable rows and any explicit
selection. An empty intersection disables the action. Group names stay out
of the mutation. Authorization and validation remain server responsibilities.

Both clients accept an optional `request` prop implementing
`BatchEditorRequestFn`. It receives the preview/apply URL and request options
including the abort signal. Keep the target and transport stable for the
mounted editor. Preserve the response and confirmation contract above.
